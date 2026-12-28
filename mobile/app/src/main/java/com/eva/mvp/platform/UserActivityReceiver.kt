package com.eva.mvp.platform

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import com.eva.mvp.EvaApplication

/**
 * Marca interação real da usuária com o aparelho (tela ligada / desbloqueio /
 * interação). Usado apenas para o alerta "celular parado" — nunca acelerômetro.
 */
class UserActivityReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val app = context.applicationContext as? EvaApplication ?: return
        val pending = goAsync()
        Thread {
            try {
                app.repository.recordUserInteraction()
            } finally {
                pending.finish()
            }
        }.start()
    }
}
