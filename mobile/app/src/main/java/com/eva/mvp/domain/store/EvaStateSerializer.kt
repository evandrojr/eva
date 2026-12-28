package com.eva.mvp.domain.store

import com.eva.mvp.domain.model.AdherenceRecord
import com.eva.mvp.domain.model.AppSettings
import com.eva.mvp.domain.model.DailySummary
import com.eva.mvp.domain.model.DeviceAlertConfig
import com.eva.mvp.domain.model.DeviceAlertEvent
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.model.EmergencyContact
import com.eva.mvp.domain.model.HelpEvent
import com.eva.mvp.domain.model.HelpIncident
import com.eva.mvp.domain.model.HelpLevel
import com.eva.mvp.domain.model.LocationFix
import com.eva.mvp.domain.model.Reminder
import com.eva.mvp.domain.model.ReminderLogEntry
import org.json.JSONArray
import org.json.JSONObject

/** Serialização JSON explícita e tolerante: campos ausentes usam padrões seguros. */
object EvaStateSerializer {

    fun serialize(state: EvaState): String {
        val root = JSONObject()
        root.put("settings", JSONObject().apply {
            put("onboardingDone", state.settings.onboardingDone)
            put("consentAccepted", state.settings.consentAccepted)
            put("caregiverPinHash", state.settings.caregiverPinHash ?: JSONObject.NULL)
            put("caregiverPinSalt", state.settings.caregiverPinSalt ?: JSONObject.NULL)
            put("voiceEnabled", state.settings.voiceEnabled)
            put("remindersMasterEnabled", state.settings.remindersMasterEnabled)
            put("summaryEnabled", state.settings.summaryEnabled)
            put("summaryHour", state.settings.summaryHour)
            put("summaryMinute", state.settings.summaryMinute)
            put("smsEnabled", state.settings.smsEnabled)
            put("helpCooldownSec", state.settings.helpCooldownSec)
            put("helpDedupeSec", state.settings.helpDedupeSec)
            put("callTimeoutSec", state.settings.callTimeoutSec)
            put("deviceName", state.settings.deviceName)
            put("speechRate", state.settings.speechRate.toDouble())
            put("lastCaregiverUnlockAt", state.settings.lastCaregiverUnlockAt)
        })
        root.put("reminders", JSONArray(state.reminders.map { r ->
            JSONObject().apply {
                put("id", r.id); put("name", r.name); put("hour", r.hour); put("minute", r.minute)
                put("message", r.message); put("messageBefore", r.messageBefore ?: JSONObject.NULL)
                put("messageAfter", r.messageAfter ?: JSONObject.NULL)
                put("startDate", r.startDate ?: JSONObject.NULL); put("days", r.days)
                put("enabled", r.enabled); put("createdBy", r.createdBy); put("updatedAt", r.updatedAt)
            }
        }))
        root.put("reminderLogs", JSONArray(state.reminderLogs.map { l ->
            JSONObject().apply {
                put("id", l.id); put("reminderId", l.reminderId); put("name", l.name)
                put("message", l.message); put("sentAt", l.sentAt)
                put("status", l.status.name); put("spoken", l.spoken); put("late", l.late)
                put("channel", l.channel)
            }
        }))
        root.put("adherence", JSONArray(state.adherence.map { a ->
            JSONObject().apply {
                put("id", a.id); put("reminderId", a.reminderId); put("dateKey", a.dateKey)
                put("status", a.status.name); put("registeredAt", a.registeredAt)
                put("registeredBy", a.registeredBy)
            }
        }))
        root.put("contacts", JSONArray(state.contacts.map { c ->
            JSONObject().apply {
                put("id", c.id); put("name", c.name); put("phone", c.phone)
                put("priority", c.priority); put("pending", c.pending)
                put("canReceiveSummary", c.canReceiveSummary); put("relation", c.relation ?: JSONObject.NULL)
            }
        }))
        root.put("helpIncidents", JSONArray(state.helpIncidents.map { inc ->
            JSONObject().apply {
                put("id", inc.id); put("level", inc.level.name); put("origin", inc.origin)
                put("startedAt", inc.startedAt); put("status", inc.status)
                put("batteryPct", inc.batteryPct ?: JSONObject.NULL); put("charging", inc.charging)
                put("deviceName", inc.deviceName); put("calmReply", inc.calmReply)
                put("smsSent", inc.smsSent); put("callSequenceStopped", inc.callSequenceStopped)
                put("lastLocation", inc.lastLocation?.let { locJson(it) } ?: JSONObject.NULL)
                put("events", JSONArray(inc.events.map { e ->
                    JSONObject().apply {
                        put("at", e.at); put("type", e.type)
                        put("contactName", e.contactName ?: JSONObject.NULL)
                        put("phoneMasked", e.phoneMasked ?: JSONObject.NULL)
                        put("detail", e.detail ?: JSONObject.NULL)
                    }
                }))
            }
        }))
        root.put("locations", JSONArray(state.locations.map { locJson(it) }))
        root.put("deviceAlertConfig", JSONObject().apply {
            val c = state.deviceAlertConfig
            put("enabled", c.enabled); put("lowPct", c.lowPct); put("criticalPct", c.criticalPct)
            put("rearmPct", c.rearmPct); put("idleHours", c.idleHours.toDouble())
            put("dayStartHour", c.dayStartHour); put("dayEndHour", c.dayEndHour)
            put("speakEnabled", c.speakEnabled); put("speakStartHour", c.speakStartHour)
            put("speakEndHour", c.speakEndHour); put("speakCooldownMin", c.speakCooldownMin)
            put("cooldownMin", c.cooldownMin); put("speakText", c.speakText)
        })
        root.put("deviceAlertEvents", JSONArray(state.deviceAlertEvents.map { e ->
            JSONObject().apply {
                put("id", e.id); put("kind", e.kind.name); put("at", e.at)
                put("detail", e.detail); put("spoken", e.spoken); put("smsSent", e.smsSent)
            }
        }))
        root.put("summaries", JSONArray(state.summaries.map { s ->
            JSONObject().apply {
                put("dateKey", s.dateKey); put("generatedAt", s.generatedAt); put("text", s.text)
                put("remindersSent", s.remindersSent); put("helpIncidents", s.helpIncidents)
                put("deviceAlerts", s.deviceAlerts); put("smsSent", s.smsSent); put("sentAt", s.sentAt ?: JSONObject.NULL)
            }
        }))
        root.put("lastUserInteractionAt", state.lastUserInteractionAt)
        root.put("lastHelpAt", state.lastHelpAt)
        putNullable(root, "lastHelpSignature", state.lastHelpSignature)
        root.put("lastLowBatteryAlertAt", state.lastLowBatteryAlertAt)
        root.put("lastCriticalBatteryAlertAt", state.lastCriticalBatteryAlertAt)
        root.put("lastIdleAlertAt", state.lastIdleAlertAt)
        root.put("lastBatterySpeakAt", state.lastBatterySpeakAt)
        root.put("deviceLowSent", state.deviceLowSent)
        root.put("deviceCriticalSent", state.deviceCriticalSent)
        root.put("deviceIdleSent", state.deviceIdleSent)
        root.put("deviceIdleSince", state.deviceIdleSince)
        root.put("deviceIdleDay", state.deviceIdleDay)
        return root.toString(2)
    }

    fun deserialize(raw: String): EvaState {
        val root = JSONObject(raw)
        val s = root.optJSONObject("settings") ?: JSONObject()
        val settings = AppSettings(
            onboardingDone = s.optBoolean("onboardingDone", false),
            consentAccepted = s.optBoolean("consentAccepted", false),
            caregiverPinHash = optNullableString(s, "caregiverPinHash"),
            caregiverPinSalt = optNullableString(s, "caregiverPinSalt"),
            voiceEnabled = s.optBoolean("voiceEnabled", true),
            remindersMasterEnabled = s.optBoolean("remindersMasterEnabled", true),
            summaryEnabled = s.optBoolean("summaryEnabled", true),
            summaryHour = s.optInt("summaryHour", 21),
            summaryMinute = s.optInt("summaryMinute", 30),
            smsEnabled = s.optBoolean("smsEnabled", true),
            helpCooldownSec = s.optInt("helpCooldownSec", 60),
            helpDedupeSec = s.optInt("helpDedupeSec", 120),
            callTimeoutSec = s.optInt("callTimeoutSec", 45),
            deviceName = s.optString("deviceName", "Celular da dona Zete"),
            speechRate = s.optDouble("speechRate", 0.85).toFloat(),
            lastCaregiverUnlockAt = s.optLong("lastCaregiverUnlockAt", 0L),
        )
        val reminders = root.optJSONArray("reminders").mapEach { o ->
            Reminder(
                id = o.optString("id"), name = o.optString("name"),
                hour = o.optInt("hour", 0), minute = o.optInt("minute", 0),
                message = o.optString("message"),
                messageBefore = optNullableString(o, "messageBefore"),
                messageAfter = optNullableString(o, "messageAfter"),
                startDate = optNullableString(o, "startDate"),
                days = o.optInt("days", 0),
                enabled = o.optBoolean("enabled", true),
                createdBy = o.optString("createdBy", "sistema"),
                updatedAt = o.optLong("updatedAt", 0L),
            )
        }.filter { it.id.isNotBlank() }
        val logs = root.optJSONArray("reminderLogs").mapEach { o ->
            ReminderLogEntry(
                id = o.optString("id"), reminderId = o.optString("reminderId"),
                name = o.optString("name"), message = o.optString("message"),
                sentAt = o.optLong("sentAt", 0L),
                status = enumValue(o.optString("status"), ReminderLogEntry.ReminderDeliveryStatus.ENVIADO),
                spoken = o.optBoolean("spoken", false), late = o.optBoolean("late", false),
                channel = o.optString("channel", "notificacao+tts"),
            )
        }
        val adherence = root.optJSONArray("adherence").mapEach { o ->
            AdherenceRecord(
                id = o.optString("id"), reminderId = o.optString("reminderId"),
                dateKey = o.optString("dateKey"),
                status = enumValue(o.optString("status"), AdherenceRecord.AdherenceStatus.TOMOU),
                registeredAt = o.optLong("registeredAt", 0L),
                registeredBy = o.optString("registeredBy", "cuidador"),
            )
        }
        val contacts = root.optJSONArray("contacts").mapEach { o ->
            EmergencyContact(
                id = o.optString("id"), name = o.optString("name"),
                phone = o.optString("phone", ""), priority = o.optInt("priority", 99),
                pending = o.optBoolean("pending", true),
                canReceiveSummary = o.optBoolean("canReceiveSummary", true),
                relation = optNullableString(o, "relation"),
            )
        }
        val locations = root.optJSONArray("locations").mapEach { locFromJson(it) }
        val incidents = root.optJSONArray("helpIncidents").mapEach { o ->
            val events = o.optJSONArray("events").mapEach { e ->
                HelpEvent(
                    at = e.optLong("at", 0L), type = e.optString("type"),
                    contactName = optNullableString(e, "contactName"),
                    phoneMasked = optNullableString(e, "phoneMasked"),
                    detail = optNullableString(e, "detail"),
                )
            }
            HelpIncident(
                id = o.optString("id"),
                level = enumValue(o.optString("level"), HelpLevel.AJUDA),
                origin = o.optString("origin", "botao"),
                startedAt = o.optLong("startedAt", 0L),
                status = o.optString("status", "iniciado"),
                batteryPct = if (o.isNull("batteryPct")) null else o.optInt("batteryPct"),
                charging = o.optBoolean("charging", false),
                deviceName = o.optString("deviceName", "Celular da dona Zete"),
                calmReply = o.optString("calmReply"),
                events = events,
                smsSent = o.optBoolean("smsSent", false),
                callSequenceStopped = o.optBoolean("callSequenceStopped", false),
                lastLocation = if (o.isNull("lastLocation")) null else o.optJSONObject("lastLocation")?.let { locFromJson(it) },
            )
        }
        val c = root.optJSONObject("deviceAlertConfig") ?: JSONObject()
        val deviceAlertConfig = DeviceAlertConfig(
            enabled = c.optBoolean("enabled", true),
            lowPct = c.optInt("lowPct", 15),
            criticalPct = c.optInt("criticalPct", 5),
            rearmPct = c.optInt("rearmPct", 20),
            idleHours = c.optDouble("idleHours", 4.0).toFloat(),
            dayStartHour = c.optInt("dayStartHour", 8),
            dayEndHour = c.optInt("dayEndHour", 21),
            speakEnabled = c.optBoolean("speakEnabled", true),
            speakStartHour = c.optInt("speakStartHour", 7),
            speakEndHour = c.optInt("speakEndHour", 21),
            speakCooldownMin = c.optInt("speakCooldownMin", 30),
            cooldownMin = c.optInt("cooldownMin", 60),
            speakText = c.optString("speakText", SpeechRulesRef.batteryText),
        )
        val deviceAlertEvents = root.optJSONArray("deviceAlertEvents").mapEach { o ->
            DeviceAlertEvent(
                id = o.optString("id"),
                kind = enumValue(o.optString("kind"), DeviceAlertEvent.Kind.BATERIA_BAIXA),
                at = o.optLong("at", 0L), detail = o.optString("detail"),
                spoken = o.optBoolean("spoken", false), smsSent = o.optBoolean("smsSent", false),
            )
        }
        val summaries = root.optJSONArray("summaries").mapEach { o ->
            DailySummary(
                dateKey = o.optString("dateKey"), generatedAt = o.optLong("generatedAt", 0L),
                text = o.optString("text"), remindersSent = o.optInt("remindersSent", 0),
                helpIncidents = o.optInt("helpIncidents", 0), deviceAlerts = o.optInt("deviceAlerts", 0),
                smsSent = o.optBoolean("smsSent", false),
                sentAt = if (o.isNull("sentAt")) null else o.optLong("sentAt"),
            )
        }
        return EvaState(
            settings = settings, reminders = reminders, reminderLogs = logs,
            adherence = adherence, contacts = contacts, helpIncidents = incidents,
            locations = locations, deviceAlertConfig = deviceAlertConfig,
            deviceAlertEvents = deviceAlertEvents, summaries = summaries,
            lastUserInteractionAt = root.optLong("lastUserInteractionAt", 0L),
            lastHelpAt = root.optLong("lastHelpAt", 0L),
            lastHelpSignature = optNullableString(root, "lastHelpSignature"),
            lastLowBatteryAlertAt = root.optLong("lastLowBatteryAlertAt", 0L),
            lastCriticalBatteryAlertAt = root.optLong("lastCriticalBatteryAlertAt", 0L),
            lastIdleAlertAt = root.optLong("lastIdleAlertAt", 0L),
            lastBatterySpeakAt = root.optLong("lastBatterySpeakAt", 0L),
            deviceLowSent = root.optBoolean("deviceLowSent", false),
            deviceCriticalSent = root.optBoolean("deviceCriticalSent", false),
            deviceIdleSent = root.optBoolean("deviceIdleSent", false),
            deviceIdleSince = root.optLong("deviceIdleSince", 0L),
            deviceIdleDay = root.optString("deviceIdleDay", ""),
        )
    }

    private fun locFromJson(o: JSONObject) = LocationFix(
        id = o.optString("id"),
        latitude = o.optDouble("latitude", 0.0),
        longitude = o.optDouble("longitude", 0.0),
        accuracyM = o.optDouble("accuracyM", 0.0).toFloat(),
        provider = o.optString("provider", ""),
        source = enumValue(o.optString("source"), LocationFix.LocationSource.ULTIMO),
        capturedAt = o.optLong("capturedAt", 0L),
        stale = o.optBoolean("stale", false),
    )

    private fun locJson(l: LocationFix) = JSONObject().apply {
        put("id", l.id); put("latitude", l.latitude); put("longitude", l.longitude)
        put("accuracyM", l.accuracyM.toDouble()); put("provider", l.provider)
        put("source", l.source.name); put("capturedAt", l.capturedAt); put("stale", l.stale)
    }

    private fun <T : Enum<T>> enumValue(name: String?, fallback: T): T {
        val constant = name?.uppercase()?.let { raw ->
            runCatching { java.lang.Enum.valueOf(fallback.javaClass as Class<T>, raw) }.getOrNull()
        }
        return constant ?: fallback
    }

    private fun optNullableString(o: JSONObject, key: String): String? =
        if (o.isNull(key)) null else o.optString(key).takeIf { it.isNotEmpty() }

    private fun putNullable(o: JSONObject, key: String, value: String?) {
        if (value == null) o.put(key, JSONObject.NULL) else o.put(key, value)
    }

    private fun <T> JSONArray?.mapEach(transform: (JSONObject) -> T): List<T> {
        if (this == null) return emptyList()
        val list = mutableListOf<T>()
        for (i in 0 until length()) {
            runCatching { optJSONObject(i)?.let { list += transform(it) } }
        }
        return list
    }

    private object SpeechRulesRef {
        const val batteryText =
            "Dona Zete, a bateria do celular está acabando. Por favor, coloque o celular para carregar."
    }
}
