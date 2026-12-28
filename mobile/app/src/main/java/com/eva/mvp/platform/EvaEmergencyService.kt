package com.eva.mvp.platform

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.ServiceCompat
import com.eva.mvp.EvaApplication
import com.eva.mvp.domain.model.HelpEvent
import com.eva.mvp.domain.model.HelpIncident
import com.eva.mvp.domain.model.HelpLevel
import com.eva.mvp.domain.rules.EmergencyRules
import com.eva.mvp.domain.rules.SpeechRules
import com.eva.mvp.domain.store.EvaRepository
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume
import java.util.UUID
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Socorro por botão grande: TTS calmo com SAMU 192 falado, SMS e mensagem de
 * localização, ligações em sequência Evandro → Ana Paula → Amanda e cooldown.
 *
 * Sem gatilho por voz, sem ASR, sem IA, sem chamada automática ao 192.
 */
class EvaEmergencyService : Service() {
    companion object {
        const val ACTION_START = "com.eva.mvp.HELP_START"
        const val ACTION_CANCEL = "com.eva.mvp.HELP_CANCEL"
        const val EXTRA_LEVEL = "extra_help_level"
        const val NOTIFICATION_ID = 4301

        private val active = AtomicBoolean(false)

        fun start(context: Context, level: HelpLevel) {
            if (active.get()) return
            val intent = Intent(context, EvaEmergencyService::class.java).apply {
                action = ACTION_START
                putExtra(EXTRA_LEVEL, level.name)
            }
            runCatching {
                if (Build.VERSION.SDK_INT >= 29) context.startForegroundService(intent)
                else context.startService(intent)
            }
        }

        fun cancel(context: Context) {
            runCatching { context.startService(Intent(context, EvaEmergencyService::class.java).apply { action = ACTION_CANCEL }) }
        }

        fun isActive(): Boolean = active.get()
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private val cancelled = AtomicBoolean(false)

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        AndroidSpeechEngine.init(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_CANCEL -> {
                cancelled.set(true)
                Notifications.cancel(this, NOTIFICATION_ID)
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_START -> {
                if (!active.compareAndSet(false, true)) {
                    stopSelf()
                    return START_NOT_STICKY
                }
                val level = runCatching { HelpLevel.valueOf(intent.getStringExtra(EXTRA_LEVEL) ?: "") }
                    .getOrDefault(HelpLevel.EMERGENCIA)
                try {
                    if (Build.VERSION.SDK_INT >= 34) {
                        ServiceCompat.startForeground(
                            this, NOTIFICATION_ID,
                            Notifications.helpNotification(this, "Avisando sua família", SpeechRules.calmReply(level), NOTIFICATION_ID),
                            ServiceInfo.FOREGROUND_SERVICE_TYPE_PHONE_CALL,
                        )
                    } else {
                        startForeground(NOTIFICATION_ID, Notifications.helpNotification(this, "Avisando sua família", SpeechRules.calmReply(level), NOTIFICATION_ID))
                    }
                } catch (_: Exception) {
                    Notifications.notify(this, NOTIFICATION_ID, Notifications.helpNotification(this, "Avisando sua família", SpeechRules.calmReply(level), NOTIFICATION_ID))
                }
                val app = application as EvaApplication
                scope.launch {
                    runCatching { runSequence(app.repository, level) }
                    active.set(false)
                    stopSelf(startId)
                }
                return START_NOT_STICKY
            }
            else -> {
                active.set(false)
                stopSelf()
                return START_NOT_STICKY
            }
        }
    }

    private suspend fun runSequence(repo: EvaRepository, level: HelpLevel) {
        val state = repo.current()
        val now = System.currentTimeMillis()
        val calm = SpeechRules.calmReply(level)
        if (EmergencyRules.shouldSuppress(
                now, state.lastHelpAt, state.lastHelpSignature, level,
                state.settings.helpCooldownSec, state.settings.helpDedupeSec,
            )
        ) {
            // Cooldown/deduplicação: mesma resposta calma, sem nova ligação ou SMS.
            AndroidSpeechEngine.speak(calm, state.settings.speechRate)
            AndroidSpeechEngine.chimeAndVibrate()
            return
        }

        val battery = AndroidBatteryProvider(this).read()
        val incident = HelpIncident(
            id = EmergencyRules.incidentId(now, state.helpIncidents.size),
            level = level,
            origin = "botao",
            startedAt = now,
            status = "iniciado",
            batteryPct = battery.pct.takeIf { battery.available },
            charging = battery.charging,
            deviceName = state.settings.deviceName,
            calmReply = calm,
            events = listOf(HelpEvent(now, "iniciado", detail = "acionado por botão grande")),
        )
        // Persiste ANTES de qualquer efeito externo (NFR-01).
        repo.startHelpIncident(incident)

        val spoken = state.settings.voiceEnabled && AndroidSpeechEngine.speak(calm, state.settings.speechRate)
        AndroidSpeechEngine.chimeAndVibrate()
        updateIncident(incident.id, HelpEvent(System.currentTimeMillis(), "resposta_calma", detail = if (spoken) "falada" else "sem voz pt-BR"))

        val sms = AndroidSmsGateway(this)
        val callGateway = AndroidCallGateway(this)
        val primary = EmergencyRules.callPlan(state.contacts).firstOrNull()

        // 1) SMS imediato (sem esperar o GPS), com texto determinístico.
        val initialText = EmergencyRules.smsText(level, now, battery.pct.takeIf { battery.available }, battery.charging, state.settings.deviceName, null)
        val smsOk = state.settings.smsEnabled && primary != null && sms.send(primary.phone, initialText)
        updateIncident(
            incident.id,
            HelpEvent(System.currentTimeMillis(), if (smsOk) "sms_enviado" else "sms_nao_enviado", primary?.name, primary?.phone?.let { EmergencyRules.maskPhone(it) }),
            smsSent = smsOk,
        )

        // 2) Localização em paralelo (GPS → rede → último local), sem bloquear o SMS/ligações.
        val locationGateway = AndroidLocationGateway(this)
        var pendingLocationSms = false
        locationGateway.requestFix { fix ->
            if (cancelled.get() || !active.get()) return@requestFix
            if (fix == null) {
                updateIncident(incident.id, HelpEvent(System.currentTimeMillis(), "localizacao_indisponivel"))
                return@requestFix
            }
            repo.recordLocation(fix)
            updateIncident(incident.id, HelpEvent(System.currentTimeMillis(), "localizacao_encontrada", detail = "${fix.source.name} ${fix.latitude},${fix.longitude}"))
            if (state.settings.smsEnabled && primary != null && EmergencyRules.isValidPhone(primary.phone)) {
                val withLoc = EmergencyRules.smsText(level, now, battery.pct.takeIf { battery.available }, battery.charging, state.settings.deviceName, fix)
                val sent = sms.send(primary.phone, withLoc)
                updateIncident(
                    incident.id,
                    HelpEvent(System.currentTimeMillis(), if (sent) "sms_localizacao_enviado" else "sms_localizacao_nao_enviado", primary.name, EmergencyRules.maskPhone(primary.phone)),
                )
                if (sent) pendingLocationSms = true
            }
        }

        // 3) Ligações em sequência (Evandro → Ana Paula → Amanda), uma por vez.
        val plan = EmergencyRules.callPlan(state.contacts)
        if (plan.isEmpty()) {
            updateIncident(incident.id, HelpEvent(System.currentTimeMillis(), "ligacoes_sem_contato", detail = "nenhum contato confirmado"))
            repo.updateHelpIncident(incident.id) { it.copy(status = "falhou", callSequenceStopped = true) }
            return
        }
        var answered = false
        for (contact in plan) {
            if (cancelled.get()) break
            val masked = EmergencyRules.maskPhone(contact.phone)
            val startedAt = System.currentTimeMillis()
            if (!callGateway.dial(contact.phone)) {
                updateIncident(incident.id, HelpEvent(startedAt, "ligacao_nao_saiu", contact.name, masked))
                continue
            }
            updateIncident(incident.id, HelpEvent(startedAt, "ligando", contact.name, masked))
            val outcome = awaitCallEnd(callGateway, contact.phone, startedAt, state.settings.callTimeoutSec * 1000L)
            when {
                outcome.answered -> {
                    updateIncident(incident.id, HelpEvent(System.currentTimeMillis(), "atendeu", contact.name, masked, outcome.detail))
                    answered = true
                    break
                }
                outcome.inProgress -> {
                    updateIncident(incident.id, HelpEvent(System.currentTimeMillis(), "em_curso", contact.name, masked, outcome.detail))
                    answered = true // ligação em curso: alguém atendeu, não disca o próximo
                    break
                }
                else -> updateIncident(incident.id, HelpEvent(System.currentTimeMillis(), "nao_atendeu", contact.name, masked, outcome.detail))
            }
        }

        val finalStatus = when {
            cancelled.get() -> "cancelado"
            answered -> "chamada_atendida"
            pendingLocationSms || smsOk -> "fallback_celular"
            else -> "falhou"
        }
        repo.updateHelpIncident(incident.id) {
            it.copy(status = finalStatus, callSequenceStopped = true, smsSent = smsOk || pendingLocationSms)
        }
        if (cancelled.get()) Notifications.cancel(this, NOTIFICATION_ID)
    }

    private fun updateIncident(id: String, event: HelpEvent, smsSent: Boolean? = null) {
        val repo = (application as EvaApplication).repository
        repo.updateHelpIncident(id) { inc ->
            inc.copy(
                events = (inc.events + event).takeLast(60),
                smsSent = smsSent ?: inc.smsSent,
            )
        }
        Notifications.notify(
            this, NOTIFICATION_ID,
            Notifications.helpNotification(
                this,
                if (incidentLevel(id) == HelpLevel.EMERGENCIA) "Socorro: avisando sua família" else "Ajuda: avisando sua família",
                event.detail ?: "Ligações e mensagens em andamento",
                NOTIFICATION_ID,
            ),
        )
    }

    private fun incidentLevel(id: String): HelpLevel =
        (application as EvaApplication).repository.current().helpIncidents.firstOrNull { it.id == id }?.level
            ?: HelpLevel.EMERGENCIA

    private suspend fun awaitCallEnd(
        gateway: CallGateway,
        phone: String,
        startedAt: Long,
        timeoutMs: Long,
    ): CallOutcome = suspendCancellableCoroutine { cont ->
        gateway.waitForCallEnd(phone, startedAt, timeoutMs) { answered, inProgress, detail ->
            if (cont.isActive) cont.resume(CallOutcome(answered, inProgress, detail))
        }
        cont.invokeOnCancellation { }
    }

    private data class CallOutcome(val answered: Boolean, val inProgress: Boolean, val detail: String)

    override fun onDestroy() {
        cancelled.set(true)
        active.set(false)
        scope.cancel()
        super.onDestroy()
    }
}
