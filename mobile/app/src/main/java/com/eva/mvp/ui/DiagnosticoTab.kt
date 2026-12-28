package com.eva.mvp.ui
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.store.EvaRepository

@Composable
fun DiagnosticoTab(repo: EvaRepository, state: EvaState, host: com.eva.mvp.ui.PermissionHost) {
    val permissions = PermissionChecks.summary(LocalContext.current)

    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
        SectionTitle("Diagnóstico e privacidade")
        BodyText("Esta tela mostra o que a Eva precisa e o que já foi concedido. Ela não usa internet, não tem IA, não tem microfone, não tem câmera e não detecta quedas.")

        EvaCard {
            BodyText("Rede", size = 20.sp)
            MutedText("Permissão de INTERNET: negada. A Eva não abre conexão para nada, nem para enviar mensagens para servidores de IA.")
            MutedText("Histórico local: ${state.reminderLogs.size} aviso(s), ${state.adherence.size} registro(s) de adesão, ${state.helpIncidents.size} pedido(s) de ajuda, ${state.deviceAlertEvents.size} alerta(s), ${state.locations.size} localização(ões).")
        }

        SectionTitle("Permissões e ajustes de sistema")
        permissions.forEach { (label, ok) ->
            EvaCard {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
                        BodyText(if (ok) "✓ $label" else "! $label (falta)", size = 19.sp)
                    }
                }
            }
        }

        SectionTitle("Dados e privacidade")
        SecondaryButton("Copiar dados locais em JSON (apenas texto)", onClick = {
            val json = repo.exportJson()
            host.copyToClipboard(json)
        })
        SecondaryButton("Apagar todos os dados locais (permanente)", onClick = { repo.eraseAll() })

        SectionTitle("Não está no MVP")
        MutedText("Não há reconhecimento de voz, chamadas automáticas para o 192, detecção de queda, contagem de \"já tomei\" pela dona Zete, texto gerado por IA, armazenamento na nuvem nem internet.")
        SecondaryButton("Compartilhar resumo da tela", onClick = { host.shareText("Eva: dados locais exportados ao clipboard, sem internet e sem IA.") })
        SecondaryButton("Abrir informações do aplicativo", onClick = { host.openAppDetails() })
    }
}
