package com.eva.mvp.ui
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.model.EmergencyContact
import com.eva.mvp.domain.rules.EmergencyRules
import com.eva.mvp.domain.store.EvaRepository
import java.util.UUID

@Composable
fun ContatosTab(repo: EvaRepository, state: EvaState) {
    var editing by remember { mutableStateOf<EmergencyContact?>(null) }
    var showAdd by remember { mutableStateOf(false) }
    var feedback by remember { mutableStateOf<String?>(null) }

    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
        SectionTitle("Contatos de socorro")
        MutedText("Ordem das ligações: Evandro → Ana Paula → Amanda. Contatos pendentes ou sem telefone válido são pulados. Nenhum número real vem no app: cadastre aqui.")
        EvaCard {
            BodyText("Resumo das 21h30 por SMS: ${state.contacts.count { it.canReceiveSummary && !it.pending && EmergencyRules.isValidPhone(it.phone) }} contato(s) confirmado(s).")
            BodyText("Fala de ajuda: resposta calma e SAMU 192 falado \"um nove dois\".")
        }
        state.contacts.sortedBy { it.priority }.forEach { c ->
            EvaCard {
                BodyText("${c.priority}. ${c.name}", size = 22.sp)
                MutedText(if (c.pending) "Número ainda não confirmado — não liga nem envia SMS" else "Telefone: ${EmergencyRules.maskPhone(c.phone)}")
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
                        SecondaryButton("Editar número", onClick = { editing = c })
                    }
                    androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
                        SecondaryButton("Apagar", onClick = { repo.deleteContact(c.id); feedback = "Contato apagado." })
                    }
                }
            }
        }
        BigButton("+ Adicionar contato", onClick = { showAdd = true })
        if (feedback != null) MutedText(feedback!!)
    }

    if (showAdd) {
        ContactEditor(
            initial = EmergencyContact(
                id = "contato-${UUID.randomUUID()}",
                name = "",
                phone = "",
                priority = (state.contacts.maxOfOrNull { it.priority } ?: 0) + 1,
                pending = true,
            ),
            onDismiss = { showAdd = false },
            onSave = {
                repo.saveContact(it)
                showAdd = false
                feedback = "Contato salvo."
            },
        )
    }
    editing?.let { current ->
        ContactEditor(
            initial = current,
            onDismiss = { editing = null },
            onSave = {
                repo.saveContact(it)
                editing = null
                feedback = "Contato atualizado."
            },
        )
    }
}

@Composable
private fun ContactEditor(
    initial: EmergencyContact,
    onDismiss: () -> Unit,
    onSave: (EmergencyContact) -> Unit,
) {
    var name by remember { mutableStateOf(initial.name) }
    var phone by remember { mutableStateOf(initial.phone) }
    var priority by remember { mutableStateOf(initial.priority.toString()) }
    var pending by remember { mutableStateOf(initial.pending) }
    var canReceiveSummary by remember { mutableStateOf(initial.canReceiveSummary) }
    var error by remember { mutableStateOf<String?>(null) }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Contato de socorro", fontSize = 22.sp) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                LabeledField("Nome", name, { name = it })
                LabeledField("Telefone com DDD", phone, { phone = it.filter { c -> c.isDigit() || c in "()+ -" } })
                LabeledField("Ordem de ligação (1 = primeiro)", priority, { priority = it.filter { c -> c.isDigit() }.take(2) })
                SwitchRow("Número confirmado", !pending, onCheckedChange = { pending = !it },
                    description = "Só desmarque depois de conferir o telefone com a família.")
                SwitchRow("Receber resumo das 21h30", canReceiveSummary, { canReceiveSummary = it })
                if (error != null) MutedText(error!!)
            }
        },
        confirmButton = {
            TextButton(onClick = {
                val valid = EmergencyRules.isValidPhone(phone)
                val p = priority.toIntOrNull() ?: 99
                when {
                    name.isBlank() -> error = "Informe o nome."
                    !pending && !valid -> error = "Telefone inválido: use DDD + número (10 a 15 dígitos), ou mantenha como pendente."
                    else -> onSave(initial.copy(
                        name = name.trim(), phone = phone.trim(), priority = p,
                        pending = pending, canReceiveSummary = canReceiveSummary,
                    ))
                }
            }) { Text("Salvar", fontSize = 20.sp) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancelar", fontSize = 20.sp) } },
    )
}
