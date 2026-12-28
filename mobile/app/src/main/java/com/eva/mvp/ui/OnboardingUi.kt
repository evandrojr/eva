package com.eva.mvp.ui

import android.content.Context
import android.content.pm.PackageManager
import android.os.PowerManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Checkbox
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.eva.mvp.domain.store.EvaRepository
import com.eva.mvp.platform.AlarmScheduler

private val RUNTIME_PERMISSIONS = PermissionChecks.RUNTIME_PERMISSIONS

/** Configuração guiada para a cuidadora: sem termos obscuros, sem internet. */
@Composable
fun OnboardingScreen(repo: EvaRepository, host: PermissionHost, onFinished: () -> Unit) {
    val context = LocalContext.current
    var step by remember { mutableIntStateOf(0) }
    var pin1 by remember { mutableStateOf("") }
    var pin2 by remember { mutableStateOf("") }
    var pinError by remember { mutableStateOf<String?>(null) }
    var consent by remember { mutableStateOf(false) }
    var permVersion by remember { mutableIntStateOf(0) }

    Column(
        modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        LinearProgressIndicator(progress = { (step + 1) / 4f }, modifier = Modifier.fillMaxWidth())
        when (step) {
            0 -> {
                SectionTitle("Bem-vinda à Eva")
                EvaCard {
                    BodyText("A Eva avisa os horários dos remédios da dona Zete, em voz alta e bem devagar, e permite pedir ajuda com um botão grande.")
                    BodyText("Tudo funciona somente neste celular: sem internet, sem inteligência artificial, sem reconhecimento de voz e sem câmera.")
                    BodyText("A Eva nunca pergunta \"já tomei?\". Quem registra se tomou é o cuidador, na área protegida por PIN.")
                    MutedText("Nenhum lembrete é enviado a partir das 21h00. O resumo do dia sai às 21h30.")
                }
                BigButton("Continuar", onClick = { step = 1 })
            }
            1 -> {
                SectionTitle("Permissões explicadas")
                MutedText("Sem elas, os lembretes exatos e o socorro podem falhar. Você pode conceder aos poucos; a Eva mostra o que falta no Diagnóstico.")
                EvaCard {
                    BodyText("1. Notificações e som — para avisar os remédios com alarme, voz e vibração.")
                    BodyText("2. Alarmes exatos — para falar no horário certo, sem atraso.")
                    BodyText("3. Não economizar bateria — para o Android não parar os avisos.")
                    BodyText("4. Localização — para mandar onde a dona Zete está quando pedir ajuda.")
                    BodyText("5. Ligações e SMS — para avisar a família por ligação e mensagem. A Eva nunca liga para o 192 sozinha; o SAMU é discado pela própria dona Zete no botão \"Ligar 192\".")
                    MutedText("A Eva não pede acesso à internet, nem a arquivos, nem ao acelerômetro.")
                }
                val grantedCount = PermissionChecks.summary(context).count { it.second }
                androidx.compose.runtime.key(permVersion) {
                    MutedText("Permissões já ativas: $grantedCount de ${RUNTIME_PERMISSIONS.size + 3} (atualizado ao voltar)")
                }
                BigButton("Conceder permissões do aparelho", onClick = {
                    host.requestRuntimePermissions(RUNTIME_PERMISSIONS) { permVersion++ }
                }, enabled = true)
                SecondaryButton("Abrir configuração de alarmes exatos", onClick = { host.openExactAlarmSettings(); permVersion++ })
                SecondaryButton("Abrir configuração de bateria", onClick = { host.openBatteryOptimizationSettings(); permVersion++ })
                SecondaryButton("Abrir configuração de notificações", onClick = { host.openNotificationSettings(); permVersion++ })
                BigButton("Continuar", onClick = { step = 2 })
            }
            2 -> {
                SectionTitle("PIN do Modo Cuidador")
                EvaCard {
                    BodyText("Crie um PIN de 4 a 6 dígitos para editar remédios, horários, contatos e limites.")
                    BodyText("A dona Zete não precisa de PIN: os botões de ajuda, voz e lembretes ficam sempre livres.")
                    LabeledField("PIN (4 a 6 números)", pin1, { pin1 = it.filter { c -> c.isDigit() }.take(6) })
                    LabeledField("Repita o PIN", pin2, { pin2 = it.filter { c -> c.isDigit() }.take(6) })
                    if (pinError != null) MutedText(pinError!!)
                if (pin1.length !in 4..6) MutedText("O PIN precisa ter de 4 a 6 números.")
                else if (pin1 != pin2) MutedText("Os dois PINs precisam ser iguais.")
                }
                BigButton("Salvar PIN e continuar", onClick = {
                    if (pin1.length !in 4..6) {
                        pinError = "Use de 4 a 6 números."
                    } else if (pin1 != pin2) {
                        pinError = "Os PINs não são iguais."
                    } else {
                        repo.setCaregiverPin(pin1)
                        pinError = null
                        step = 3
                    }
                })
                SecondaryButton("Definir PIN depois, na área do cuidador", onClick = { step = 3 })
            }
            3 -> {
                SectionTitle("Tudo pronto para começar")
                EvaCard {
                    BodyText("A Eva vai falar os remédios no horário exato e avisar a família se a dona Zete precisar de ajuda.")
                    BodyText("Para não parar: mantenha a otimização de bateria desligada para a Eva e não force o encerramento do app.")
                    Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                        Checkbox(checked = consent, onCheckedChange = { consent = it })
                        BodyText("Entendi que a Eva é 100% local, sem internet e sem IA.")
                    }
                }
                BigButton("Começar", enabled = consent, onClick = {
                    repo.updateSettings { it.copy(onboardingDone = true, consentAccepted = true) }
                    AlarmScheduler.rescheduleAll(context, repo.current())
                    onFinished()
                })
            }
        }
    }
}
