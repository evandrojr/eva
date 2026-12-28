package com.eva.mvp.platform

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.ServiceCompat
import com.eva.mvp.EvaApplication
import com.eva.mvp.domain.model.DeviceAlertEvent
import com.eva.mvp.domain.model.ReminderLogEntry
import com.eva.mvp.domain.rules.DeviceAlertRules
import com.eva.mvp.domain.rules.EmergencyRules
import com.eva.mvp.domain.rules.ReminderRules
import com.eva.mvp.domain.rules.SpeechRules
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId
import java.util.UUID

/**
 * Serviço em primeiro plano (shortService em API 34+) para disparar lembretes
 * exatos, resumo 21h30 e alertas de bateria/celular parado, mesmo com a tela
 * apagada e o app em segundo plano.
 */
class EvaCareService : Service() {
    companion object {
        const val ACTION_DELIVER_REMINDER = "com.eva.mvp.CARE_REMINDER"
        const val ACTION_DELIVER_SUMMARY = "com.eva.mvp.CARE_SUMMARY"
        const val ACTION_CHECK_DEVICE = "com.eva.mvp.CARE_DEVICE_CHECK"
        const val ACTION_REPEAT_VOICE = "com.eva.mvp.CARE_REPEAT_VOICE"
        const val ACTION_STOP_VOICE = "com.eva.mvp.CARE_STOP_VOICE"
        const val EXTRA_REMINDER_ID = "extra_reminder_id"
        const val EXTRA_SCHEDULED_AT = "extra_scheduled_at"
        const val EXTRA_VOICE_TEXT = "extra_voice_text"
        const val NOTIFICATION_ID = 4101
        private const val REMINDER_NOTIFICATION_BASE = 4200

        /** Devolve false se o sistema bloquear o FGS a partir de segundo plano. */
        fun start(context: Context, intent: Intent): Boolean = runCatching {
            if (Build.VERSION.SDK_INT >= 29) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
            true
        }.getOrDefault(false)

        fun reminderIntent(context: Context, reminderId: String, scheduledAt: Long): Intent =
            Intent(context, EvaCareService::class.java).apply {
                action = ACTION_DELIVER_REMINDER
                putExtra(EXTRA_REMINDER_ID, reminderId)
                putExtra(EXTRA_SCHEDULED_AT, scheduledAt)
            }

        fun summaryIntent(context: Context): Intent =
            Intent(context, EvaCareService::class.java).apply { action = ACTION_DELIVER_SUMMARY }

        fun deviceCheckIntent(context: Context): Intent =
            Intent(context, EvaCareService::class.java).apply { action = ACTION_CHECK_DEVICE }

        /** Usado quando o sistema não permite iniciar FGS a partir de segundo plano. */
        fun runDeviceCheckDirect(context: Context) {
            val app = context.applicationContext as? EvaApplication ?: return
            DeviceCheckTask(app.repository, context, AndroidBatteryProvider(context), AndroidSmsGateway(context)).run()
        }
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        AndroidSpeechEngine.init(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent == null) {
            stopSelf()
            return START_NOT_STICKY
        }
        try {
            if (Build.VERSION.SDK_INT >= 34) {
                ServiceCompat.startForeground(
                    this,
                    NOTIFICATION_ID,
                    Notifications.serviceNotification(this),
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_SHORT_SERVICE,
                )
            } else {
                startForeground(NOTIFICATION_ID, Notifications.serviceNotification(this))
            }
        } catch (_: Exception) {
            // Sem FGS: ainda executa o trabalho determinístico e notifica.
        }

        val app = application as EvaApplication
        scope.launch {
            withContext(Dispatchers.IO) {
                when (intent.action) {
                    ACTION_DELIVER_REMINDER -> deliverReminder(
                        app.repository,
                        intent.getStringExtra(EXTRA_REMINDER_ID).orEmpty(),
                        intent.getLongExtra(EXTRA_SCHEDULED_AT, 0L),
                    )
                    ACTION_DELIVER_SUMMARY -> deliverSummary(app.repository)
                    ACTION_CHECK_DEVICE -> DeviceCheckTask(
                        app.repository, this@EvaCareService, AndroidBatteryProvider(this@EvaCareService),
                        AndroidSmsGateway(this@EvaCareService),
                    ).run()
                    ACTION_REPEAT_VOICE -> {
                        val text = intent.getStringExtra(EXTRA_VOICE_TEXT)
                        if (!text.isNullOrBlank()) AndroidSpeechEngine.speak(text, app.repository.current().settings.speechRate)
                    }
                    ACTION_STOP_VOICE -> AndroidSpeechEngine.stop()
                }
                AlarmScheduler.rescheduleAll(this@EvaCareService, app.repository.current())
            }
            stopSelf(startId)
        }
        return START_NOT_STICKY
    }

    private fun deliverReminder(repo: com.eva.mvp.domain.store.EvaRepository, reminderId: String, scheduledAt: Long) {
        val state = repo.current()
        val reminder = state.reminders.firstOrNull { it.id == reminderId } ?: return
        if (!state.settings.remindersMasterEnabled || !reminder.enabled) return
        val now = System.currentTimeMillis()
        val localNow = LocalDateTime.ofInstant(Instant.ofEpochMilli(now), ZoneId.systemDefault())
        // Corte das 21:00: nunca dispara nem mesmo atrasado depois das 21h.
        if (localNow.hour >= ReminderRules.CUTOFF_HOUR) return
        val target = if (scheduledAt > 0) LocalDateTime.ofInstant(Instant.ofEpochMilli(scheduledAt), ZoneId.systemDefault())
        else localNow
        val message = ReminderRules.resolveMessage(reminder, target) ?: return
        // Envio único: não repete se já houve log para este horário.
        if (state.reminderLogs.any { it.reminderId == reminder.id && it.sentAt == scheduledAt }) return

        val late = scheduledAt > 0 && now - scheduledAt > 60_000L
        val spoken = state.settings.voiceEnabled && AndroidSpeechEngine.speak(message, state.settings.speechRate)
        val entry = ReminderLogEntry(
            id = "remlog-${UUID.randomUUID()}",
            reminderId = reminder.id,
            name = reminder.name,
            message = message,
            sentAt = now,
            status = ReminderLogEntry.ReminderDeliveryStatus.ENVIADO,
            spoken = spoken,
            late = late,
        )
        repo.recordReminderSent(entry, late = late)
        val notificationId = REMINDER_NOTIFICATION_BASE + (reminderId.hashCode() and 0x7FFFFFFF) % 1000
        Notifications.reminderNotification(this, message, notificationId).let {
            Notifications.notify(this, notificationId, it)
        }
        AndroidSpeechEngine.chimeAndVibrate()
    }

    private fun deliverSummary(repo: com.eva.mvp.domain.store.EvaRepository) {
        val summary = repo.getOrBuildDailySummary()
        Notifications.notify(this, 4900, Notifications.summaryNotification(this, summary.text))
        val sms = AndroidSmsGateway(this)
        var anySent = false
        if (repo.current().settings.smsEnabled) {
            repo.current().contacts
                .filter { it.canReceiveSummary && !it.pending && EmergencyRules.isValidPhone(it.phone) }
                .forEach { contact ->
                    if (sms.send(contact.phone, summary.text)) anySent = true
                }
        }
        repo.markSummarySent(summary.dateKey, anySent)
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }
}

/** Lógica de alerta do aparelho reutilizável com ou sem serviço em primeiro plano. */
class DeviceCheckTask(
    private val repo: com.eva.mvp.domain.store.EvaRepository,
    private val context: Context,
    private val battery: BatteryProvider = AndroidBatteryProvider(context),
    private val sms: SmsGateway = AndroidSmsGateway(context),
) {
    fun run() {
        val state = repo.current()
        val cfg = state.deviceAlertConfig
        if (!cfg.enabled) return
        val result = DeviceAlertRules.evaluate(
            state = DeviceAlertRules.State(
                lowSent = state.deviceLowSent,
                criticalSent = state.deviceCriticalSent,
                lastLowAt = state.lastLowBatteryAlertAt,
                lastCriticalAt = state.lastCriticalBatteryAlertAt,
                lastIdleAt = state.lastIdleAlertAt,
                lastSpeakAt = state.lastBatterySpeakAt,
                idleSince = state.deviceIdleSince,
                idleDay = state.deviceIdleDay,
                idleSent = state.deviceIdleSent,
            ),
            cfg = cfg,
            battery = battery.read(),
            lastUserInteractionAt = state.lastUserInteractionAt,
            now = System.currentTimeMillis(),
        )
        if (result.events.isEmpty() && result.speakText == null) return

        val spoken = result.speakText != null && state.settings.voiceEnabled &&
            AndroidSpeechEngine.speak(result.speakText, state.settings.speechRate)
        val primary = state.contacts.filter { !it.pending && EmergencyRules.isValidPhone(it.phone) }
            .minByOrNull { it.priority }
        val events = result.events.map { event ->
            val sent = state.settings.smsEnabled && primary != null &&
                sms.send(primary.phone, EmergencyRules.deviceAlertSms(event.kind.name, event.detail, state.settings.deviceName))
            event.copy(smsSent = sent)
        }
        repo.recordDeviceAlertState(result.state, events, spoken = spoken)
        events.forEach { event ->
            Notifications.notify(
                context,
                4950 + event.kind.ordinal,
                Notifications.alertNotification(context, event.kind.name.replace('_', ' '), event.detail),
            )
        }
        if (spoken) AndroidSpeechEngine.chimeAndVibrate()
        // O texto de fala de bateria é determinístico (sem IA), em pt-BR e só na janela 7h–21h.
        if (result.speakText != null && !spoken) {
            Notifications.notify(
                context, 4990,
                Notifications.alertNotification(context, "Carregue o celular", SpeechRules.sanitize(result.speakText)),
            )
        }
    }
}
