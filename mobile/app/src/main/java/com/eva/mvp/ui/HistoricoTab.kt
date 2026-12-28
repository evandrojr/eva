package com.eva.mvp.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.rules.DeviceAlertRules

@Composable
fun HistoricoTab(state: EvaState) {
    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
        SectionTitle("Histórico local")
        MutedText("Tudo fica somente neste aparelho, criptografado. Nenhum dado é enviado a servidor de IA ou nuvem.")

        SectionTitle("Pedidos de ajuda (${state.helpIncidents.size})")
        state.helpIncidents.takeLast(20).reversed().forEach { inc ->
            EvaCard {
                BodyText("${DeviceAlertRules.localTime(inc.startedAt)} — ${inc.level.name}: ${inc.status}", size = 20.sp)
                MutedText("Origem: ${inc.origin}; bateria ${inc.batteryPct?.let { "$it%" } ?: "não informada"}; SMS ${if (inc.smsSent) "enviado" else "não enviado"}")
                BodyText("Resposta falada: ${inc.calmReply}", size = 17.sp)
                inc.events.takeLast(12).forEach { e ->
                    val who = e.contactName?.let { "$it ${e.phoneMasked.orEmpty()}" } ?: ""
                    MutedText("• ${DeviceAlertRules.localTime(e.at)} ${e.type} $who ${e.detail.orEmpty()}")
                }
            }
        }
        if (state.helpIncidents.isEmpty()) MutedText("Nenhum pedido de ajuda registrado.")

        SectionTitle("Avisos de remédio (${state.reminderLogs.size})")
        EvaCard {
            if (state.reminderLogs.isEmpty()) MutedText("Nenhum aviso enviado ainda.")
            state.reminderLogs.takeLast(40).reversed().forEach { log ->
                Column(modifier = Modifier.padding(vertical = 4.dp)) {
                    BodyText("${DeviceAlertRules.localTime(log.sentAt)} — ${log.name}", size = 18.sp)
                    MutedText("${log.status.name}${if (log.spoken) ", falado" else ", sem voz"}${if (log.late) ", atrasado" else ""}")
                }
                HorizontalDivider()
            }
        }

        SectionTitle("Alertas do aparelho (${state.deviceAlertEvents.size})")
        EvaCard {
            if (state.deviceAlertEvents.isEmpty()) MutedText("Nenhum alerta de bateria ou celular parado.")
            state.deviceAlertEvents.takeLast(30).reversed().forEach { e ->
                BodyText("${DeviceAlertRules.localTime(e.at)} — ${e.kind.name.replace('_', ' ')}", size = 18.sp)
                MutedText("${e.detail} | SMS ${if (e.smsSent) "enviado" else "não enviado"}")
            }
        }

        SectionTitle("Localizações guardadas (${state.locations.size})")
        EvaCard {
            if (state.locations.isEmpty()) MutedText("Nenhuma localização registrada.")
            state.locations.takeLast(20).reversed().forEach { loc ->
                val fonte = when (loc.source) {
                    com.eva.mvp.domain.model.LocationFix.LocationSource.GPS -> "GPS"
                    com.eva.mvp.domain.model.LocationFix.LocationSource.REDE -> "rede"
                    com.eva.mvp.domain.model.LocationFix.LocationSource.ULTIMO -> "último local"
                }
                BodyText("${DeviceAlertRules.localTime(loc.capturedAt)} — ${"%.5f".format(loc.latitude)}, ${"%.5f".format(loc.longitude)}", size = 18.sp)
                MutedText("Fonte $fonte, precisão ${loc.accuracyM.toInt()} m${if (loc.stale) " (último local conhecido, não medido agora)" else ""}")
            }
        }
        androidx.compose.material3.Text("Link de mapa (somente texto; a Eva não abre internet):", fontSize = 16.sp, color = androidx.compose.material3.MaterialTheme.colorScheme.onSurfaceVariant)
        state.locations.maxByOrNull { it.capturedAt }?.let {
            androidx.compose.material3.Text(it.mapsUrl, fontSize = 15.sp)
        }
    }
}
