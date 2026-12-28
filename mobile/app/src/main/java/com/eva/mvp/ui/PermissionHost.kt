package com.eva.mvp.ui

/** Ações do sistema que a Activity hospedeira executa para o Compose. */
interface PermissionHost {
    fun requestRuntimePermissions(permissions: Array<String>, onResult: (Map<String, Boolean>) -> Unit)
    fun openExactAlarmSettings()
    fun openBatteryOptimizationSettings()
    fun openNotificationSettings()
    fun openAppDetails()
    fun shareText(text: String)
    fun copyToClipboard(text: String)
}
