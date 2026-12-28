package com.eva.mvp.domain.rules

import com.eva.mvp.domain.model.DeviceAlertConfig
import com.eva.mvp.domain.model.DeviceAlertEvent
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlin.math.max

/**
 * Regras determinísticas de bateria baixa e celular parado, portadas de
 * internal/server/devicealert.go (origin/main).
 *
 * Importante: NÃO existe detecção de queda nem uso de acelerômetro neste MVP.
 * "Celular parado" é calculado apenas por ausência de interação/uso do aparelho
 * dentro da janela do dia; a noite não conta e um novo dia zera o contador.
 */
object DeviceAlertRules {
    private val dayFormat = DateTimeFormatter.ofPattern("yyyy-MM-dd")
    private val hourFormat = DateTimeFormatter.ofPattern("HH:mm")

    data class BatterySnapshot(val pct: Int, val charging: Boolean, val available: Boolean = true)

    data class State(
        val lowSent: Boolean = false,
        val criticalSent: Boolean = false,
        val lastLowAt: Long = 0L,
        val lastCriticalAt: Long = 0L,
        val lastIdleAt: Long = 0L,
        val lastSpeakAt: Long = 0L,
        val idleSince: Long = 0L,
        val idleDay: String = "",
        val idleSent: Boolean = false,
    )

    data class Result(val state: State, val events: List<DeviceAlertEvent>, val speakText: String?)

    fun evaluate(
        state: State,
        cfg: DeviceAlertConfig,
        battery: BatterySnapshot,
        lastUserInteractionAt: Long,
        now: Long,
        zone: ZoneId = ZoneId.systemDefault(),
    ): Result {
        if (!cfg.enabled) return Result(state, emptyList(), null)
        val dateTime = LocalDateTime.ofInstant(Instant.ofEpochMilli(now), zone)
        val hour = dateTime.hour
        val coolMs = cfg.cooldownMin * 60_000L
        val events = mutableListOf<DeviceAlertEvent>()
        var s = state
        var speak: String? = null

        // ── Bateria ──────────────────────────────────────────────────────────
        if (battery.available) {
            if (battery.charging || battery.pct >= cfg.rearmPct) {
                // Histerese: carregando ou ≥ 20% rearma os alertas.
                s = s.copy(lowSent = false, criticalSent = false, lastSpeakAt = 0L)
            } else {
                if (cfg.speakEnabled && battery.pct < cfg.lowPct &&
                    hour >= cfg.speakStartHour && hour < cfg.speakEndHour &&
                    (s.lastSpeakAt == 0L || now - s.lastSpeakAt >= cfg.speakCooldownMin * 60_000L)
                ) {
                    speak = cfg.speakText.ifBlank { SpeechRules.BATTERY_SPEAK_TEXT }
                    s = s.copy(lastSpeakAt = now)
                }
                when {
                    battery.pct < cfg.criticalPct && !s.criticalSent && (s.lastCriticalAt == 0L || now - s.lastCriticalAt >= coolMs) -> {
                        events += DeviceAlertEvent(
                            id = "device-crit-$now",
                            kind = DeviceAlertEvent.Kind.BATERIA_CRITICA,
                            at = now,
                            detail = "Bateria crítica: ${battery.pct}% e sem carregar. Precisa ligar na tomada agora.",
                            spoken = speak != null,
                        )
                        s = s.copy(criticalSent = true, lowSent = true, lastCriticalAt = now)
                    }
                    battery.pct < cfg.lowPct && !s.lowSent && (s.lastLowAt == 0L || now - s.lastLowAt >= coolMs) -> {
                        events += DeviceAlertEvent(
                            id = "device-low-$now",
                            kind = DeviceAlertEvent.Kind.BATERIA_BAIXA,
                            at = now,
                            detail = "Bateria baixa: ${battery.pct}% e sem carregar. Vale pedir para ligar na tomada.",
                            spoken = speak != null,
                        )
                        s = s.copy(lowSent = true, lastLowAt = now)
                    }
                }
            }
        }

        // ── Celular parado (somente ausência de uso; sem acelerômetro) ────────
        val day = dateTime.toLocalDate().format(dayFormat)
        var idleSince = s.idleSince
        var idleSent = s.idleSent
        if (s.idleDay != day) {
            idleSince = now
            idleSent = false
        }
        if (lastUserInteractionAt > idleSince) {
            idleSince = max(idleSince, lastUserInteractionAt)
            idleSent = false
        }
        val inDay = hour >= cfg.dayStartHour && hour < cfg.dayEndHour
        if (!inDay) {
            // A noite não conta.
            idleSince = now
        } else if (idleSince > 0L && now - idleSince >= cfg.idleHours * 3_600_000L &&
            !idleSent && (s.lastIdleAt == 0L || now - s.lastIdleAt >= coolMs)
        ) {
            val horas = ((now - idleSince) / 3_600_000L).coerceAtLeast(1)
            events += DeviceAlertEvent(
                id = "device-idle-$now",
                kind = DeviceAlertEvent.Kind.CELULAR_PARADO,
                at = now,
                detail = "O celular da dona Zete está parado há mais de $horas h durante o dia, sem uso. Vale ligar para ver se está tudo bem.",
            )
            idleSent = true
            s = s.copy(lastIdleAt = now)
        }
        s = s.copy(idleDay = day, idleSince = idleSince, idleSent = idleSent)
        return Result(s, events, speak)
    }

    /** Texto legível do horário local para relatórios. */
    fun localTime(at: Long, zone: ZoneId = ZoneId.systemDefault()): String =
        LocalDateTime.ofInstant(Instant.ofEpochMilli(at), zone).format(hourFormat)
}
