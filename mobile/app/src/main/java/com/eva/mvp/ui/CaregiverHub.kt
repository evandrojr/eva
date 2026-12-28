package com.eva.mvp.ui
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.runtime.mutableIntStateOf
import com.eva.mvp.platform.AlarmScheduler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.store.EvaRepository

private val TABS = listOf("Remédios", "Contatos", "Alertas", "Resumo", "Histórico", "Diagnóstico")

@Composable
fun CaregiverHub(
    repo: EvaRepository,
    state: EvaState,
    host: PermissionHost,
    onLock: () -> Unit,
    onBack: () -> Unit,
) {
    var tab by remember { mutableIntStateOf(0) }
    Column(modifier = Modifier.fillMaxWidth()) {
        RowBackLock(onBack = onBack, onLock = onLock)
        TabRow(selectedTabIndex = tab) {
            TABS.forEachIndexed { index, title ->
                Tab(
                    selected = tab == index,
                    onClick = { tab = index },
                    text = { Text(title, fontSize = 16.sp) },
                )
            }
        }
        HorizontalDivider()
        val scroll = rememberScrollState()
        Column(modifier = Modifier.fillMaxWidth().verticalScroll(scroll).padding(20.dp)) {
            when (tab) {
                0 -> RemediosTab(repo, state)
                1 -> ContatosTab(repo, state)
                2 -> AlertasTab(repo, state)
                3 -> ResumoTab(repo, state)
                4 -> HistoricoTab(state)
                5 -> DiagnosticoTab(repo, state, host)
            }
        }
        Box(modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp)) {
            SecondaryButton("Avisar sobre alarmes exatos e bateria", onClick = { host.openExactAlarmSettings() })
        }
    }
}

@Composable
private fun RowBackLock(onBack: () -> Unit, onLock: () -> Unit) {
    androidx.compose.foundation.layout.Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
        horizontalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(10.dp),
    ) {
        androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
            SecondaryButton("Voltar", onClick = onBack)
        }
        androidx.compose.foundation.layout.Box(modifier = Modifier.weight(1f)) {
            SecondaryButton("Travar PIN", onClick = onLock)
        }
    }
}

/** Reagenda os alarmes sempre que o cuidador altera rotina ou limites. */
fun reschedule(repo: EvaRepository, context: android.content.Context) {
    AlarmScheduler.rescheduleAll(context, repo.current())
}
