package com.eva.mvp.domain.rules

import com.eva.mvp.domain.model.EmergencyContact
import com.eva.mvp.domain.model.HelpLevel
import com.eva.mvp.domain.model.HelpIncident
import com.eva.mvp.domain.model.LocationFix
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDateTime
import java.time.ZoneId

class SpeechRulesTest {

    @Test
    fun `sanitize removes articles before person names in Salvador style`() {
        assertEquals("Evandro ligou", SpeechRules.sanitize("o Evandro ligou"))
        assertEquals("Ana Paula chegou", SpeechRules.sanitize("a Ana Paula chegou"))
        assertEquals("Amanda foram", SpeechRules.sanitize("os Amanda foram"))
        assertEquals("de tio Paulo", SpeechRules.sanitize("do tio Paulo"))
        assertEquals("de Zete", SpeechRules.sanitize("da Zete"))
    }

    @Test
    fun `sanitize strips markdown emojis and links`() {
        assertEquals("olá mundo", SpeechRules.sanitize("olá _mundo_ 😀 "))
        assertEquals("veja", SpeechRules.sanitize("veja https://exemplo.com/x"))
    }

    @Test
    fun `speakable reads 192 as um nove dois`() {
        assertEquals("ligue para o SAMU um nove dois", SpeechRules.speakable("ligue para o SAMU 192"))
        assertFalse(SpeechRules.speakable("SAMU 192").contains("192"))
    }

    @Test
    fun `calm replies mention SAMU spoken and never ask if already took medicine`() {
        val emerg = SpeechRules.calmReply(HelpLevel.EMERGENCIA)
        val ajuda = SpeechRules.calmReply(HelpLevel.AJUDA)
        assertTrue(emerg.contains("um nove dois"))
        assertTrue(ajuda.contains("um nove dois"))
        assertFalse(emerg.contains("já tomou"))
        assertFalse(ajuda.contains("já tomou"))
        assertNotEquals(emerg, ajuda)
    }
}

class EmergencyRulesTest {

    private val zone = ZoneId.of("America/Sao_Paulo")
    private val now = LocalDateTime.of(2026, 12, 21, 10, 0).atZone(zone).toInstant().toEpochMilli()

    private fun contact(id: String, name: String, phone: String, priority: Int, pending: Boolean = false) =
        EmergencyContact(id = id, name = name, phone = phone, priority = priority, pending = pending)

    @Test
    fun `callPlan orders Evandro Ana Paula Amanda and skips pending or invalid`() {
        val contacts = listOf(
            contact("amanda", "Amanda", "+5571999990003", 3),
            contact("evandro", "Evandro", "+5571999990001", 1),
            contact("ana", "Ana Paula", "+5571999990002", 2),
            contact("pending", "Pendente", "", 0, pending = true),
            contact("bad", "Inválido", "123", 4),
        )
        val plan = EmergencyRules.callPlan(contacts)
        assertEquals(listOf("evandro", "ana", "amanda"), plan.map { it.id })
    }

    @Test
    fun `maskPhone keeps only last four digits`() {
        assertEquals("…0001", EmergencyRules.maskPhone("+5571999990001"))
        assertEquals("1234", EmergencyRules.maskPhone("1234"))
        assertEquals("", EmergencyRules.maskPhone(""))
    }

    @Test
    fun `isValidPhone accepts br and rejects short`() {
        assertTrue(EmergencyRules.isValidPhone("+5571999990001"))
        assertTrue(EmergencyRules.isValidPhone("71999990001"))
        assertFalse(EmergencyRules.isValidPhone("123"))
    }

    @Test
    fun `shouldSuppress enforces 60s cooldown and 120s dedupe per signature`() {
        assertFalse(EmergencyRules.shouldSuppress(now, 0L, null, HelpLevel.AJUDA))
        assertTrue(EmergencyRules.shouldSuppress(now, now - 30_000L, null, HelpLevel.AJUDA))
        assertFalse(EmergencyRules.shouldSuppress(now, now - 90_000L, null, HelpLevel.AJUDA))
        // Dentro da deduplicação (120s) com a mesma assinatura: suprime.
        assertTrue(EmergencyRules.shouldSuppress(now, now - 90_000L, EmergencyRules.signature(HelpLevel.AJUDA), HelpLevel.AJUDA))
        // Mesmo período mas assinatura diferente: não suprime (dedupe é por nível).
        assertFalse(EmergencyRules.shouldSuppress(now, now - 90_000L, EmergencyRules.signature(HelpLevel.EMERGENCIA), HelpLevel.AJUDA))
    }

    @Test
    fun `smsText has no article before names and includes location and SAMU`() {
        val loc = LocationFix(
            id = "l1",
            latitude = -12.9,
            longitude = -38.5,
            accuracyM = 20f,
            provider = "gps",
            source = LocationFix.LocationSource.GPS,
            capturedAt = now,
        )
        val sms = EmergencyRules.smsText(
            level = HelpLevel.EMERGENCIA,
            at = now,
            batteryPct = 12,
            charging = false,
            deviceName = "Celular da dona Zete",
            location = loc,
            zone = zone,
        )
        assertTrue(sms.contains("SOCORRO"))
        assertTrue(sms.contains("12%"))
        assertTrue(sms.contains("SAMU 192"))
        assertFalse(sms.contains("o Evandro"))
        assertTrue(sms.contains("maps"))
        // Sanitizado: sem markdown/links internos desnecessários; o mapsUrl é legítimo.
        assertFalse(sms.contains("  "))
    }

    @Test
    fun `smsText without location says it could not get it now`() {
        val sms = EmergencyRules.smsText(
            level = HelpLevel.AJUDA,
            at = now,
            batteryPct = null,
            charging = true,
            deviceName = "Celular",
            location = null,
            zone = zone,
        )
        assertTrue(sms.contains("AJUDA"))
        assertTrue(sms.contains("bateria não informada"))
        assertTrue(sms.contains("não consegui ver agora"))
    }

    @Test
    fun `call plan never auto-dials 192 and incident id is unique-ish`() {
        assertTrue(EmergencyRules.callPlan(emptyList()).isEmpty())
        val id1 = EmergencyRules.incidentId(now, 0)
        val id2 = EmergencyRules.incidentId(now, 1)
        assertNotEquals(id1, id2)
        assertTrue(id1.startsWith("help-"))
    }
}