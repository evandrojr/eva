package com.eva.mvp.ui
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.eva.mvp.domain.model.AdherenceRecord
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.rules.DailySummaryBuilder
import com.eva.mvp.domain.rules.DeviceAlertRules
import com.eva.mvp.domain.store.EvaRepository
import com.eva.mvp.platform.EvaCareService
import java.time.LocalDate

@Composable
fun ResumoTab(repo: EvaRepository, state: EvaState) {
    val context = LocalContext.current
    val today = LocalDate.now().toString()
    var text by remember { mutableStateOf(repo.getOrBuildDailySummary().text) }
    var feedback by remember { mutableStateOf<String?>(null) }

    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
        SectionTitle("Resumo das 21h30")
        MutedText("Montado localmente, sem IA, a partir dos avisos enviados, do que o cuidador registrou, dos pedidos de ajuda, dos alertas e da última localização.")
        BigButton("Atualizar resumo de hoje", onClick = {
            text = repo.getOrBuildDailySummary().text
            feedback = "Resumo de hoje recalculado."
        })
        BigButton("Gerar e enviar resumo agora (notificação + SMS)", onClick = {
            EvaCareService.start(context, EvaCareService.summaryIntent(context))
            feedback = "Envio do resumo disparado."
        })
        EvaCard { BodyText(text, size = 18.sp) }
        if (feedback != null) MutedText(feedback!!)

        SectionTitle("Registrar adesão de hoje ($today)")
        MutedText("Somente o cuidador registra. A dona Zete nunca é cobrada nem precisa confirmar \"já tomei\".")
        state.reminders.sortedBy { it.hour * 60 + it.minute }.forEach { r ->
            val current = state.adherence.lastOrNull { it.reminderId == r.id && it.dateKey == today }
            EvaCard {
                BodyText("%02d:%02d — %s".format(r.hour, r.minute, r.name), size = 20.sp)
                MutedText("Registro atual: " + when (current?.status) {
                    AdherenceRecord.AdherenceStatus.TOMOU -> "tomou"
                    AdherenceRecord.AdherenceStatus.NAO_TOMOU -> "não tomou"
                    null -> "sem registro"
                })
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
                        SecondaryButton("Tomou", onClick = {
                            repo.registerAdherence(r.id, today, AdherenceRecord.AdherenceStatus.TOMOU)
                            text = DailySummaryBuilder.build(repo.current(), System.currentTimeMillis()).text
                            feedback = "Adesão registrada para ${r.name}."
                        })
                    }
                    androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
                        SecondaryButton("Não tomou", onClick = {
                            repo.registerAdherence(r.id, today, AdherenceRecord.AdherenceStatus.NAO_TOMOU)
                            text = DailySummaryBuilder.build(repo.current(), System.currentTimeMillis()).text
                            feedback = "Registro de não tomou salvo."
                        })
                    }
                }
            }
        }

        if (state.summaries.isNotEmpty()) {
            SectionTitle("Resumos anteriores")
            state.summaries.takeLast(7).reversed().forEach { sum ->
                EvaCard {
                    BodyText("${sum.dateKey} — ${sum.remindersSent} aviso(s), ${sum.helpIncidents} pedido(s) de ajuda, ${sum.deviceAlerts} alerta(s)", size = 19.sp)
                    MutedText("SMS: ${if (sum.smsSent) "enviado" else "não enviado"}${sum.sentAt?.let { " às " + DeviceAlertRules.localTime(it) } ?: ""}")
                    MutedText(sum.text, size = 16.sp)
                }
            }
        }
    }
}
