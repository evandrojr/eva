package com.eva.mvp.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.model.HelpLevel
import com.eva.mvp.domain.model.LocationFix
import com.eva.mvp.domain.model.Reminder
import com.eva.mvp.domain.rules.DeviceAlertRules
import com.eva.mvp.domain.rules.EmergencyRules
import com.eva.mvp.domain.rules.ReminderRules
import com.eva.mvp.domain.store.EvaRepository
import com.eva.mvp.platform.AlarmScheduler
import com.eva.mvp.platform.AndroidCallGateway
import com.eva.mvp.platform.AndroidLocationGateway
import com.eva.mvp.platform.AndroidSpeechEngine
import com.eva.mvp.platform.EvaEmergencyService
import java.time.LocalDateTime
import java.time.ZoneId

/** Tela principal da Dona Zete: botões enormes, pt-BR, sem confirmação de "já tomei". */
@Composable
fun HomeScreen(
    repo: EvaRepository,
    state: EvaState,
    lastMessage: String?,
    onRepeat: (String?) -> Unit,
    onCaregiverClick: () -> Unit,
) {
    val context = LocalContext.current
    val scroll = rememberScrollState()
    var locating by remember { mutableStateOf(false) }
    var locateResult by remember { mutableStateOf<String?>(null) }
    var showCancel by remember { mutableStateOf(false) }
    val now = LocalDateTime.now(ZoneId.systemDefault())
    val todaysMessages = ReminderRules.messagesForHour(
        state.reminders, now.hour, now.toLocalDate(), state.settings.remindersMasterEnabled,
    )
    val nextReminder = state.reminders
        .filter { it.enabled && it.hour < ReminderRules.CUTOFF_HOUR }
        .mapNotNull { r -> ReminderRules.nextOccurrence(r, now)?.let { r to it } }
        .minByOrNull { pair: Pair<Reminder, java.time.LocalDateTime> -> pair.second }
    val lastLocation = state.locations.maxByOrNull { it.capturedAt }
    val speaking by AndroidSpeechEngine.speaking.collectAsState()

    Column(
        modifier = Modifier.fillMaxWidth().verticalScroll(scroll).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        SectionTitle("Oi, dona Zete")
        EvaCard {
            StatusChip(
                if (AlarmScheduler.canScheduleExact(context)) "✓ Alarmes no horário exato" else "! Libere alarmes exatos no celular",
                AlarmScheduler.canScheduleExact(context),
            )
            StatusChip(
                if (AndroidSpeechEngine.isPtBrAvailable()) "✓ Voz em português pronta" else "! Voz pt-BR não instalada: aviso por som e notificação",
                AndroidSpeechEngine.isPtBrAvailable(),
            )
            if (speaking) MutedText("A Eva está falando agora.")
            if (nextReminder != null) {
                val pair = nextReminder
                MutedText("Próximo lembrete: %02d:%02d — %s".format(pair.second.hour, pair.second.minute, pair.first.name))
            }
        }

        SectionTitle("Se precisar de ajuda")
        BigButton(
            text = "ME AJUDA",
            onClick = { EvaEmergencyService.start(context, HelpLevel.AJUDA) },
            containerColor = EvaColors.Warning,
            contentColor = EvaColors.OnWarning,
            fontSize = 30.sp,
            minHeight = 96.dp,
            description = "Avisar a família com calma: me ajuda",
        )
        BigButton(
            text = "SOCORRO",
            onClick = { EvaEmergencyService.start(context, HelpLevel.EMERGENCIA) },
            containerColor = EvaColors.Danger,
            contentColor = EvaColors.OnDanger,
            fontSize = 32.sp,
            minHeight = 112.dp,
            description = "Pedido de socorro: avisar a família e mandar localização",
        )
        if (EvaEmergencyService.isActive()) {
            SecondaryButton("Cancelar pedido de ajuda", onClick = { EvaEmergencyService.cancel(context) })
        }
        SecondaryButton("Ligar 192 (SAMU)", onClick = {
            AndroidCallGateway(context).openDialer(EmergencyRules.SAMU_NUMBER)
        })
        MutedText("O 192 não é ligado automaticamente. A dona Zete decide e confirma no discador.")

        SectionTitle("Onde estou")
        BigButton(
            text = "Mandar minha localização",
            onClick = {
                locating = true
                AndroidLocationGateway(context).requestFix { fix ->
                    locating = false
                    if (fix == null) {
                        locateResult = "Não consegui ver a localização agora. Verifique se o GPS está ligado e se a permissão foi dada."
                    } else {
                        repo.recordLocation(fix)
                        val fonte = when (fix.source) {
                            LocationFix.LocationSource.GPS -> "GPS"
                            LocationFix.LocationSource.REDE -> "rede"
                            LocationFix.LocationSource.ULTIMO -> "último local conhecido"
                        }
                        locateResult = "Localização salva ($fonte): ${"%.5f".format(fix.latitude)}, ${"%.5f".format(fix.longitude)} às ${DeviceAlertRules.localTime(fix.capturedAt)}."
                        AndroidSpeechEngine.speak("Localização encontrada e salva. $locateResult", state.settings.speechRate)
                    }
                }
            },
        )
        if (locating) MutedText("Procurando o sinal do GPS... pode levar até 30 segundos.")
        if (locateResult != null) BodyText(locateResult!!)
        if (lastLocation != null) {
            MutedText("Última posição guardada: ${"%.5f".format(lastLocation.latitude)}, ${"%.5f".format(lastLocation.longitude)} (${lastLocation.source.name}, ${DeviceAlertRules.localTime(lastLocation.capturedAt)})")
        }

        SectionTitle("Lembretes de hoje")
        if (todaysMessages.isEmpty()) {
            EvaCard {
                BodyText("Agora não há remédio deste horário.")
                MutedText("A Eva fala cada remédio na hora exata, antes das 21h00. Nunca pergunta \"já tomei\".")
            }
        } else {
            todaysMessages.forEach { (reminder, message) ->
                EvaCard {
                    BodyText("%02d:%02d — %s".format(reminder.hour, reminder.minute, reminder.name))
                    BodyText(message)
                }
            }
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Box(modifier = Modifier.weight(1f)) {
                SecondaryButton("Ouvir de novo", onClick = { onRepeat(lastMessage ?: todaysMessages.firstOrNull()?.second) })
            }
            Box(modifier = Modifier.weight(1f)) {
                SecondaryButton("Parar voz", onClick = {
                    AndroidSpeechEngine.stop()
                    if (EvaEmergencyService.isActive()) showCancel = true
                })
            }
        }
        MutedText("A voz fala o remédio do horário inteiro, devagar. Não é preciso responder nem confirmar nada.")

        SectionTitle("Todos os horários da rotina")
        EvaCard {
            state.reminders.sortedBy { it.hour * 60 + it.minute }.forEach { r ->
                if (r.enabled) {
                    BodyText("%02d:%02d — %s".format(r.hour, r.minute, r.name), size = 19.sp)
                }
            }
            if (state.reminders.none { it.enabled }) MutedText("Nenhum lembrete ativo. Peça ao cuidador para configurar.")
        }

        SecondaryButton("Área do cuidador (PIN)", onClick = onCaregiverClick)
    }

    if (showCancel) {
        AlertDialog(
            onDismissRequest = { showCancel = false },
            title = { Text("Parar o pedido de ajuda?", fontSize = 22.sp) },
            text = { BodyText("Isso cancela as ligações em andamento para a família.") },
            confirmButton = {
                TextButton(onClick = {
                    EvaEmergencyService.cancel(context)
                    showCancel = false
                }) { Text("Cancelar pedido", fontSize = 20.sp) }
            },
            dismissButton = {
                TextButton(onClick = { showCancel = false }) { Text("Voltar", fontSize = 20.sp) }
            },
        )
    }
}