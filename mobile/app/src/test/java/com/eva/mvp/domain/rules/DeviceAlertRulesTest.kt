package com.eva.mvp.domain.rules

import com.eva.mvp.domain.model.DeviceAlertConfig
import com.eva.mvp.domain.model.DeviceAlertEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDateTime
import java.time.ZoneId

class DeviceAlertRulesTest {

    private val zone = ZoneId.of("America/Sao_Paulo")

    private fun at(hour: Int, minute: Int = 0): Long =
        LocalDateTime.of(2026, 12, 21, hour, minute).atZone(zone).toInstant().toEpochMilli()

    private fun evaluate(
        state: DeviceAlertRules.State = DeviceAlertRules.State(),
        cfg: DeviceAlertConfig = DeviceAlertConfig(),
        battery: DeviceAlertRules.BatterySnapshot = DeviceAlertRules.BatterySnapshot(80, false),
        lastInteraction: Long = 0L,
        now: Long = at(12),
    ) = DeviceAlertRules.evaluate(state, cfg, battery, lastInteraction, now, zone)

    @Test
    fun `low battery below threshold fires once and rearms at rearm percent`() {
        val low = DeviceAlertRules.BatterySnapshot(10, false)
        val first = evaluate(battery = low, now = at(10))
        assertEquals(1, first.events.size)
        assertEquals(DeviceAlertEvent.Kind.BATERIA_BAIXA, first.events.first().kind)
        assertTrue(first.state.lowSent)

        // Mesmo nível em seguida não repete dentro do cooldown.
        val again = evaluate(state = first.state, battery = low, now = at(10) + 60_000L)
        assertTrue(again.events.isEmpty())

        // Ao recarregar, rearma.
        val charged = evaluate(state = first.state, battery = DeviceAlertRules.BatterySnapshot(80, true), now = at(10) + 120_000L)
        assertFalse(charged.state.lowSent)
        assertTrue(charged.events.isEmpty())
    }

    @Test
    fun `critical battery fires critical and not low again`() {
        val crit = DeviceAlertRules.BatterySnapshot(3, false)
        val r = evaluate(battery = crit, now = at(12))
        assertEquals(1, r.events.size)
        assertEquals(DeviceAlertEvent.Kind.BATERIA_CRITICA, r.events.first().kind)
        assertTrue(r.state.criticalSent)
        assertTrue(r.state.lowSent)
    }

    @Test
    fun `battery rearm below low but above rearm does not rearm and stays quiet`() {
        val first = evaluate(battery = DeviceAlertRules.BatterySnapshot(10, false), now = at(10))
        assertTrue(first.state.lowSent)
        // 18% (< rearm 20, > low 15): sem evento e sem rearme.
        val mid = evaluate(state = first.state, battery = DeviceAlertRules.BatterySnapshot(18, false), now = at(11))
        assertTrue(mid.events.isEmpty())
        assertTrue(mid.state.lowSent)
    }

    @Test
    fun `speak window controls spoken battery text and outside it is silent`() {
        val cfg = DeviceAlertConfig(speakEnabled = true, speakStartHour = 7, speakEndHour = 21, speakCooldownMin = 30)
        val inside = evaluate(state = DeviceAlertRules.State(), cfg = cfg, battery = DeviceAlertRules.BatterySnapshot(8, false), now = at(9))
        assertNotNull(inside.speakText)

        val outside = evaluate(state = DeviceAlertRules.State(), cfg = cfg, battery = DeviceAlertRules.BatterySnapshot(8, false), now = at(22))
        assertNull(outside.speakText)
    }

    @Test
    fun `idle phone during day fires after idle hours and resets when interacted`() {
        val cfg = DeviceAlertConfig(idleHours = 4f, dayStartHour = 8, dayEndHour = 21, cooldownMin = 60)
        val start = at(8)
        // Sem interação por 4h (8h -> 12h).
        val idle = evaluate(
            state = DeviceAlertRules.State(idleSince = start, idleDay = "2026-12-21"),
            cfg = cfg,
            battery = DeviceAlertRules.BatterySnapshot(80, false),
            lastInteraction = start,
            now = at(12),
        )
        assertEquals(1, idle.events.size)
        assertEquals(DeviceAlertEvent.Kind.CELULAR_PARADO, idle.events.first().kind)
        assertTrue(idle.state.idleSent)

        // Com interação, zera o envio e o idle.
        val used = evaluate(
            state = idle.state,
            cfg = cfg,
            battery = DeviceAlertRules.BatterySnapshot(80, false),
            lastInteraction = at(12) + 60_000L,
            now = at(12) + 120_000L,
        )
        assertTrue(used.events.isEmpty())
        assertFalse(used.state.idleSent)
    }

    @Test
    fun `idle phone does not fire at night`() {
        val cfg = DeviceAlertConfig(idleHours = 4f, dayStartHour = 8, dayEndHour = 21)
        val r = evaluate(
            state = DeviceAlertRules.State(idleSince = at(20), idleDay = "2026-12-21"),
            cfg = cfg,
            battery = DeviceAlertRules.BatterySnapshot(80, false),
            lastInteraction = at(20),
            now = at(23),
        )
        assertTrue(r.events.none { it.kind == DeviceAlertEvent.Kind.CELULAR_PARADO })
    }

    @Test
    fun `new day resets idle count`() {
        val cfg = DeviceAlertConfig(idleHours = 4f, dayStartHour = 8, dayEndHour = 21)
        val r = evaluate(
            state = DeviceAlertRules.State(idleSince = at(8), idleDay = "2026-12-20"),
            cfg = cfg,
            battery = DeviceAlertRules.BatterySnapshot(80, false),
            lastInteraction = 0L,
            now = at(9), // 2026-12-21 09:00
        )
        // Dia novo -> idleSince reajustado, sem evento de idle ainda (só 1h).
        assertTrue(r.events.none { it.kind == DeviceAlertEvent.Kind.CELULAR_PARADO })
        assertEquals("2026-12-21", r.state.idleDay)
    }

    @Test
    fun `disabled config produces no events`() {
        val r = evaluate(state = DeviceAlertRules.State(), cfg = DeviceAlertConfig(enabled = false), battery = DeviceAlertRules.BatterySnapshot(2, false), now = at(12))
        assertTrue(r.events.isEmpty())
        assertNull(r.speakText)
    }

    @Test
    fun `never uses accelerometer or fall detection`() {
        // Não existe qualquer caminho de queda; avaliação só usa bateria e interação.
        val r = evaluate(battery = DeviceAlertRules.BatterySnapshot(100, false), now = at(12))
        assertTrue(r.events.isEmpty())
        // Pode registrar idleSince/dia, mas sem eventos de queda/acrelerômetro.
        assertFalse(r.state.criticalSent)
        assertFalse(r.state.lowSent)
    }
}