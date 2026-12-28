package com.eva.mvp.domain.rules

import com.eva.mvp.domain.model.EmergencyContact
import com.eva.mvp.domain.model.Reminder
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeParseException

/**
 * Regras determinísticas dos lembretes de remédio, portadas de
 * scripts/lembretes-mae.sh e internal/server/reminder.go (origin/main).
 *
 * - Sem LLM, sem internet, sem pergunta "já tomei".
 * - Nenhum lembrete às 21:00 ou depois.
 * - Janela start_date + days: antes usa message_before, depois usa message_after;
 *   se o texto correspondente for nulo/vazio, não dispara.
 * - Reaplicar a rotina é seguro (upsert por id).
 */
object ReminderRules {
    const val CUTOFF_HOUR = 21
    const val DEFAULT_LATE_GRACE_MINUTES = 15

    /** Rotina padrão do repositório (prednisona/labirin: 5 dias a partir de 2026-12-21). */
    fun defaultRoutine(startDate: String = "2026-12-21"): List<Reminder> {
        val window = startDate
        return listOf(
            Reminder(
                id = "mae-06h",
                name = "Remédio 6h: Meclin e Hyabak",
                hour = 6, minute = 0,
                message = "Zete, bom dia! São 6 horas. Agora é o Meclin, 1 comprimido, e o colírio Hyabak, 1 gota em cada olho.",
                enabled = true,
            ),
            Reminder(
                id = "mae-08h",
                name = "Remédio 8h: Prednisona, Labirin e Nebilet",
                hour = 8, minute = 0,
                message = "Zete, são 8 horas. Agora é a Prednisona, 3 comprimidos depois do café, o Labirin e o Nebilet.",
                messageBefore = "Zete, são 8 horas. Agora é o Nebilet, depois do café.",
                messageAfter = "Zete, são 8 horas. Agora é o Nebilet, depois do café.",
                startDate = window, days = 5,
                enabled = true,
            ),
            Reminder(
                id = "mae-12h",
                name = "Remédio 12h: AAS Protect e Plavix",
                hour = 12, minute = 0,
                message = "Zete, são 12 horas. Depois do almoço, é o AAS Protect e o Plavix.",
                enabled = true,
            ),
            Reminder(
                id = "mae-14h",
                name = "Remédio 14h: Meclin e Hyabak",
                hour = 14, minute = 0,
                message = "Zete, são 14 horas. Agora é o Meclin, 1 comprimido, e o colírio Hyabak, 1 gota em cada olho.",
                enabled = true,
            ),
            Reminder(
                id = "mae-20h",
                name = "Remédio 20h: Labirin e Crestor",
                hour = 20, minute = 0,
                message = "Zete, são 20 horas. Agora é o Labirin e o Crestor.",
                messageBefore = "Zete, são 20 horas. Agora é o Crestor.",
                messageAfter = "Zete, são 20 horas. Agora é o Crestor.",
                startDate = window, days = 5,
                enabled = true,
            ),
        )
        // 21h (Donaren) e 22h (Meclin/Hyabak) existem na planilha, mas NÃO são lembretes.
    }

    /** Preset opcional configurável no Modo Cuidador: regime da alta 23/12 (Meclin 8h e 20h). */
    fun dischargeRoutine(startDate: String = "2026-12-23"): List<Reminder> = listOf(
        Reminder(
            id = "alta-08h",
            name = "Meclin 8h (regime da alta)",
            hour = 8, minute = 0,
            message = "Zete, são 8 horas. Agora é o Meclin, 1 comprimido.",
            startDate = startDate, days = 0,
            enabled = true,
            createdBy = "cuidador",
        ),
        Reminder(
            id = "alta-20h",
            name = "Meclin 20h (regime da alta)",
            hour = 20, minute = 0,
            message = "Zete, são 20 horas. Agora é o Meclin, 1 comprimido.",
            startDate = startDate, days = 0,
            enabled = true,
            createdBy = "cuidador",
        ),
    )

    /** Contatos padrão sem números reais no repositório: cadastrados pelo cuidador. */
    fun defaultContacts(): List<EmergencyContact> = listOf(
        EmergencyContact(id = "evandro", name = "Evandro", priority = 1, pending = true),
        EmergencyContact(id = "ana-paula", name = "Ana Paula", priority = 2, pending = true),
        EmergencyContact(id = "amanda", name = "Amanda", priority = 3, pending = true),
    )

    /** Validação aplicada antes de salvar qualquer lembrete (também no Modo Cuidador). */
    fun validate(reminder: Reminder): String? = when {
        reminder.hour !in 0 until CUTOFF_HOUR -> "Lembretes não podem ser a partir das 21:00."
        reminder.minute !in 0..59 -> "Minuto inválido."
        reminder.message.isBlank() -> "A mensagem falada não pode ficar vazia."
        reminder.days < 0 -> "A duração em dias não pode ser negativa."
        reminder.startDate != null && !isValidDate(reminder.startDate) -> "Data inicial inválida (use AAAA-MM-DD)."
        else -> null
    }

    fun isValidDate(value: String): Boolean = try {
        LocalDate.parse(value)
        true
    } catch (_: DateTimeParseException) {
        false
    }

    /** Upsert por id: reaplicar a rotina não duplica lembretes. */
    fun upsert(current: List<Reminder>, reminder: Reminder): List<Reminder> {
        val idx = current.indexOfFirst { it.id == reminder.id }
        return if (idx < 0) current + reminder else current.toMutableList().also { it[idx] = reminder }
    }

    fun applyRoutine(current: List<Reminder>, routine: List<Reminder>, replaceAll: Boolean = false): List<Reminder> {
        var result = if (replaceAll) emptyList() else current
        routine.forEach { result = upsert(result, it) }
        return result
    }

    /** Texto exato a falar/notificar para o instante informado, conforme a janela de datas. */
    fun resolveMessage(reminder: Reminder, at: LocalDateTime): String? {
        val start = reminder.startDate?.let { runCatching { LocalDate.parse(it) }.getOrNull() }
        val date = at.toLocalDate()
        if (start != null) {
            val endExcl = if (reminder.days > 0) start.plusDays(reminder.days.toLong()) else null
            if (date.isBefore(start)) return reminder.messageBefore?.takeIf { it.isNotBlank() }
            if (endExcl != null && !date.isBefore(endExcl)) return reminder.messageAfter?.takeIf { it.isNotBlank() }
        }
        return reminder.message.takeIf { it.isNotBlank() }
    }

    /** Texto falado de cada hora: devolve os lembretes do horário, já resolvidos pela janela. */
    fun messagesForHour(
        reminders: List<Reminder>,
        hour: Int,
        date: LocalDate,
        enabledMaster: Boolean = true,
    ): List<Pair<Reminder, String>> {
        if (!enabledMaster || hour >= CUTOFF_HOUR) return emptyList()
        return reminders.filter { it.enabled && it.hour == hour }
            .mapNotNull { r -> resolveMessage(r, date.atTime(r.hour, r.minute))?.let { r to it } }
    }

    /** Instante local do próximo disparo de um lembrete, respeitando janela e corte das 21h. */
    fun nextOccurrence(reminder: Reminder, now: LocalDateTime): LocalDateTime? {
        if (!reminder.enabled || reminder.hour >= CUTOFF_HOUR) return null
        val start = reminder.startDate?.let { runCatching { LocalDate.parse(it) }.getOrNull() }
        val endExcl = if (start != null && reminder.days > 0) start.plusDays(reminder.days.toLong()) else null
        if (endExcl != null && reminder.messageAfter.isNullOrBlank()) {
            val lastAllowed = endExcl.minusDays(1)
            if (now.toLocalDate().isAfter(lastAllowed)) return null
        }
        var day = now.toLocalDate()
        if (start != null && reminder.messageBefore.isNullOrBlank() && day.isBefore(start)) {
            day = start
        }
        repeat(370) { // até 1 ano de busca, suficiente para janelas configuráveis
            val candidate = day.atTime(reminder.hour, reminder.minute)
            if (!candidate.isBefore(now)) {
                if (endExcl != null && !candidate.toLocalDate().isBefore(endExcl) && reminder.messageAfter.isNullOrBlank()) {
                    return null
                }
                if (resolveMessage(reminder, candidate) != null) return candidate
            }
            day = day.plusDays(1)
        }
        return null
    }

    /**
     * Recuperação após reboot: no máximo UM lembrete perdido, dentro da tolerância
     * e antes das 21:00; nunca despeja vários lembretes antigos.
     */
    fun recoverOneMissed(
        reminders: List<Reminder>,
        now: LocalDateTime,
        graceMinutes: Int = DEFAULT_LATE_GRACE_MINUTES,
        enabledMaster: Boolean = true,
    ): Pair<Reminder, String>? {
        if (!enabledMaster || now.hour >= CUTOFF_HOUR) return null
        return reminders.filter { it.enabled && it.hour < CUTOFF_HOUR }
            .mapNotNull { r ->
                val scheduled = now.toLocalDate().atTime(r.hour, r.minute)
                val minutesLate = java.time.Duration.between(scheduled, now).toMinutes()
                if (minutesLate in 1..graceMinutes.toLong()) {
                    resolveMessage(r, scheduled)?.let { r to it }
                } else null
            }
            .minByOrNull { (r, _) -> r.hour * 60 + r.minute }
    }

    /** Converte horário local para epoch millis usando o fuso do aparelho. */
    fun toEpochMillis(dateTime: LocalDateTime, zone: ZoneId = ZoneId.systemDefault()): Long =
        dateTime.atZone(zone).toInstant().toEpochMilli()
}
