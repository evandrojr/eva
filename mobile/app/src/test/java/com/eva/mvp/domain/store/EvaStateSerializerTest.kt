package com.eva.mvp.domain.store

import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.model.Reminder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.util.UUID

class EvaStateSerializerTest {

    @Test
    fun `round trip preserves reminders contacts adherence alerts and settings`() {
        val state = EvaState(
            settings = com.eva.mvp.domain.model.AppSettings(
                deviceName = "Celular de teste",
                speechRate = 0.9f,
                onboardingDone = true,
                consentAccepted = true,
            ),
            reminders = listOf(
                Reminder(id = "r1", name = "Meclin", hour = 8, minute = 0, message = "Tome o Meclin", startDate = "2026-12-21", days = 5),
            ),
            adherence = listOf(
                com.eva.mvp.domain.model.AdherenceRecord(
                    id = "a1",
                    reminderId = "r1",
                    dateKey = "2026-12-21",
                    status = com.eva.mvp.domain.model.AdherenceRecord.AdherenceStatus.TOMOU,
                    registeredAt = 1_000L,
                ),
            ),
            contacts = listOf(
                com.eva.mvp.domain.model.EmergencyContact(
                    id = "c1",
                    name = "Evandro",
                    phone = "+5571999990001",
                    priority = 1,
                ),
            ),
            helpIncidents = listOf(
                com.eva.mvp.domain.model.HelpIncident(
                    id = "h1",
                    level = com.eva.mvp.domain.model.HelpLevel.EMERGENCIA,
                    startedAt = 2_000L,
                    calmReply = "Calma",
                    smsSent = true,
                ),
            ),
            locations = listOf(
                com.eva.mvp.domain.model.LocationFix(
                    id = "l1",
                    latitude = -12.9,
                    longitude = -38.5,
                    accuracyM = 10f,
                    provider = "gps",
                    source = com.eva.mvp.domain.model.LocationFix.LocationSource.GPS,
                    capturedAt = 3_000L,
                ),
            ),
            deviceAlertEvents = listOf(
                com.eva.mvp.domain.model.DeviceAlertEvent(
                    id = "d1",
                    kind = com.eva.mvp.domain.model.DeviceAlertEvent.Kind.BATERIA_BAIXA,
                    at = 4_000L,
                    detail = "Bateria baixa",
                ),
            ),
        )

        val json = EvaStateSerializer.serialize(state)
        val restored = EvaStateSerializer.deserialize(json)

        assertEquals(state.settings.deviceName, restored.settings.deviceName)
        assertEquals(0.9f, restored.settings.speechRate, 0.0001f)
        assertEquals(state.reminders.size, restored.reminders.size)
        assertEquals("Meclin", restored.reminders.single().name)
        assertEquals(8, restored.reminders.single().hour)
        assertEquals(5, restored.reminders.single().days)
        assertEquals(1, restored.adherence.size)
        assertEquals(com.eva.mvp.domain.model.AdherenceRecord.AdherenceStatus.TOMOU, restored.adherence.single().status)
        assertEquals("+5571999990001", restored.contacts.single().phone)
        assertEquals(1, restored.helpIncidents.size)
        assertTrue(restored.helpIncidents.single().smsSent)
        assertEquals(1, restored.locations.size)
        assertEquals(-12.9, restored.locations.single().latitude, 0.0001)
        assertEquals(1, restored.deviceAlertEvents.size)
        assertEquals(com.eva.mvp.domain.model.DeviceAlertEvent.Kind.BATERIA_BAIXA, restored.deviceAlertEvents.single().kind)
    }

    @Test
    fun `deserialize tolerates empty json object and throws on malformed json`() {
        val restored = EvaStateSerializer.deserialize("{}")
        assertNotNull(restored)
        assertTrue(restored.reminders.isEmpty())
        assertTrue(restored.adherence.isEmpty())

        // JSON malformado é rejeitado em cima (o JsonFileStore o captura e faz fallback).
        try {
            EvaStateSerializer.deserialize("{ not valid json ")
            org.junit.Assert.fail("deveria lançar em JSON malformado")
        } catch (_: Exception) {
            // esperado
        }
    }

    @Test
    fun `serialize does not contain real phone numbers from defaults`() {
        val json = EvaStateSerializer.serialize(EvaState.initial())
        assertFalse(json.contains("+5571999990001"))
        // Os contatos padrão são pendentes sem telefone.
        assertTrue(EvaState.initial().contacts.all { it.phone.isEmpty() && it.pending })
    }
}

class JsonFileStoreTest {

    private fun tempFile(): File {
        val dir = File.createTempFile("eva-store-", ".dir")
        dir.deleteRecursively()
        dir.mkdirs()
        return File(dir, "state.json")
    }

    @Test
    fun `missing file returns initial state`() {
        val store = JsonFileStore(tempFile())
        val loaded = store.load()
        assertEquals(ReminderRulesDefault.size, loaded.reminders.size)
    }

    @Test
    fun `save and load round trips through json`() {
        val file = tempFile()
        val store = JsonFileStore(file)
        val state = EvaState(
            reminders = listOf(Reminder(id = "x", name = "X", hour = 7, minute = 30, message = "msg")),
        )
        store.save(state)
        val loaded = store.load()
        assertEquals(1, loaded.reminders.size)
        assertEquals("X", loaded.reminders.single().name)
        assertEquals("07:30", loaded.reminders.single().timeLabel)
    }

    @Test
    fun `corrupt main file is rotated to corrupt and falls back to backup`() {
        val file = tempFile()
        val store = JsonFileStore(file)

        // Grava um estado válido primeiro.
        val good = EvaState(reminders = listOf(Reminder(id = "ok", name = "OK", hour = 9, minute = 0, message = "m")))
        store.save(good)

        // Corrompe o arquivo principal.
        file.writeText("{ this is not json ")

        val loaded = store.load()
        // Cai para o backup (o estado anterior válido) ou inicial; nunca lança.
        assertNotNull(loaded)
        // O arquivo principal corrompido deve ter sido renomeado.
        val backups = file.parentFile.listFiles()?.filter { it.name.contains(".corrupt-") } ?: emptyList()
        assertTrue(backups.isNotEmpty())
    }

    @Test
    fun `erase removes the file and loads initial`() {
        val file = tempFile()
        val store = JsonFileStore(file)
        store.save(EvaState(reminders = listOf(Reminder(id = "x", name = "X", hour = 7, minute = 0, message = "m"))))
        store.erase()
        assertFalse(file.exists())
        // Após erase o arquivo e os backups são removidos: volta ao estado inicial (5 lembretes padrão).
        assertEquals(ReminderRulesDefault.size, store.load().reminders.size)
    }

    @Test
    fun `export json is valid and deserializable`() {
        val file = tempFile()
        val store = JsonFileStore(file)
        store.save(EvaState(reminders = listOf(Reminder(id = "y", name = "Y", hour = 10, minute = 0, message = "m"))))
        val json = store.exportJson()
        assertTrue(json.startsWith("{"))
        val loaded = EvaStateSerializer.deserialize(json)
        assertEquals(1, loaded.reminders.size)
    }
}

private object ReminderRulesDefault {
    // A rotina padrão tem 5 lembretes (6h, 8h, 12h, 14h, 20h).
    val size = 5
}