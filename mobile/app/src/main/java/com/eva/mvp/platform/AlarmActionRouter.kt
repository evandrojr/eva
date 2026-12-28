package com.eva.mvp.platform

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import com.eva.mvp.EvaApplication

/** Roteador dos alarmes exatos: delega ao serviço em primeiro plano apropriado. */
class AlarmActionRouter : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            AlarmScheduler.ACTION_REMINDER -> {
                val serviceIntent = EvaCareService.reminderIntent(
                    context,
                    intent.getStringExtra(AlarmScheduler.EXTRA_REMINDER_ID).orEmpty(),
                    intent.getLongExtra(AlarmScheduler.EXTRA_SCHEDULED_AT, 0L),
                )
                EvaCareService.start(context, serviceIntent)
            }
            AlarmScheduler.ACTION_SUMMARY -> EvaCareService.start(context, EvaCareService.summaryIntent(context))
            AlarmScheduler.ACTION_DEVICE_CHECK -> {
                // Em segundo plano o Android pode impedir startForegroundService; nesse caso
                // a verificação determinística roda direto e still notifica se houver evento.
                val pending = goAsync()
                Thread {
                    try {
                        if (!EvaCareService.start(context, EvaCareService.deviceCheckIntent(context))) {
                            EvaCareService.runDeviceCheckDirect(context)
                        }
                    } finally {
                        pending.finish()
                    }
                }.start()
            }
        }
    }
}
