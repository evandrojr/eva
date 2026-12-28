package com.eva.mvp.platform

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import android.provider.Settings
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.rules.ReminderRules
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId

/**
 * Alarmes exatos para lembretes e resumo das 21h30, com reagendamento no boot,
 * troca de fuso e reinstalação. Semdependência de internet ou serviços de nuvem.
 */
object AlarmScheduler {
    const val ACTION_REMINDER = "com.eva.mvp.ALARM_REMINDER"
    const val ACTION_SUMMARY = "com.eva.mvp.ALARM_SUMMARY"
    const val ACTION_DEVICE_CHECK = "com.eva.mvp.ALARM_DEVICE_CHECK"
    const val EXTRA_REMINDER_ID = "extra_reminder_id"
    const val EXTRA_SCHEDULED_AT = "extra_scheduled_at"
    private const val PREFS = "eva_alarms"
    private const val KEY_CODES = "active_codes"
    private const val BASE_CODE = 10_000

    fun canScheduleExact(context: Context): Boolean {
        val am = context.getSystemService(AlarmManager::class.java)
        return Build.VERSION.SDK_INT < 31 || am.canScheduleExactAlarms()
    }

    fun exactAlarmSettingsIntent(): Intent =
        Intent(Settings.ACTION_REQUEST_SCHEDULE_EXACT_ALARM).apply { addFlags(Intent.FLAG_ACTIVITY_NEW_TASK) }

    /** Reagenda todos os alarmes a partir do estado local (seguro e idempotente). */
    fun rescheduleAll(context: Context, state: EvaState) {
        val am = context.getSystemService(AlarmManager::class.java)
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val previous = prefs.getStringSet(KEY_CODES, emptySet()).orEmpty().mapNotNull { it.toIntOrNull() }
        previous.forEach { code -> am.cancel(broadcast(context, ACTION_REMINDER, code)) }
        am.cancel(broadcast(context, ACTION_SUMMARY, BASE_CODE + 900_000))
        am.cancel(broadcast(context, ACTION_SUMMARY, BASE_CODE + 900_001))
        am.cancel(broadcast(context, ACTION_DEVICE_CHECK, BASE_CODE + 950_000))

        val now = LocalDateTime.now(ZoneId.systemDefault())
        val codes = mutableSetOf<String>()

        if (state.settings.remindersMasterEnabled) {
            state.reminders.filter { it.enabled && it.hour < ReminderRules.CUTOFF_HOUR }
                .forEachIndexed { index, reminder ->
                    // Agenda hoje e amanhã: rigor do horário + resiliência se o aparelho estiver em Doze.
                    listOf(0L, 1L).forEach { dayOffset ->
                        val date = now.toLocalDate().plusDays(dayOffset)
                        val at = date.atTime(reminder.hour, reminder.minute)
                        if (at.isBefore(now.minusMinutes(1))) return@forEach
                        if (ReminderRules.resolveMessage(reminder, at) == null) return@forEach
                        val code = BASE_CODE + index * 10 + dayOffset.toInt()
                        val intent = Intent(context, AlarmActionRouter::class.java).apply {
                            action = ACTION_REMINDER
                            putExtra(EXTRA_REMINDER_ID, reminder.id)
                            putExtra(EXTRA_SCHEDULED_AT, ReminderRules.toEpochMillis(at))
                        }
                        val pending = PendingIntent.getBroadcast(
                            context, code, intent,
                            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
                        )
                        setExact(context, am, ReminderRules.toEpochMillis(at), pending)
                        codes += code.toString()
                    }
                }
        }

        if (state.settings.summaryEnabled) {
            val hour = state.settings.summaryHour.coerceIn(0, 23)
            val minute = state.settings.summaryMinute.coerceIn(0, 59)
            listOf(0L, 1L).forEach { dayOffset ->
                val at = now.toLocalDate().plusDays(dayOffset).atTime(hour, minute)
                if (at.isBefore(now.minusMinutes(1))) return@forEach
                val code = BASE_CODE + 900_000 + dayOffset.toInt()
                setExact(context, am, ReminderRules.toEpochMillis(at), broadcast(context, ACTION_SUMMARY, code))
                codes += code.toString()
            }
        }

        // Verificação periódica de bateria e celular parado (sem acelerômetro).
        val interval = 15 * 60 * 1000L
        am.setInexactRepeating(
            AlarmManager.ELAPSED_REALTIME_WAKEUP,
            android.os.SystemClock.elapsedRealtime() + interval,
            interval,
            broadcast(context, ACTION_DEVICE_CHECK, BASE_CODE + 950_000),
        )

        prefs.edit().putStringSet(KEY_CODES, codes.toSet()).apply()
    }

    private fun setExact(context: Context, am: AlarmManager, triggerAtMillis: Long, intent: PendingIntent) {
        if (canScheduleExact(context)) {
            am.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, triggerAtMillis, intent)
        } else {
            // Sem permissão de alarme exato: melhor esforço + aviso no diagnóstico.
            am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, triggerAtMillis, intent)
        }
    }

    private fun broadcast(context: Context, action: String, requestCode: Int): PendingIntent {
        val intent = Intent(context, AlarmActionRouter::class.java).apply {
            this.action = action
            flags = Intent.FLAG_RECEIVER_FOREGROUND
        }
        return PendingIntent.getBroadcast(
            context, requestCode, intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }
}
