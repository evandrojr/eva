package com.eva.mvp.platform

import android.app.AlarmManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import com.eva.mvp.EvaApplication
import com.eva.mvp.domain.rules.ReminderRules
import java.time.LocalDateTime
import java.time.ZoneId

/**
 * Reagenda alarmes exatos após boot, troca de fuso/horário ou atualização do app.
 * Recupera no máximo UM lembrete perdido dentro da tolerância e antes das 21h
 * (nunca despeja vários lembretes antigos de uma vez).
 */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val app = context.applicationContext as? EvaApplication ?: return
        val pending = goAsync()
        Thread {
            try {
                val state = app.repository.current()
                app.repository.recordUserInteraction()
                AlarmScheduler.rescheduleAll(context, state)
                val now = LocalDateTime.now(ZoneId.systemDefault())
                val missed = ReminderRules.recoverOneMissed(
                    state.reminders, now,
                    enabledMaster = state.settings.remindersMasterEnabled,
                )
                if (missed != null) {
                    // Agenda para ~10 s à frente: o alarme exato tem permissão para
                    // iniciar o serviço em primeiro plano mesmo após o boot.
                    val am = context.getSystemService(AlarmManager::class.java)
                    val trigger = System.currentTimeMillis() + 10_000L
                    val alarmIntent = Intent(context, AlarmActionRouter::class.java).apply {
                        action = AlarmScheduler.ACTION_REMINDER
                        flags = Intent.FLAG_RECEIVER_FOREGROUND
                        putExtra(AlarmScheduler.EXTRA_REMINDER_ID, missed.first.id)
                        putExtra(AlarmScheduler.EXTRA_SCHEDULED_AT, ReminderRules.toEpochMillis(now.toLocalDate().atTime(missed.first.hour, missed.first.minute)))
                    }
                    val pi = android.app.PendingIntent.getBroadcast(
                        context, 777_001, alarmIntent,
                        android.app.PendingIntent.FLAG_UPDATE_CURRENT or android.app.PendingIntent.FLAG_IMMUTABLE,
                    )
                    if (AlarmScheduler.canScheduleExact(context)) {
                        am.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, trigger, pi)
                    } else {
                        am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, trigger, pi)
                    }
                }
            } finally {
                pending.finish()
            }
        }.start()
    }
}
