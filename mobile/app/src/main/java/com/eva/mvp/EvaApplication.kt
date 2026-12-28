package com.eva.mvp

import android.app.Application
import android.app.Activity
import android.os.Bundle
import com.eva.mvp.domain.store.AndroidKeystoreCipher
import com.eva.mvp.domain.store.EvaRepository
import com.eva.mvp.domain.store.JsonFileStore
import com.eva.mvp.platform.AlarmScheduler
import com.eva.mvp.platform.AndroidSpeechEngine
import com.eva.mvp.platform.Notifications

/** Inicialização local: repositório criptografado, canais, TTS e reagendamento. */
class EvaApplication : Application() {
    lateinit var repository: EvaRepository
        private set

    override fun onCreate() {
        super.onCreate()
        val store = JsonFileStore(
            file = java.io.File(filesDir, "eva-state.json"),
            cipher = AndroidKeystoreCipher(this),
        )
        repository = EvaRepository(store)
        Notifications.createChannels(this)
        AndroidSpeechEngine.init(this)
        AlarmScheduler.rescheduleAll(this, repository.current())
        repository.recordUserInteraction()

        registerActivityLifecycleCallbacks(object : ActivityLifecycleCallbacks {
            override fun onActivityResumed(activity: Activity) {
                repository.recordUserInteraction()
            }
            override fun onActivityPaused(activity: Activity) = Unit
            override fun onActivityCreated(activity: Activity, savedInstanceState: Bundle?) = Unit
            override fun onActivityStarted(activity: Activity) = Unit
            override fun onActivityStopped(activity: Activity) = Unit
            override fun onActivitySaveInstanceState(activity: Activity, outState: Bundle) = Unit
            override fun onActivityDestroyed(activity: Activity) = Unit
        })
    }
}
