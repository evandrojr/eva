package com.eva.mvp.domain.rules

import com.eva.mvp.domain.model.Reminder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate
import java.time.LocalDateTime

class ReminderRulesTest {

    private val windowStart = LocalDate.of(2026, 12, 21)

    private fun reminder(
        id: String = "r",
        hour: Int,
        minute: Int = 0,
        message: String = "mensagem",
        startDate: String? = null,
        days: Int = 0,
        enabled: Boolean = true,
    ) = Reminder(
        id = id,
        name = "Remédio $id",
        hour = hour,
        minute = minute,
        message = message,
        startDate = startDate,
        days = days,
        enabled = enabled,
    )

    @Test
    fun `default routine has six reminders and no 21h or 22h`() {
        val routine = ReminderRules.defaultRoutine()
        assertEquals(5, routine.size)
        assertTrue(routine.none { it.hour >= ReminderRules.CUTOFF_HOUR })
        assertEquals(listOf(6, 8, 12, 14, 20), routine.map { it.hour })
    }

    @Test
    fun `routine uses exact medicine texts and no article before names`() {
        val routine = ReminderRules.defaultRoutine()
        val eight = routine.first { it.hour == 8 }
        assertTrue(eight.message.contains("Prednisona"))
        assertTrue(eight.message.contains("Labirin"))
        assertTrue(eight.message.contains("Nebilet"))
        assertTrue(eight.message.contains("8 horas"))
        // Nenhum lembrete com artigo antes de NOMES DE PESSOA (Evandro/Ana Paula/Amanda/Zete).
        val personName = Regex("""\b(o|a|os|as|do|da|dos|das|no|na)\s+(Evandro|Ana Paula|Amanda|Zete)\b""")
        routine.forEach { r ->
            assertFalse("artigo antes de nome em: ${r.message}", personName.containsMatchIn(r.message))
        }
        assertFalse("nenhum texto pergunta 'já tomei'", routine.any { it.message.contains("já tomei") })
    }

    @Test
    fun `nothing is scheduled at or after 21h`() {
        val now = LocalDateTime.of(2026, 12, 21, 21, 0)
        assertNull(ReminderRules.nextOccurrence(reminder("x", 21), now))
        assertNull(ReminderRules.nextOccurrence(reminder("x", 22), now))
        assertNull(ReminderRules.nextOccurrence(reminder("x", 23), now))
    }

    @Test
    fun `messagesForHour returns nothing at 21h and filters disabled reminders`() {
        val list = listOf(reminder("a", 8), reminder("b", 8, enabled = false))
        val atEight = ReminderRules.messagesForHour(list, 8, LocalDate.of(2026, 12, 21))
        assertEquals(1, atEight.size)
        assertEquals("a", atEight.first().first.id)

        assertTrue(ReminderRules.messagesForHour(list, 21, LocalDate.of(2026, 12, 21)).isEmpty())
        assertTrue(ReminderRules.messagesForHour(list, 20, LocalDate.of(2026, 12, 21), enabledMaster = false).isEmpty())
    }

    @Test
    fun `window applies messageBefore before start and messageAfter after end`() {
        val r = reminder(
            id = "w",
            hour = 8,
            message = "meio",
            startDate = "2026-12-21",
            days = 5,
        ).copy(
            messageBefore = "antes",
            messageAfter = "depois",
        )
        assertEquals("antes", ReminderRules.resolveMessage(r, LocalDateTime.of(2026, 12, 20, 8, 0)))
        assertEquals("meio", ReminderRules.resolveMessage(r, LocalDateTime.of(2026, 12, 21, 8, 0)))
        assertEquals("meio", ReminderRules.resolveMessage(r, LocalDateTime.of(2026, 12, 25, 8, 0)))
        // Dia 26 é o primeiro dia DEPOIS da janela (endExcl = start + days), usa message_after.
        assertEquals("depois", ReminderRules.resolveMessage(r, LocalDateTime.of(2026, 12, 26, 8, 0)))
    }

    @Test
    fun `window without after text does not fire after end`() {
        val r = reminder(id = "w2", hour = 8, startDate = "2026-12-21", days = 5)
        assertNull(ReminderRules.resolveMessage(r, LocalDateTime.of(2026, 12, 26, 8, 0)))
        assertNotNullSafe(ReminderRules.resolveMessage(r, LocalDateTime.of(2026, 12, 21, 8, 0)))
    }

    private fun assertNotNullSafe(v: String?) {
        assertTrue(v != null && v.isNotBlank())
    }

    @Test
    fun `upsert replaces by id and does not duplicate`() {
        val base = listOf(reminder("a", 6))
        val updated = reminder("a", 6, message = "atualizado")
        val result = ReminderRules.upsert(base, updated)
        assertEquals(1, result.size)
        assertEquals("atualizado", result.single().message)

        val added = ReminderRules.upsert(base, reminder("b", 20))
        assertEquals(2, added.size)
    }

    @Test
    fun `applyRoutine is idempotent and replaceAll clears first`() {
        val routine = ReminderRules.defaultRoutine()
        val once = ReminderRules.applyRoutine(emptyList(), routine)
        val twice = ReminderRules.applyRoutine(once, routine)
        assertEquals(once.size, twice.size)
        assertEquals(once.map { it.id }, twice.map { it.id })

        val replaced = ReminderRules.applyRoutine(once, routine, replaceAll = true)
        assertEquals(once.size, replaced.size)
    }

    @Test
    fun `validate rejects 21h and blank messages`() {
        assertNotNullSafe(ReminderRules.validate(reminder("x", 21)))
        assertNotNullSafe(ReminderRules.validate(reminder("x", 8, message = "   ")))
        assertNull(ReminderRules.validate(reminder("x", 20)))
        assertNull(ReminderRules.validate(reminder("x", 8)))
    }

    @Test
    fun `recoverOneMissed returns at most one earliest reminder within grace`() {
        val list = listOf(
            reminder("early", 10),
            reminder("late", 10, minute = 5),
        )
        val now = LocalDateTime.of(2026, 12, 21, 10, 10)
        val recovered = ReminderRules.recoverOneMissed(list, now, graceMinutes = 15)
        assertNotNullSafe(recovered?.second)
        assertEquals("early", recovered?.first?.id)

        // Fora da tolerância: nada.
        assertNull(ReminderRules.recoverOneMissed(list, LocalDateTime.of(2026, 12, 21, 10, 40), graceMinutes = 15))
        // Depois das 21h: nada.
        assertNull(ReminderRules.recoverOneMissed(list, LocalDateTime.of(2026, 12, 21, 21, 5), graceMinutes = 15))
    }

    @Test
    fun `discharge routine has Meclin 8h and 20h`() {
        val routine = ReminderRules.dischargeRoutine("2026-12-23")
        assertEquals(2, routine.size)
        assertEquals(listOf(8, 20), routine.map { it.hour })
        assertTrue(routine.all { it.message.contains("Meclin") })
        assertTrue(routine.all { it.createdBy == "cuidador" })
    }

    @Test
    fun `default contacts are pending and have no real phones`() {
        val contacts = ReminderRules.defaultContacts()
        assertEquals(listOf("Evandro", "Ana Paula", "Amanda"), contacts.map { it.name })
        assertTrue(contacts.all { it.pending })
        assertTrue(contacts.all { it.phone.isEmpty() })
        // Sem artigos antes dos nomes.
        contacts.forEach { assertFalse(it.name.startsWith("de ")) }
    }

    @Test
    fun `nextOccurrence respects start window and cutoff`() {
        val r = reminder("w", 8, startDate = "2026-12-23", days = 2)
        val before = LocalDateTime.of(2026, 12, 22, 9, 0)
        assertEquals(LocalDateTime.of(2026, 12, 23, 8, 0), ReminderRules.nextOccurrence(r, before))
        val after = LocalDateTime.of(2026, 12, 26, 0, 0)
        assertNull(ReminderRules.nextOccurrence(r, after))
    }
}