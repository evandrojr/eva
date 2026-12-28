package com.eva.mvp.ui
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.eva.mvp.domain.model.AppSettings
import com.eva.mvp.domain.model.DeviceAlertConfig
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.store.EvaRepository

@Composable
fun AlertasTab(repo: EvaRepository, state: EvaState) {
    val cfg = state.deviceAlertConfig
    val s = state.settings

    fun updateCfg(transform: (DeviceAlertConfig) -> DeviceAlertConfig) = repo.updateDeviceAlertConfig(transform)
    fun updateSettings(transform: (AppSettings) -> AppSettings) = repo.updateSettings(transform)

    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
        SectionTitle("Bateria e celular parado")
        MutedText("Regras locais e determinísticas. Não existe detecção de queda nem uso de acelerômetro: \"celular parado\" significa apenas ausência de interação durante o dia.")
        EvaCard {
            SwitchRow("Alertas do aparelho ligados", cfg.enabled, { enabled -> updateCfg { c -> c.copy(enabled = enabled) } })
            MutedText("Bateria baixa em ${cfg.lowPct}% e crítica em ${cfg.criticalPct}%; volta a avisar ao chegar a ${cfg.rearmPct}% ou ao carregar.")
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                IntBox("Baixa (%)", cfg.lowPct, 1..99) { updateCfg { c -> c.copy(lowPct = it) } }
                IntBox("Crítica (%)", cfg.criticalPct, 1..99) { updateCfg { c -> c.copy(criticalPct = it) } }
                IntBox("Rearmar (%)", cfg.rearmPct, 2..100) { updateCfg { c -> c.copy(rearmPct = it) } }
            }
            IntBox("Horas parado para avisar", cfg.idleHours.toInt(), 1..24) {
                updateCfg { c -> c.copy(idleHours = it.toFloat()) }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                IntBox("Janela dia início (h)", cfg.dayStartHour, 0..23) { updateCfg { c -> c.copy(dayStartHour = it) } }
                IntBox("Janela dia fim (h)", cfg.dayEndHour, 0..23) { updateCfg { c -> c.copy(dayEndHour = it) } }
            }
            MutedText("A noite não conta para \"celular parado\" e um novo dia zera a contagem.")
            SwitchRow("Falar aviso de bateria", cfg.speakEnabled, { updateCfg { c -> c.copy(speakEnabled = it) } })
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                IntBox("Fala início (h)", cfg.speakStartHour, 0..23) { updateCfg { c -> c.copy(speakStartHour = it) } }
                IntBox("Fala fim (h)", cfg.speakEndHour, 0..23) { updateCfg { c -> c.copy(speakEndHour = it) } }
            }
            IntBox("Intervalo entre falas (min)", cfg.speakCooldownMin, 1..240) { updateCfg { c -> c.copy(speakCooldownMin = it) } }
            IntBox("Intervalo entre alertas (min)", cfg.cooldownMin, 1..240) { updateCfg { c -> c.copy(cooldownMin = it) } }
            LabeledField("Frase falada (pt-BR, determinística)", cfg.speakText, { text -> updateCfg { c -> c.copy(speakText = text) } }, singleLine = false)
        }

        SectionTitle("Voz, SMS e socorro")
        EvaCard {
            SwitchRow("Voz ligada", s.voiceEnabled, { enabled -> updateSettings { st -> st.copy(voiceEnabled = enabled) } })
            SwitchRow("Enviar SMS para a família", s.smsEnabled, { enabled -> updateSettings { st -> st.copy(smsEnabled = enabled) } })
            IntBox("Velocidade da voz (10 = 1.0x)", (s.speechRate * 10).toInt(), 5..15) {
                updateSettings { st -> st.copy(speechRate = it / 10f) }
            }
            LabeledField("Nome do aparelho nos SMS", s.deviceName, { updateSettings { st -> st.copy(deviceName = it) } })
            IntBox("Tempo de espera de ligação (s)", s.callTimeoutSec, 10..180) { updateSettings { st -> st.copy(callTimeoutSec = it) } }
            IntBox("Cooldown do socorro (s)", s.helpCooldownSec, 10..600) { updateSettings { st -> st.copy(helpCooldownSec = it) } }
            IntBox("Deduplicação do socorro (s)", s.helpDedupeSec, 20..900) { updateSettings { st -> st.copy(helpDedupeSec = it) } }
            MutedText("O socorro não liga para o 192 automaticamente e não usa gatilho por voz.")
        }

        SectionTitle("Resumo diário")
        EvaCard {
            SwitchRow("Resumo das 21h30 ligado", s.summaryEnabled, { updateSettings { st -> st.copy(summaryEnabled = it) } })
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                IntBox("Hora", s.summaryHour, 0..23) { updateSettings { st -> st.copy(summaryHour = it) } }
                IntBox("Minuto", s.summaryMinute, 0..59) { updateSettings { st -> st.copy(summaryMinute = it) } }
            }
            MutedText("Texto montado localmente a partir dos registros: sem IA e sem afirmação de adesão sem registro do cuidador.")
        }
    }
}

@Composable
private fun IntBox(
    label: String,
    value: Int,
    range: IntRange,
    modifier: androidx.compose.ui.Modifier = androidx.compose.ui.Modifier,
    onChange: (Int) -> Unit,
) {
    Box(modifier = modifier.fillMaxWidth()) {
        var text by remember(value) { mutableStateOf(value.toString()) }
        LabeledField(label, text, { input ->
            val digits = input.filter { it.isDigit() }
            text = digits
            val n = digits.toIntOrNull()
            if (n != null && n in range) onChange(n)
        })
    }
}
