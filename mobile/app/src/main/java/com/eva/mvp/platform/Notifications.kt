package com.eva.mvp.platform

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.media.AudioAttributes
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.app.NotificationCompat
import com.eva.mvp.MainActivity
import com.eva.mvp.R

object Notifications {
    const val CH_REMINDERS = "eva_reminders"
    const val CH_HELP = "eva_help"
    const val CH_ALERTS = "eva_alerts"
    const val CH_SUMMARY = "eva_summary"
    const val CH_SERVICE = "eva_service"

    const val ACTION_REPEAT_VOICE = "com.eva.mvp.REPEAT_VOICE"
    const val ACTION_STOP_VOICE = "com.eva.mvp.STOP_VOICE"
    const val ACTION_CANCEL_HELP = "com.eva.mvp.CANCEL_HELP"
    const val EXTRA_VOICE_TEXT = "extra_voice_text"
    const val EXTRA_TAB = "extra_tab"

    fun createChannels(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java)
        val sound = Uri.parse("${Settings.System.DEFAULT_NOTIFICATION_URI}")
        val audioAttrs = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_NOTIFICATION)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()

        fun channel(id: String, name: String, desc: String, importance: Int, withSound: Boolean) =
            NotificationChannel(id, name, importance).apply {
                description = desc
                enableVibration(withSound)
                if (withSound) setSound(sound, audioAttrs)
                lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            }

        nm.createNotificationChannels(listOf(
            channel(CH_REMINDERS, context.getString(R.string.channel_reminders), context.getString(R.string.channel_reminders_desc), NotificationManager.IMPORTANCE_HIGH, true),
            channel(CH_HELP, context.getString(R.string.channel_help), context.getString(R.string.channel_help_desc), NotificationManager.IMPORTANCE_HIGH, true),
            channel(CH_ALERTS, context.getString(R.string.channel_alerts), context.getString(R.string.channel_alerts_desc), NotificationManager.IMPORTANCE_DEFAULT, true),
            channel(CH_SUMMARY, context.getString(R.string.channel_summary), context.getString(R.string.channel_summary_desc), NotificationManager.IMPORTANCE_DEFAULT, false),
            channel(CH_SERVICE, context.getString(R.string.channel_service), context.getString(R.string.channel_service_desc), NotificationManager.IMPORTANCE_LOW, false),
        ))
    }

    fun openAppPending(context: Context, tab: String = "home"): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            putExtra(EXTRA_TAB, tab)
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(context, tab.hashCode(), intent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
    }

    fun serviceNotification(context: Context): Notification {
        val batteryIntent = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        val batteryPending = runCatching {
            PendingIntent.getActivity(context, 22, batteryIntent, PendingIntent.FLAG_IMMUTABLE)
        }.getOrNull()
        val builder = NotificationCompat.Builder(context, CH_SERVICE)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(context.getString(R.string.notification_service_title))
            .setContentText(context.getString(R.string.notification_service_text))
            .setStyle(NotificationCompat.BigTextStyle().bigText(context.getString(R.string.notification_service_text)))
            .setOngoing(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setContentIntent(openAppPending(context))
        if (batteryPending != null) {
            builder.addAction(0, context.getString(R.string.action_battery_settings), batteryPending)
        }
        return builder.build()
    }

    /** Notificação de lembrete: sem ação "já tomei", sem confirmação, sem reenvio. */
    fun reminderNotification(context: Context, message: String, notificationId: Int): Notification {
        val repeat = actionPending(context, ACTION_REPEAT_VOICE, notificationId, message)
        val stop = actionPending(context, ACTION_STOP_VOICE, notificationId + 1000, null)
        return NotificationCompat.Builder(context, CH_REMINDERS)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(context.getString(R.string.notification_reminder_title))
            .setContentText(message)
            .setStyle(NotificationCompat.BigTextStyle().bigText(message))
            .setPriority(NotificationCompat.PRIORITY_MAX)
            .setCategory(NotificationCompat.CATEGORY_ALARM)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setAutoCancel(true)
            .setVibrate(longArrayOf(800, 400, 800, 400, 800))
            .setSound(Uri.parse("${Settings.System.DEFAULT_NOTIFICATION_URI}"))
            .setContentIntent(openAppPending(context, "lembretes"))
            .addAction(R.drawable.ic_launcher_foreground, context.getString(R.string.action_repeat_voice), repeat)
            .addAction(R.drawable.ic_launcher_foreground, context.getString(R.string.action_stop_voice), stop)
            .build()
    }

    fun helpNotification(context: Context, title: String, message: String, notificationId: Int): Notification {
        val stop = actionPending(context, ACTION_STOP_VOICE, notificationId + 1000, null)
        val cancel = actionPending(context, ACTION_CANCEL_HELP, notificationId + 2000, null)
        return NotificationCompat.Builder(context, CH_HELP)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(title)
            .setContentText(message)
            .setStyle(NotificationCompat.BigTextStyle().bigText(message))
            .setPriority(NotificationCompat.PRIORITY_MAX)
            .setCategory(NotificationCompat.CATEGORY_ALARM)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setOngoing(true)
            .setContentIntent(openAppPending(context, "socorro"))
            .addAction(R.drawable.ic_launcher_foreground, context.getString(R.string.action_cancel_help), cancel)
            .addAction(R.drawable.ic_launcher_foreground, context.getString(R.string.action_stop_voice), stop)
            .build()
    }

    fun alertNotification(context: Context, title: String, message: String): Notification =
        NotificationCompat.Builder(context, CH_ALERTS)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(title)
            .setContentText(message)
            .setStyle(NotificationCompat.BigTextStyle().bigText(message))
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setAutoCancel(true)
            .setContentIntent(openAppPending(context, "diagnostico"))
            .build()

    fun summaryNotification(context: Context, summary: String): Notification =
        NotificationCompat.Builder(context, CH_SUMMARY)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(context.getString(R.string.notification_summary_title))
            .setContentText(summary.lines().firstOrNull() ?: "Resumo do dia")
            .setStyle(NotificationCompat.BigTextStyle().bigText(summary))
            .setAutoCancel(true)
            .setContentIntent(openAppPending(context, "resumo"))
            .build()

    private fun actionPending(
        context: Context,
        action: String,
        requestCode: Int,
        voiceText: String?,
    ): PendingIntent {
        val intent = Intent(context, NotificationActionReceiver::class.java).apply {
            this.action = action
            putExtra(EXTRA_VOICE_TEXT, voiceText)
        }
        return PendingIntent.getBroadcast(
            context, requestCode, intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    fun notify(context: Context, id: Int, notification: Notification) {
        NotificationManagerCompatCompat.notify(context, id, notification)
    }

    fun cancel(context: Context, id: Int) {
        context.getSystemService(NotificationManager::class.java).cancel(id)
    }
}

private object NotificationManagerCompatCompat {
    fun notify(context: Context, id: Int, notification: Notification) {
        if (Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED
        ) return
        context.getSystemService(NotificationManager::class.java).notify(id, notification)
    }
}
