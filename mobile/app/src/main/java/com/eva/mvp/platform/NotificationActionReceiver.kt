package com.eva.mvp.platform

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Ações das notificações: ouvir de novo, parar voz e cancelar pedido de socorro. */
class NotificationActionReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            Notifications.ACTION_REPEAT_VOICE -> {
                val text = intent.getStringExtra(Notifications.EXTRA_VOICE_TEXT)
                val service = Intent(context, EvaCareService::class.java).apply {
                    action = EvaCareService.ACTION_REPEAT_VOICE
                    putExtra(EvaCareService.EXTRA_VOICE_TEXT, text)
                }
                EvaCareService.start(context, service)
            }
            Notifications.ACTION_STOP_VOICE -> AndroidSpeechEngine.stop()
            Notifications.ACTION_CANCEL_HELP -> {
                AndroidSpeechEngine.stop()
                EvaEmergencyService.cancel(context)
            }
        }
    }
}
