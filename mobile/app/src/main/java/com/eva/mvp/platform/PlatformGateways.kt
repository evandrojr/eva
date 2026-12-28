package com.eva.mvp.platform

import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.net.Uri
import android.os.Bundle
import android.os.Handler
import android.os.HandlerThread
import android.os.Looper
import android.provider.CallLog
import android.telephony.PhoneStateListener
import android.telephony.SmsManager
import android.telephony.TelephonyManager
import com.eva.mvp.domain.model.LocationFix
import com.eva.mvp.domain.rules.DeviceAlertRules
import com.eva.mvp.domain.rules.EmergencyRules
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.util.UUID

interface SmsGateway {
    fun send(phone: String, text: String): Boolean
}

interface CallGateway {
    /** Disca automaticamente quando CALL_PHONE foi concedido. Nunca disca 192 automaticamente. */
    fun dial(phone: String): Boolean
    /** Abre o discador para o usuário confirmar (botão "Ligar 192"). */
    fun openDialer(phone: String): Boolean
    /** Aguarda o fim da ligação e informa se houve atendimento (duração > 0). */
    fun waitForCallEnd(
        phone: String,
        startedAt: Long,
        timeoutMs: Long,
        onEnd: (answered: Boolean, inProgress: Boolean, detail: String) -> Unit,
    )
}

interface LocationGateway {
    /** GPS 30 s → rede 15 s → último local conhecido. Nunca inventa coordenadas. */
    fun requestFix(timeoutGpsMs: Long = 30_000L, timeoutNetworkMs: Long = 15_000L, onResult: (LocationFix?) -> Unit)
}

interface BatteryProvider {
    fun read(): DeviceAlertRules.BatterySnapshot
}

private fun Context.granted(permission: String): Boolean =
    checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

class AndroidSmsGateway(private val context: Context) : SmsGateway {
    override fun send(phone: String, text: String): Boolean {
        if (!context.granted(android.Manifest.permission.SEND_SMS) || !EmergencyRules.isValidPhone(phone)) return false
        return runCatching {
            val sms = SmsManager.getDefault()
            val parts = sms.divideMessage(text)
            sms.sendMultipartTextMessage(phone, null, parts, null, null)
            true
        }.getOrDefault(false)
    }
}

class AndroidCallGateway(private val context: Context) : CallGateway {
    private val telephony = context.getSystemService(Context.TELEPHONY_SERVICE) as TelephonyManager

    override fun dial(phone: String): Boolean {
        if (!context.granted(android.Manifest.permission.CALL_PHONE) || !EmergencyRules.isValidPhone(phone)) return false
        val intent = Intent(Intent.ACTION_CALL, Uri.parse("tel:$phone")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        return runCatching { context.startActivity(intent); true }.getOrDefault(false)
    }

    override fun openDialer(phone: String): Boolean {
        val intent = Intent(Intent.ACTION_DIAL, Uri.parse("tel:$phone")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        return runCatching { context.startActivity(intent); true }.getOrDefault(false)
    }

    override fun waitForCallEnd(
        phone: String,
        startedAt: Long,
        timeoutMs: Long,
        onEnd: (answered: Boolean, inProgress: Boolean, detail: String) -> Unit,
    ) {
        val main = Handler(Looper.getMainLooper())
        var finished = false
        var listener: PhoneStateListener? = null

        fun finish(answered: Boolean, inProgress: Boolean, detail: String) {
            if (finished) return
            finished = true
            if (listener != null) {
                runCatching { telephony.listen(listener, PhoneStateListener.LISTEN_NONE) }
            }
            main.post { onEnd(answered, inProgress, detail) }
        }

        val checkLog: () -> Pair<Boolean, String> = {
            var duration = -1L
            if (context.granted(android.Manifest.permission.READ_CALL_LOG)) {
                runCatching {
                    val cursor = context.contentResolver.query(
                        CallLog.Calls.CONTENT_URI,
                        arrayOf(CallLog.Calls.DATE, CallLog.Calls.DURATION, CallLog.Calls.NUMBER, CallLog.Calls.TYPE),
                        "${CallLog.Calls.TYPE} = ? AND ${CallLog.Calls.DATE} >= ?",
                        arrayOf(CallLog.Calls.OUTGOING_TYPE.toString(), (startedAt - 5_000).toString()),
                        "${CallLog.Calls.DATE} DESC",
                    )
                    cursor?.use { c ->
                        val dateIdx = c.getColumnIndex(CallLog.Calls.DATE)
                        val durIdx = c.getColumnIndex(CallLog.Calls.DURATION)
                        val numIdx = c.getColumnIndex(CallLog.Calls.NUMBER)
                        while (c.moveToNext() && duration < 0) {
                            val num = if (numIdx >= 0) c.getString(numIdx) else ""
                            val same = EmergencyRules.digits(num).takeLast(8) == EmergencyRules.digits(phone).takeLast(8)
                            if (same && dateIdx >= 0 && durIdx >= 0 && c.getLong(dateIdx) >= startedAt - 5_000) {
                                duration = c.getLong(durIdx)
                            }
                        }
                    }
                }
            }
            if (duration >= 0 && duration > 0) true to formatDuration(duration) else false to "00:00"
        }

        if (context.granted(android.Manifest.permission.READ_PHONE_STATE)) {
            listener = object : PhoneStateListener() {
                override fun onCallStateChanged(state: Int, phoneNumber: String?) {
                    if (state == TelephonyManager.CALL_STATE_IDLE) {
                        CoroutineScope(Dispatchers.IO).launch {
                            delay(1_500)
                            val (answered, dur) = checkLog()
                            finish(answered, false, dur)
                        }
                    }
                }
            }
            runCatching { telephony.listen(listener, PhoneStateListener.LISTEN_CALL_STATE) }
        }
        CoroutineScope(Dispatchers.IO).launch {
            delay(timeoutMs)
            val (answered, dur) = checkLog()
            if (answered) finish(true, false, dur)
            else finish(false, true, "sem registro de atendimento")
        }
    }

    private fun formatDuration(secs: Long): String = "%02d:%02d".format(secs / 60, secs % 60)
}

class AndroidLocationGateway(private val context: Context) : LocationGateway {
    private val manager = context.getSystemService(Context.LOCATION_SERVICE) as LocationManager
    private val thread = HandlerThread("eva-location").apply { start() }
    private val handler = Handler(thread.looper)

    override fun requestFix(timeoutGpsMs: Long, timeoutNetworkMs: Long, onResult: (LocationFix?) -> Unit) {
        handler.post {
            val fine = context.granted(android.Manifest.permission.ACCESS_FINE_LOCATION)
            val coarse = context.granted(android.Manifest.permission.ACCESS_COARSE_LOCATION)
            if (!fine && !coarse) {
                mainPost(onResult, null)
                return@post
            }
            val gpsOk = fine && runCatching { manager.isProviderEnabled(LocationManager.GPS_PROVIDER) }.getOrDefault(false)
            val netOk = runCatching { manager.isProviderEnabled(LocationManager.NETWORK_PROVIDER) }.getOrDefault(false)

            when {
                gpsOk -> singleUpdate(LocationManager.GPS_PROVIDER, timeoutGpsMs) { fix ->
                    if (fix != null) mainPost(onResult, fix)
                    else if (netOk) singleUpdate(LocationManager.NETWORK_PROVIDER, timeoutNetworkMs) { net ->
                        mainPost(onResult, net ?: lastKnown(fine, coarse))
                    } else mainPost(onResult, lastKnown(fine, coarse))
                }
                netOk -> singleUpdate(LocationManager.NETWORK_PROVIDER, timeoutNetworkMs) { net ->
                    mainPost(onResult, net ?: lastKnown(fine, coarse))
                }
                else -> mainPost(onResult, lastKnown(fine, coarse))
            }
        }
    }

    private fun singleUpdate(provider: String, timeoutMs: Long, done: (LocationFix?) -> Unit) {
        var delivered = false
        val listener = object : LocationListener {
            override fun onLocationChanged(location: Location) {
                if (delivered) return
                delivered = true
                handler.removeCallbacksAndMessages(null)
                runCatching { manager.removeUpdates(this) }
                done(location.toFix(fromGps = provider == LocationManager.GPS_PROVIDER, stale = false))
            }
            override fun onStatusChanged(provider: String?, status: Int, extras: Bundle?) {}
            override fun onProviderEnabled(provider: String) {}
            override fun onProviderDisabled(provider: String) {}
        }
        runCatching { manager.requestSingleUpdate(provider, listener, handler.looper) }
            .onFailure { if (!delivered) { delivered = true; done(null) } }
        handler.postDelayed({
            if (!delivered) {
                delivered = true
                runCatching { manager.removeUpdates(listener) }
                done(null)
            }
        }, timeoutMs)
    }

    private fun lastKnown(fine: Boolean, coarse: Boolean): LocationFix? {
        val providers = buildList {
            if (fine) add(LocationManager.GPS_PROVIDER)
            add(LocationManager.NETWORK_PROVIDER)
            add(LocationManager.PASSIVE_PROVIDER)
        }
        for (p in providers) {
            val loc = runCatching { manager.getLastKnownLocation(p) }.getOrNull() ?: continue
            if (loc.latitude in -90.0..90.0 && loc.longitude in -180.0..180.0) {
                return loc.toFix(fromGps = p == LocationManager.GPS_PROVIDER, stale = true)
            }
        }
        return null
    }

    private fun Location.toFix(fromGps: Boolean, stale: Boolean) = LocationFix(
        id = "loc-" + UUID.randomUUID(),
        latitude = latitude,
        longitude = longitude,
        accuracyM = accuracy,
        provider = provider ?: "desconhecido",
        source = if (stale) LocationFix.LocationSource.ULTIMO
        else if (fromGps) LocationFix.LocationSource.GPS else LocationFix.LocationSource.REDE,
        capturedAt = if (time > 0) time else System.currentTimeMillis(),
        stale = stale,
    )

    private fun mainPost(onResult: (LocationFix?) -> Unit, fix: LocationFix?) {
        Handler(Looper.getMainLooper()).post { onResult(fix) }
    }
}

class AndroidBatteryProvider(private val context: Context) : BatteryProvider {
    override fun read(): DeviceAlertRules.BatterySnapshot {
        val intent = context.registerReceiver(
            null,
            IntentFilterCompat.batteryChanged(),
        ) ?: return DeviceAlertRules.BatterySnapshot(0, false, false)
        val level = intent.getIntExtra(android.os.BatteryManager.EXTRA_LEVEL, -1)
        val scale = intent.getIntExtra(android.os.BatteryManager.EXTRA_SCALE, 100)
        val plugged = intent.getIntExtra(android.os.BatteryManager.EXTRA_PLUGGED, 0)
        if (level < 0 || scale <= 0) return DeviceAlertRules.BatterySnapshot(0, false, false)
        val pct = (level * 100) / scale
        return DeviceAlertRules.BatterySnapshot(pct, plugged != 0, true)
    }
}

private object IntentFilterCompat {
    fun batteryChanged() = android.content.IntentFilter(android.content.Intent.ACTION_BATTERY_CHANGED)
}
