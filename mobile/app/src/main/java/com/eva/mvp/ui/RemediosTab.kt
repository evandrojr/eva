package com.eva.mvp.ui
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import com.eva.mvp.domain.model.Reminder
import com.eva.mvp.domain.rules.ReminderRules
import com.eva.mvp.domain.store.EvaRepository
import com.eva.mvp.platform.AndroidSpeechEngine
import java.util.UUID

@Composable
fun RemediosTab(repo: EvaRepository, state: EvaState) {
    val context = LocalContext.current
    var editing by remember { mutableStateOf<Reminder?>(null) }
    var showCreate by remember { mutableStateOf(false) }
    var feedback by remember { mutableStateOf<String?>(null) }

    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
        SectionTitle("Remédios e horários")
        MutedText("A Eva fala o texto completo de cada horário, antes das 21h00. Nunca pergunta \"já tomei\".")
        EvaCard {
            SwitchRow(
                "Lembretes ligados",
                state.settings.remindersMasterEnabled,
                onCheckedChange = {
                    repo.setAllRemindersEnabled(it)
                    reschedule(repo, context)
                },
                description = "Desliga todos os avisos de remédio de uma vez.",
            )
        }

        state.reminders.sortedBy { it.hour * 60 + it.minute }.forEach { reminder ->
            EvaCard {
                Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                    Column(modifier = Modifier.weight(1f)) {
                        BodyText("%02d:%02d — %s".format(reminder.hour, reminder.minute, reminder.name), size = 21.sp)
                        MutedText(if (reminder.enabled) "Ativo" else "Desligado")
                    }
                    androidx.compose.material3.Switch(
                        checked = reminder.enabled,
                        onCheckedChange = {
                            repo.saveReminder(reminder.copy(enabled = it))
                            reschedule(repo, context)
                        },
                    )
                }
                MutedText(reminder.message)
                if (reminder.startDate != null) {
                    MutedText("Janela: a partir de ${reminder.startDate}${if (reminder.days > 0) " por ${reminder.days} dias" else ""}")
                }
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    BoxWeighted {
                        SecondaryButton("Editar", onClick = { editing = reminder })
                    }
                    BoxWeighted {
                        SecondaryButton("Ouvir texto", onClick = {
                            val at = java.time.LocalDate.now().atTime(reminder.hour, reminder.minute)
                            val text = ReminderRules.resolveMessage(reminder, at) ?: reminder.message
                            AndroidSpeechEngine.speak(text, state.settings.speechRate)
                        })
                    }
                }
                SecondaryButton("Apagar este lembrete", onClick = {
                    repo.deleteReminder(reminder.id)
                    reschedule(repo, context)
                    feedback = "Lembrete apagado."
                })
            }
        }

        SectionTitle("Rotinas prontas")
        EvaCard {
            BodyText("Rotina padrão da mãe: 6h, 8h, 12h, 14h e 20h (sem 21h nem 22h).")
            BigButton("Aplicar rotina padrão", onClick = {
                repo.applyRoutine(ReminderRules.defaultRoutine())
                reschedule(repo, context)
                feedback = "Rotina padrão aplicada sem duplicar horários."
            })
            BodyText("Regime da alta 23/12: Meclin às 8h e às 20h.")
            BigButton("Aplicar regime da alta (Meclin 8h e 20h)", onClick = {
                repo.applyRoutine(ReminderRules.dischargeRoutine())
                reschedule(repo, context)
                feedback = "Regime da alta aplicado."
            })
            SecondaryButton("Substituir toda a rotina pelo regime da alta", onClick = {
                repo.applyRoutine(ReminderRules.dischargeRoutine(), replaceAll = true)
                reschedule(repo, context)
                feedback = "Rotina substituída pelo regime da alta."
            })
        }

        BigButton("+ Novo lembrete", onClick = { showCreate = true })
        if (feedback != null) MutedText(feedback!!)
    }

    if (showCreate) {
        ReminderEditor(
            initial = Reminder(
                id = "custom-${UUID.randomUUID()}",
                name = "Remédio",
                hour = 8, minute = 0,
                message = "Zete, é hora do remédio.",
                enabled = true,
                createdBy = "cuidador",
                updatedAt = System.currentTimeMillis(),
            ),
            onDismiss = { showCreate = false },
            onSave = { r ->
                repo.saveReminder(r)
                reschedule(repo, context)
                showCreate = false
                feedback = "Lembrete salvo e agendado."
            },
        )
    }
    editing?.let { current ->
        ReminderEditor(
            initial = current,
            onDismiss = { editing = null },
            onSave = { r ->
                repo.saveReminder(r)
                reschedule(repo, context)
                editing = null
                feedback = "Lembrete atualizado e reagendado."
            },
        )
    }
}

@Composable
private fun BoxWeighted(content: @Composable () -> Unit) {
    androidx.compose.foundation.layout.Box(modifier = Modifier.fillMaxWidth()) { content() }
}

@Composable
private fun ReminderEditor(
    initial: Reminder,
    onDismiss: () -> Unit,
    onSave: (Reminder) -> Unit,
) {
    var name by remember { mutableStateOf(initial.name) }
    var hour by remember { mutableStateOf(initial.hour.toString()) }
    var minute by remember { mutableStateOf(initial.minute.toString()) }
    var message by remember { mutableStateOf(initial.message) }
    var messageBefore by remember { mutableStateOf(initial.messageBefore.orEmpty()) }
    var messageAfter by remember { mutableStateOf(initial.messageAfter.orEmpty()) }
    var startDate by remember { mutableStateOf(initial.startDate.orEmpty()) }
    var days by remember { mutableStateOf(initial.days.toString()) }
    var enabled by remember { mutableStateOf(initial.enabled) }
    var error by remember { mutableStateOf<String?>(null) }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Editar lembrete", fontSize = 22.sp) },
        text = {
            Column(
                modifier = Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
                        LabeledField("Nome do horário", name, { name = it })
                    }
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
                        LabeledField("Hora (0 a 20)", hour, { hour = it.filter { c -> c.isDigit() }.take(2) })
                    }
                    androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
                        LabeledField("Minuto (0 a 59)", minute, { minute = it.filter { c -> c.isDigit() }.take(2) })
                    }
                }
                MutedText("Texto falado e mostrado na notificação:")
                LabeledField("Mensagem principal", message, { message = it }, singleLine = false)
                LabeledField("Antes da janela (opcional)", messageBefore, { messageBefore = it }, singleLine = false)
                LabeledField("Depois da janela (opcional)", messageAfter, { messageAfter = it }, singleLine = false)
                LabeledField("Data inicial AAAA-MM-DD (opcional)", startDate, { startDate = it.filter { c -> c.isDigit() || c == '-' }.take(10) })
                LabeledField("Duração da janela em dias (0 = sem fim)", days, { days = it.filter { c -> c.isDigit() }.take(3) })
                SwitchRow("Lembrete ativo", enabled, { enabled = it })
                if (error != null) MutedText(error!!)
            }
        },
        confirmButton = {
            TextButton(onClick = {
                val h = hour.toIntOrNull() ?: -1
                val m = minute.toIntOrNull() ?: -1
                val d = days.toIntOrNull() ?: -1
                val candidate = initial.copy(
                    name = name.trim(),
                    hour = h, minute = m,
                    message = message.trim(),
                    messageBefore = messageBefore.trim().ifBlank { null },
                    messageAfter = messageAfter.trim().ifBlank { null },
                    startDate = startDate.trim().ifBlank { null },
                    days = if (d < 0) 0 else d,
                    enabled = enabled,
                    updatedAt = System.currentTimeMillis(),
                )
                val validation = ReminderRules.validate(candidate)
                if (validation != null) error = validation
                else onSave(candidate)
            }) { Text("Salvar", fontSize = 20.sp) }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Cancelar", fontSize = 20.sp) }
        },
    )
}
