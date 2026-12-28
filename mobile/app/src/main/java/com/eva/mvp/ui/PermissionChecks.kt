package com.eva.mvp.ui

import android.content.Context
import android.content.pm.PackageManager
import android.os.PowerManager
import com.eva.mvp.platform.AlarmScheduler

object PermissionChecks {
    val RUNTIME_PERMISSIONS = arrayOf(
        android.Manifest.permission.POST_NOTIFICATIONS,
        android.Manifest.permission.ACCESS_FINE_LOCATION,
        android.Manifest.permission.ACCESS_COARSE_LOCATION,
        android.Manifest.permission.CALL_PHONE,
        android.Manifest.permission.SEND_SMS,
        android.Manifest.permission.READ_CALL_LOG,
        android.Manifest.permission.READ_PHONE_STATE,
        android.Manifest.permission.MODIFY_AUDIO_SETTINGS,
    )

    fun Context.has(permission: String): Boolean =
        checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    fun notificationsEnabled(context: Context): Boolean =
        context.getSystemService(android.app.NotificationManager::class.java).areNotificationsEnabled()

    fun batteryExempt(context: Context): Boolean =
        context.getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(context.packageName)

    fun exactAlarms(context: Context): Boolean = AlarmScheduler.canScheduleExact(context)

    fun summary(context: Context): List<Pair<String, Boolean>> =
        RUNTIME_PERMISSIONS.map { it.replace("android.permission.", "") to context.has(it) } +
            listOf(
                "Notificações ligadas" to notificationsEnabled(context),
                "Alarmes exatos" to exactAlarms(context),
                "Sem otimização de bateria" to batteryExempt(context),
            )
}
