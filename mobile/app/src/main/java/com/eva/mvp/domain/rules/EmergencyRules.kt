package com.eva.mvp.domain.rules

import com.eva.mvp.domain.model.EmergencyContact
import com.eva.mvp.domain.model.HelpLevel
import com.eva.mvp.domain.model.LocationFix
import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter

/**
 * Regras determinísticas de socorro por botão grande.
 * Sem reconhecimento de voz, sem LLM, sem envio a API de IA, sem chamada automática ao 192.
 */
object EmergencyRules {
    const val SAMU_NUMBER = "192"
    private val timeFormat = DateTimeFormatter.ofPattern("HH:mm")

    fun digits(phone: String): String = phone.filter { it.isDigit() }

    fun isValidPhone(phone: String): Boolean = digits(phone).length in 10..15

    /** Mostra só os 4 últimos dígitos em log/SMS/Tela, como no Go (maskPhone). */
    fun maskPhone(phone: String): String {
        val d = digits(phone)
        return if (d.length <= 4) d else "…" + d.takeLast(4)
    }

    /** Lista ordenada de ligações: Evandro → Ana Paula → Amanda; pendentes/inválidos são pulados. */
    fun callPlan(contacts: List<EmergencyContact>): List<EmergencyContact> =
        contacts.filter { !it.pending && isValidPhone(it.phone) }.sortedBy { it.priority }

    /** Cooldown de 60 s por nível e deduplicação de 120 s (portado de internal/server/help.go). */
    fun shouldSuppress(
        now: Long,
        lastHelpAt: Long,
        lastSignature: String?,
        level: HelpLevel,
        cooldownSec: Int = 60,
        dedupeSec: Int = 120,
    ): Boolean {
        if (lastHelpAt == 0L) return false
        val elapsedSec = (now - lastHelpAt) / 1000
        if (elapsedSec < cooldownSec) return true
        val signature = "botao:${level.name}"
        return elapsedSec < dedupeSec && signature == lastSignature
    }

    fun signature(level: HelpLevel): String = "botao:${level.name}"

    fun incidentId(now: Long, sequence: Int = 0): String {
        val ts = Instant.ofEpochMilli(now).toString().replace(":", "-").replace(".", "-")
        return "help-$ts-$sequence"
    }

    /** Texto do SMS de socorro, sem emojis, sem markdown e sem artigo antes de nomes. */
    fun smsText(
        level: HelpLevel,
        at: Long,
        batteryPct: Int?,
        charging: Boolean,
        deviceName: String,
        location: LocationFix?,
        zone: ZoneId = ZoneId.systemDefault(),
    ): String {
        val hora = LocalDateTime.ofInstant(Instant.ofEpochMilli(at), zone).format(timeFormat)
        val titulo = if (level == HelpLevel.EMERGENCIA) "SOCORRO" else "AJUDA"
        val bateria = if (batteryPct == null) "bateria não informada" else
            "$batteryPct% (${if (charging) "carregando" else "na bateria"})"
        val local = location?.let {
            val fonte = when (it.source) {
                LocationFix.LocationSource.GPS -> "GPS"
                LocationFix.LocationSource.REDE -> "rede"
                LocationFix.LocationSource.ULTIMO -> "último local conhecido"
            }
            "lat ${it.latitude}, lon ${it.longitude} (fonte: $fonte, horário: ${LocalDateTime.ofInstant(Instant.ofEpochMilli(it.capturedAt), zone).format(timeFormat)})"
        } ?: "não consegui ver agora"
        val prose = SpeechRules.sanitize(
            "EVA: pedido de $titulo da dona Zete as $hora. " +
                "Bateria $bateria. Aparelho: $deviceName. " +
                "Localizacao: $local. " +
                "Se for algo grave, ligue para o SAMU 192."
        )
        // O link de mapas é mantido fora do sanitize (que remove URLs) para não se perder.
        return if (location != null) "$prose Mapa: ${location.mapsUrl}" else prose
    }

    /** Texto do SMS para alertas de bateria/celular parado enviado ao contato principal. */
    fun deviceAlertSms(kind: String, detail: String, deviceName: String): String =
        SpeechRules.sanitize("EVA: $kind no $deviceName. $detail")
}
