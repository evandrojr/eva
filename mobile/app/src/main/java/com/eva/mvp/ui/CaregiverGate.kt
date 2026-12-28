package com.eva.mvp.ui
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ButtonDefaults
import androidx.compose.ui.Alignment
import androidx.core.content.ContextCompat
import androidx.biometric.BiometricPrompt
import androidx.biometric.BiometricManager
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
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
import com.eva.mvp.domain.store.EvaRepository

/** Porta do Modo Cuidador: PIN de 4–6 dígitos, com biometria opcional como atalho. */
@Composable
fun CaregiverGate(repo: EvaRepository, onUnlocked: () -> Unit, onBack: () -> Unit) {
    val context = LocalContext.current
    var digits by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    val hasPin = repo.hasCaregiverPin()
    val biometricOk = remember {
        BiometricManager.from(context).canAuthenticate(BiometricManager.Authenticators.BIOMETRIC_WEAK) ==
            BiometricManager.BIOMETRIC_SUCCESS
    }

    fun submit(pin: String) {
        if (repo.verifyCaregiverPin(pin)) {
            repo.updateSettings { it.copy(lastCaregiverUnlockAt = System.currentTimeMillis()) }
            onUnlocked()
        } else {
            error = "PIN incorreto. Tente de novo."
            digits = ""
        }
    }

    Column(
        modifier = Modifier.fillMaxWidth().padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        SectionTitle("Área do cuidador")
        BodyText(if (hasPin) "Digite o PIN para cuidar dos remédios, contatos e limites." else "Crie um PIN de 4 a 6 dígitos para proteger esta área.")
        Text(
            text = if (hasPin) "•".repeat(digits.length).ifEmpty { "—" } else "—",
            fontSize = 40.sp,
            letterSpacing = 8.sp,
            color = EvaColors.Primary,
            modifier = Modifier.padding(vertical = 12.dp),
        )
        if (error != null) MutedText(error!!)
        if (hasPin) {
            for (row in listOf(listOf("1", "2", "3"), listOf("4", "5", "6"), listOf("7", "8", "9"), listOf("Apagar", "0", "OK"))) {
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    row.forEach { key ->
                        val label = when (key) {
                            "Apagar" -> "⌫"
                            "OK" -> "Confirmar"
                            else -> key
                        }
                        Button(
                            onClick = {
                                when (key) {
                                    "Apagar" -> digits = digits.dropLast(1)
                                    "OK" -> submit(digits)
                                    else -> if (digits.length < 6) {
                                        digits += key
                                        error = null
                                    }
                                }
                            },
                            modifier = Modifier.weight(1f).heightIn(min = 64.dp),
                            shape = RoundedCornerShape(14.dp),
                            colors = ButtonDefaults.buttonColors(
                                containerColor = if (key == "OK") EvaColors.Primary else EvaColors.Surface,
                                contentColor = if (key == "OK") EvaColors.OnPrimary else EvaColors.Primary,
                            ),
                        ) {
                            Text(label, fontSize = if (key == "OK") 18.sp else 26.sp)
                        }
                    }
                }
            }
            if (biometricOk) {
                SecondaryButton("Desbloquear com biometria", onClick = {
                    val activity = context as? androidx.fragment.app.FragmentActivity ?: return@SecondaryButton
                    val executor = ContextCompat.getMainExecutor(activity)
                    val prompt = BiometricPrompt(activity, executor, object : BiometricPrompt.AuthenticationCallback() {
                        override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) {
                            repo.updateSettings { it.copy(lastCaregiverUnlockAt = System.currentTimeMillis()) }
                            onUnlocked()
                        }
                        override fun onAuthenticationError(errorCode: Int, errString: CharSequence) {
                            error = "Biometria não concluída: $errString"
                        }
                    })
                    prompt.authenticate(
                        BiometricPrompt.PromptInfo.Builder()
                            .setTitle("Abrir área do cuidador")
                            .setSubtitle("Atalho biométrico; o PIN continua sendo a proteção principal")
                            .setNegativeButtonText("Usar PIN")
                            .build(),
                    )
                })
            }
        } else {
            var p1 by remember { mutableStateOf("") }
            var p2 by remember { mutableStateOf("") }
            LabeledField("Novo PIN (4 a 6 números)", p1, { p1 = it.filter { c -> c.isDigit() }.take(6) })
            LabeledField("Repita o novo PIN", p2, { p2 = it.filter { c -> c.isDigit() }.take(6) })
            BigButton("Criar PIN e entrar", onClick = {
                if (p1.length !in 4..6) error = "Use de 4 a 6 números."
                else if (p1 != p2) error = "Os PINs não são iguais."
                else {
                    repo.setCaregiverPin(p1)
                    repo.updateSettings { it.copy(lastCaregiverUnlockAt = System.currentTimeMillis()) }
                    onUnlocked()
                }
            })
        }
        SecondaryButton("Voltar para a dona Zete", onClick = onBack)
    }
}
