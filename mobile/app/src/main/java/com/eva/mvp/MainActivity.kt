package com.eva.mvp
import android.Manifest
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.core.content.ContextCompat
import com.eva.mvp.domain.model.HelpLevel
import com.eva.mvp.domain.store.EvaRepository
import com.eva.mvp.platform.AlarmScheduler
import com.eva.mvp.platform.AndroidSpeechEngine
import com.eva.mvp.platform.EvaEmergencyService
import com.eva.mvp.ui.CaregiverGate
import com.eva.mvp.ui.CaregiverHub
import com.eva.mvp.ui.HomeScreen
import com.eva.mvp.ui.OnboardingScreen
import com.eva.mvp.ui.PermissionHost

class MainActivity : ComponentActivity() {
    private lateinit var repo: EvaRepository
    private var screen by mutableStateOf<Screen>(Screen.Home)
    private var lastMessage by mutableStateOf<String?>(null)

    enum class Screen { Home, Onboarding, CaregiverGate, CaregiverHub }

    private val permissionHost = object : PermissionHost {
        private fun hasPermission(permission: String): Boolean =
            ContextCompat.checkSelfPermission(this@MainActivity, permission) == PackageManager.PERMISSION_GRANTED

        private fun report(permissions: Array<String>, onResult: (Map<String, Boolean>) -> Unit) {
            onResult(permissions.associate { permission -> permission to hasPermission(permission) })
        }

        override fun requestRuntimePermissions(permissions: Array<String>, onResult: (Map<String, Boolean>) -> Unit) {
            val needActivityPermission =
                Build.VERSION.SDK_INT >= 33 &&
                    ContextCompat.checkSelfPermission(this@MainActivity, Manifest.permission.POST_NOTIFICATIONS) !=
                    PackageManager.PERMISSION_GRANTED
            if (needActivityPermission) requestPermissions(permissions, 1001) else report(permissions, onResult)
            Handler(Looper.getMainLooper()).postDelayed({ report(permissions, onResult) }, 1200)
        }

        override fun openExactAlarmSettings() {
            startActivity(Intent(Settings.ACTION_REQUEST_SCHEDULE_EXACT_ALARM).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }

        override fun openBatteryOptimizationSettings() {
            startActivity(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }

        override fun openNotificationSettings() {
            startActivity(
                Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                    .putExtra(Settings.EXTRA_APP_PACKAGE, packageName)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            )
        }

        override fun openAppDetails() {
            startActivity(
                Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$packageName"))
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            )
        }

        override fun shareText(text: String) {
            startActivity(Intent(Intent.ACTION_SEND).apply { type = "text/plain"; putExtra(Intent.EXTRA_TEXT, text) })
        }

        override fun copyToClipboard(text: String) {
            (getSystemService(Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager)
                .setPrimaryClip(ClipData.newPlainText("Eva", text))
        }
    }

    override fun onCreate(savedInstanceState: android.os.Bundle?) {
        super.onCreate(savedInstanceState)
        repo = (application as EvaApplication).repository
        val start = if (savedInstanceState == null && !repo.current().settings.onboardingDone) Screen.Onboarding else Screen.Home
        screen = when (intent.getStringExtra("tab")) {
            "socorro" -> {
                EvaEmergencyService.start(this, HelpLevel.EMERGENCIA)
                Screen.Home
            }
            "cuidador" -> Screen.CaregiverGate
            else -> start
        }
        setContent { EvaApp() }
    }

    override fun onResume() {
        super.onResume()
        AndroidSpeechEngine.stop()
    }

    private fun onPermissionsChanged() {
        AlarmScheduler.rescheduleAll(this, repo.current())
    }

    @Composable
    private fun EvaApp() {
        val state by repo.state.collectAsState()
        val host = remember { permissionHost }

        LaunchedEffect(state.settings.onboardingDone, screen) {
            if (!state.settings.onboardingDone && screen != Screen.Onboarding) screen = Screen.Onboarding
            if (screen == Screen.Home && state.settings.consentAccepted.not()) screen = Screen.Onboarding
        }

        when (screen) {
            Screen.Onboarding -> OnboardingScreen(repo, host, onFinished = { screen = Screen.Home })
            Screen.CaregiverGate -> CaregiverGate(
                repo = repo,
                onUnlocked = { screen = Screen.CaregiverHub },
                onBack = { screen = Screen.Home },
            )
            Screen.CaregiverHub -> CaregiverHub(
                repo = repo,
                state = state,
                host = host,
                onLock = { screen = Screen.CaregiverGate },
                onBack = { screen = Screen.Home },
            )
            Screen.Home -> HomeScreen(
                repo = repo,
                state = state,
                lastMessage = lastMessage,
                onRepeat = { text ->
                    if (!text.isNullOrBlank()) {
                        lastMessage = text
                        AndroidSpeechEngine.speak(text, state.settings.speechRate)
                    }
                },
                onCaregiverClick = { screen = Screen.CaregiverGate },
            )
        }
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        onPermissionsChanged()
    }
}
