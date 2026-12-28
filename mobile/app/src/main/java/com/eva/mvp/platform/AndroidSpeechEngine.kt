package com.eva.mvp.platform

import android.content.Context
import android.content.pm.PackageManager
import android.media.AudioManager
import android.media.ToneGenerator
import android.os.Build
import android.os.Bundle
import android.os.VibrationEffect
import android.os.Vibrator
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import com.eva.mvp.domain.rules.SpeechRules
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import java.util.Locale
import java.util.UUID

/**
 * TTS nativo pt-BR (sem modelo, sem STT e sem IA): fala o texto inteiro,
 * devagar (0.85), com volume de mídia elevado quando permitido.
 * Se não houver voz pt-BR instalada, devolve false e o chamador mantém
 * notificação + som + vibração e registra a limitação.
 */
object AndroidSpeechEngine {
    private var appContext: Context? = null
    private var tts: TextToSpeech? = null
    private var ready = false
    private var languageAvailable = false
    private val _speaking = MutableStateFlow(false)
    val speaking: StateFlow<Boolean> = _speaking

    fun init(context: Context) {
        if (tts != null) return
        appContext = context.applicationContext
        val engine = TextToSpeech(context.applicationContext) { status ->
            ready = status == TextToSpeech.SUCCESS
            if (ready) {
                val result = tts?.setLanguage(Locale("pt", "BR")) ?: TextToSpeech.LANG_NOT_SUPPORTED
                languageAvailable = result == TextToSpeech.LANG_COUNTRY_AVAILABLE ||
                    result == TextToSpeech.LANG_AVAILABLE ||
                    result == TextToSpeech.LANG_COUNTRY_VAR_AVAILABLE
            }
        }
        engine.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
            override fun onStart(utteranceId: String?) { _speaking.value = true }
            override fun onDone(utteranceId: String?) { _speaking.value = false }
            override fun onError(utteranceId: String?) { _speaking.value = false }
        })
        tts = engine
    }

    fun isPtBrAvailable(): Boolean = ready && languageAvailable

    /** Fala o texto completo. Nunca corta em 3 frases nem exige confirmação. */
    fun speak(text: String, rate: Float = 0.85f): Boolean {
        initIfNeeded() ?: return false
        if (!ready || !languageAvailable) return false
        val engine = tts ?: return false
        boostMediaVolume()
        val utteranceId = UUID.randomUUID().toString()
        val params = Bundle().apply { putString(TextToSpeech.Engine.KEY_PARAM_UTTERANCE_ID, utteranceId) }
        val result = engine.speak(SpeechRules.speakable(text), TextToSpeech.QUEUE_FLUSH, params, utteranceId)
        if (result == TextToSpeech.ERROR) {
            _speaking.value = false
            return false
        }
        return true
    }

    fun stop() {
        tts?.stop()
        _speaking.value = false
    }

    /** Aviso sonoro e vibração garantidos mesmo se o TTS falhar (fora da thread principal). */
    fun chimeAndVibrate() {
        val ctx = appContext ?: return
        Thread {
            runCatching {
                val generator = ToneGenerator(AudioManager.STREAM_ALARM, 100)
                repeat(3) {
                    generator.startTone(ToneGenerator.TONE_PROP_BEEP, 250)
                    Thread.sleep(400)
                }
                generator.release()
            }
            val vibrator = ctx.getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator ?: return@Thread
            val pattern = longArrayOf(0, 800, 400, 800, 400, 800)
            if (Build.VERSION.SDK_INT >= 26) {
                vibrator.vibrate(VibrationEffect.createWaveform(pattern, -1))
            } else {
                @Suppress("DEPRECATION")
                vibrator.vibrate(pattern, -1)
            }
        }.start()
    }

    private fun boostMediaVolume() {
        val ctx = appContext ?: return
        if (ctx.checkSelfPermission(android.Manifest.permission.MODIFY_AUDIO_SETTINGS) != PackageManager.PERMISSION_GRANTED) return
        val audio = ctx.getSystemService(Context.AUDIO_SERVICE) as? AudioManager ?: return
        val max = audio.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
        val minTarget = (max * 0.8).toInt()
        if (audio.getStreamVolume(AudioManager.STREAM_MUSIC) < minTarget) {
            audio.setStreamVolume(AudioManager.STREAM_MUSIC, minTarget, 0)
        }
    }

    private fun initIfNeeded(): Context? {
        if (tts == null) appContext?.let { init(it) }
        return appContext
    }

    fun shutdown() {
        tts?.shutdown()
        tts = null
        ready = false
        _speaking.value = false
    }
}
