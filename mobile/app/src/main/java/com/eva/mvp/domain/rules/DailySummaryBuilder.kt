package com.eva.mvp.domain.rules

import com.eva.mvp.domain.model.AdherenceRecord
import com.eva.mvp.domain.model.DailySummary
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.model.ReminderLogEntry
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter

/**
 * Resumo diário das 21h30, 100% determinístico e local (sem IA, sem texto gerado).
 * Idempotente por dia: uma chamada para o mesmo dia devolve o mesmo conteúdo.
 */
object DailySummaryBuilder {
    private val dateFormat = DateTimeFormatter.ofPattern("dd/MM/yyyy")
    private val timeFormat = DateTimeFormatter.ofPattern("HH:mm")

    fun dateKey(at: Long, zone: ZoneId = ZoneId.systemDefault()): String =
        LocalDateTime.ofInstant(Instant.ofEpochMilli(at), zone).toLocalDate().toString()

    fun build(state: EvaState, at: Long, zone: ZoneId = ZoneId.systemDefault()): DailySummary {
        val dateTime = LocalDateTime.ofInstant(Instant.ofEpochMilli(at), zone)
        val date = dateTime.toLocalDate()
        val key = date.toString()
        val dayStart = date.atStartOfDay(zone).toInstant().toEpochMilli()
        val dayEnd = date.plusDays(1).atStartOfDay(zone).toInstant().toEpochMilli()

        val logs = state.reminderLogs.filter { it.sentAt in dayStart until dayEnd }
            .sortedBy { it.sentAt }
        val adherence = state.adherence.filter { it.dateKey == key }
        val incidents = state.helpIncidents.filter { it.startedAt in dayStart until dayEnd }
        val alerts = state.deviceAlertEvents.filter { it.at in dayStart until dayEnd }
        val lastLocation = state.locations.filter { it.capturedAt in dayStart until dayEnd }
            .maxByOrNull { it.capturedAt } ?: state.locations.maxByOrNull { it.capturedAt }

        val lines = mutableListOf<String>()
        lines += "Resumo do dia ${date.format(dateFormat)} às ${dateTime.format(timeFormat)}"
        lines += ""
        lines += "Lembretes enviados: ${logs.size}"
        if (logs.isEmpty()) {
            lines += "Nenhum lembrete enviado hoje."
        } else {
            logs.forEach { log ->
                val status = adherenceStatus(adherence, log)
                lines += "- ${timeOf(log.sentAt, zone)} ${log.name}: aviso enviado; $status"
            }
        }
        lines += ""
        lines += "Pedidos de ajuda: ${incidents.size}"
        if (incidents.isEmpty()) {
            lines += "Nenhum pedido de ajuda hoje."
        } else {
            incidents.forEach { inc ->
                val nivel = if (inc.level == com.eva.mvp.domain.model.HelpLevel.EMERGENCIA) "Socorro" else "Ajuda"
                lines += "- ${timeOf(inc.startedAt, zone)} $nivel: ${inc.status}; SMS ${if (inc.smsSent) "enviado" else "não enviado"}; ${inc.events.size} eventos"
            }
        }
        lines += ""
        lines += "Alertas do celular: ${alerts.size}"
        if (alerts.isEmpty()) {
            lines += "Nenhum alerta de bateria ou celular parado hoje."
        } else {
            alerts.forEach { a ->
                lines += "- ${timeOf(a.at, zone)} ${a.kind.name}: ${a.detail}"
            }
        }
        lines += ""
        lines += if (lastLocation == null) {
            "Última localização: nenhuma registrada."
        } else {
            val fonte = when (lastLocation.source) {
                com.eva.mvp.domain.model.LocationFix.LocationSource.GPS -> "GPS"
                com.eva.mvp.domain.model.LocationFix.LocationSource.REDE -> "rede"
                com.eva.mvp.domain.model.LocationFix.LocationSource.ULTIMO -> "último local"
            }
            "Última localização: ${lastLocation.latitude}, ${lastLocation.longitude} (fonte $fonte, ${timeOf(lastLocation.capturedAt, zone)}, ${lastLocation.mapsUrl})"
        }

        val tomorrow = date.plusDays(1)
        val next = state.reminders.filter { it.enabled }
            .mapNotNull { r ->
                val firstDate = r.startDate?.let { runCatching { LocalDate.parse(it) }.getOrNull() }
                val effectiveDate = if (firstDate != null && tomorrow.isBefore(firstDate)) firstDate else tomorrow
                ReminderRules.resolveMessage(r, effectiveDate.atTime(r.hour, r.minute))?.let { r to effectiveDate }
            }
            .sortedWith(compareBy<Pair<com.eva.mvp.domain.model.Reminder, LocalDate>> { it.second }.thenBy { it.first.hour }.thenBy { it.first.minute })
            .firstOrNull()
        lines += ""
        lines += if (next == null) {
            "Próximo lembrete: nenhum agendado amanhã."
        } else {
            "Próximo lembrete: ${next.second.format(dateFormat)} às %02d:%02d - %s".format(
                next.first.hour, next.first.minute, next.first.name
            )
        }
        lines += ""
        lines += "Gerado localmente pela Eva, sem IA e sem internet."

        return DailySummary(
            dateKey = key,
            generatedAt = at,
            text = lines.joinToString("\n"),
            remindersSent = logs.size,
            helpIncidents = incidents.size,
            deviceAlerts = alerts.size,
        )
    }

    /** Status registrado pelo cuidador; nunca afirma adesão sem registro explícito. */
    fun adherenceStatus(adherence: List<AdherenceRecord>, log: ReminderLogEntry): String {
        val record = adherence.lastOrNull {
            it.reminderId == log.reminderId &&
                it.dateKey == dateKey(log.sentAt)
        } ?: return "sem registro de adesão pelo cuidador"
        return when (record.status) {
            AdherenceRecord.AdherenceStatus.TOMOU -> "registrado pelo cuidador: tomou"
            AdherenceRecord.AdherenceStatus.NAO_TOMOU -> "registrado pelo cuidador: não tomou"
        }
    }

    private fun timeOf(at: Long, zone: ZoneId): String =
        LocalDateTime.ofInstant(Instant.ofEpochMilli(at), zone).format(timeFormat)
}
