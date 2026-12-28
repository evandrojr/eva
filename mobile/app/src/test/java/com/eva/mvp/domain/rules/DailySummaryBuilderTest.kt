package com.eva.mvp.domain.rules

import com.eva.mvp.domain.model.AdherenceRecord
import com.eva.mvp.domain.model.DailySummary
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.model.HelpIncident
import com.eva.mvp.domain.model.HelpLevel
import com.eva.mvp.domain.model.LocationFix
import com.eva.mvp.domain.model.Reminder
import com.eva.mvp.domain.model.ReminderLogEntry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId

class DailySummaryBuilderTest {

    private val zone = ZoneId.of("America/Sao_Paulo")
    private val day = LocalDate.of(2026, 12, 21)
    private val at: (Int, Int) -> Long = { h, m ->
        val ldt = LocalDateTime.of(day, java.time.LocalTime.of(h, m))
        ldt.atZone(zone).toInstant().toEpochMilli()
    }

    private fun log(id: String, reminderId: String, name: String, sentAt: Long, message: String = "msg") =
        ReminderLogEntry(id = id, reminderId = reminderId, name = name, message = message, sentAt = sentAt)

    private fun adherence(reminderId: String, dateKey: String, status: AdherenceRecord.AdherenceStatus, at: Long) =
        AdherenceRecord(
            id = "a-$reminderId-$dateKey",
            reminderId = reminderId,
            dateKey = dateKey,
            status = status,
            registeredAt = at,
        )

    @Test
    fun `empty day says no reminders no incidents no alerts and last location none`() {
        val summary = DailySummaryBuilder.build(EvaState(), at(21, 30), zone)
        assertTrue(summary.text.contains("Nenhum lembrete enviado hoje."))
        assertTrue(summary.text.contains("Nenhum pedido de ajuda hoje."))
        assertTrue(summary.text.contains("Nenhum alerta de bateria ou celular parado hoje."))
        assertTrue(summary.text.contains("nenhuma registrada"))
        assertFalse(summary.text.contains("tomou")) // nunca afirma adesão sem registro
        assertEquals(0, summary.remindersSent)
        assertEquals(0, summary.helpIncidents)
        assertEquals(0, summary.deviceAlerts)
    }

    @Test
    fun `logs and adherence are summarized without claiming unrecorded doses`() {
        val state = EvaState(
            reminderLogs = listOf(
                log("1", "mae-08h", "Remédio 8h", at(8, 0)),
                log("2", "mae-12h", "Remédio 12h", at(12, 0)),
            ),
            adherence = listOf(
                adherence("mae-08h", day.toString(), AdherenceRecord.AdherenceStatus.TOMOU, at(8, 5)),
                // 12h sem registro do cuidador.
            ),
        )
        val summary = DailySummaryBuilder.build(state, at(21, 30), zone)
        assertEquals(2, summary.remindersSent)
        assertTrue(summary.text.contains("08:00 Remédio 8h: aviso enviado; registrado pelo cuidador: tomou"))
        // Sem registro, o texto não pode afirmar que tomou.
        val twelveLine = summary.text.lines().first { it.contains("12:00 Remédio 12h") }
        assertFalse(twelveLine.contains("tomou"))
        assertTrue(twelveLine.contains("sem registro"))
    }

    @Test
    fun `help incidents and device alerts are counted and described`() {
        val state = EvaState(
            helpIncidents = listOf(
                HelpIncident(
                    id = "h1",
                    level = HelpLevel.EMERGENCIA,
                    startedAt = at(15, 0),
                    status = "concluido",
                    calmReply = "Calma",
                    smsSent = true,
                    events = emptyList(),
                ),
            ),
            deviceAlertEvents = listOf(
                com.eva.mvp.domain.model.DeviceAlertEvent(
                    id = "d1",
                    kind = com.eva.mvp.domain.model.DeviceAlertEvent.Kind.BATERIA_BAIXA,
                    at = at(18, 0),
                    detail = "Bateria baixa: 12%",
                ),
            ),
            locations = listOf(
                LocationFix(
                    id = "loc",
                    latitude = -12.9,
                    longitude = -38.5,
                    accuracyM = 10f,
                    provider = "gps",
                    source = LocationFix.LocationSource.GPS,
                    capturedAt = at(9, 0),
                ),
            ),
        )
        val summary = DailySummaryBuilder.build(state, at(21, 30), zone)
        assertEquals(1, summary.helpIncidents)
        assertEquals(1, summary.deviceAlerts)
        assertTrue(summary.text.contains("Socorro"))
        assertTrue(summary.text.contains("SMS enviado"))
        assertTrue(summary.text.contains("Bateria baixa"))
        assertTrue(summary.text.contains("-12.9"))
        assertTrue(summary.text.contains("GPS"))
    }

    @Test
    fun `next reminder is the next enabled one after today`() {
        val state = EvaState(
            reminders = listOf(
                Reminder(id = "a", name = "A", hour = 6, minute = 0, message = "m"),
                Reminder(id = "b", name = "B", hour = 12, minute = 0, message = "m"),
                Reminder(id = "c", name = "C", hour = 20, minute = 0, message = "m"),
                Reminder(id = "off", name = "Off", hour = 9, minute = 0, message = "m", enabled = false),
            ),
        )
        val summary = DailySummaryBuilder.build(state, at(21, 30), zone)
        assertTrue(summary.text.contains("Próximo lembrete: 22/12/2026 às 06:00 - A"))
    }

    @Test
    fun `summary is deterministic for same input`() {
        val state = EvaState(
            reminderLogs = listOf(log("1", "mae-06h", "Remédio 6h", at(6, 0))),
            adherence = listOf(adherence("mae-06h", day.toString(), AdherenceRecord.AdherenceStatus.TOMOU, at(6, 1))),
        )
        val a = DailySummaryBuilder.build(state, at(21, 30), zone)
        val b = DailySummaryBuilder.build(state, at(21, 30), zone)
        assertEquals(a.text, b.text)
        assertEquals(a.dateKey, b.dateKey)
        assertEquals(day.toString(), a.dateKey)
        assertNotNull(a)
    }

    @Test
    fun `adherenceStatus never infers from a log alone`() {
        val log = ReminderLogEntry("1", "r", "R", "m", at(8, 0))
        assertTrue(DailySummaryBuilder.adherenceStatus(emptyList(), log).contains("sem registro"))
        val recorded = listOf(
            AdherenceRecord("1", "r", day.toString(), AdherenceRecord.AdherenceStatus.TOMOU, at(8, 1)),
        )
        assertTrue(DailySummaryBuilder.adherenceStatus(recorded, log).contains("tomou"))
        val notTaken = listOf(
            AdherenceRecord("2", "r", day.toString(), AdherenceRecord.AdherenceStatus.NAO_TOMOU, at(8, 1)),
        )
        assertTrue(DailySummaryBuilder.adherenceStatus(notTaken, log).contains("não tomou"))
    }
}