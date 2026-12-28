package com.eva.mvp.domain.store

import com.eva.mvp.domain.model.AdherenceRecord
import com.eva.mvp.domain.model.AppSettings
import com.eva.mvp.domain.model.DailySummary
import com.eva.mvp.domain.model.DeviceAlertConfig
import com.eva.mvp.domain.model.DeviceAlertEvent
import com.eva.mvp.domain.model.EmergencyContact
import com.eva.mvp.domain.model.EvaState
import com.eva.mvp.domain.model.HelpIncident
import com.eva.mvp.domain.model.LocationFix
import com.eva.mvp.domain.model.Reminder
import com.eva.mvp.domain.model.ReminderLogEntry
import com.eva.mvp.domain.rules.DailySummaryBuilder
import com.eva.mvp.domain.rules.DeviceAlertRules
import com.eva.mvp.domain.rules.EmergencyRules
import com.eva.mvp.domain.rules.ReminderRules
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.PBEKeySpec

/** Fonte única de verdade local, com atualização atômica e PIN do cuidador. */
class EvaRepository(private val store: LocalStore) {
    private val lock = Any()
    private val _state = MutableStateFlow(store.load())
    val state: StateFlow<EvaState> = _state.asStateFlow()

    fun current(): EvaState = _state.value

    fun update(transform: (EvaState) -> EvaState): EvaState = synchronized(lock) {
        val next = transform(store.load())
        store.save(next)
        _state.value = next
        next
    }

    fun updateSettings(transform: (AppSettings) -> AppSettings) = update { it.copy(settings = transform(it.settings)) }

    fun saveReminder(reminder: Reminder) = update { state ->
        require(ReminderRules.validate(reminder) == null) { ReminderRules.validate(reminder) ?: "" }
        state.copy(reminders = ReminderRules.upsert(state.reminders, reminder.copy(updatedAt = System.currentTimeMillis())))
    }

    fun deleteReminder(id: String) = update { it.copy(reminders = it.reminders.filterNot { r -> r.id == id }) }

    fun applyRoutine(routine: List<Reminder>, replaceAll: Boolean = false) = update { state ->
        routine.forEach { require(ReminderRules.validate(it) == null) { ReminderRules.validate(it) ?: "" } }
        state.copy(reminders = ReminderRules.applyRoutine(state.reminders, routine, replaceAll))
    }

    fun setAllRemindersEnabled(enabled: Boolean) = update { state ->
        state.copy(
            reminders = state.reminders.map { it.copy(enabled = enabled, updatedAt = System.currentTimeMillis()) },
            settings = state.settings.copy(remindersMasterEnabled = enabled),
        )
    }

    fun recordReminderSent(entry: ReminderLogEntry, late: Boolean = false) = update { state ->
        val capped = (state.reminderLogs + entry.copy(late = late)).takeLast(500)
        state.copy(reminderLogs = capped)
    }

    /** Registro manual de adesão feito apenas pelo cuidador (nunca cobrado da usuária). */
    fun registerAdherence(reminderId: String, dateKey: String, status: AdherenceRecord.AdherenceStatus) = update { state ->
        val others = state.adherence.filterNot { it.reminderId == reminderId && it.dateKey == dateKey }
        state.copy(adherence = (others + AdherenceRecord(
            id = "adh-$reminderId-$dateKey",
            reminderId = reminderId,
            dateKey = dateKey,
            status = status,
            registeredAt = System.currentTimeMillis(),
        )).takeLast(1000))
    }

    fun saveContact(contact: EmergencyContact) = update { state ->
        val others = state.contacts.filterNot { it.id == contact.id }
        state.copy(contacts = (others + contact).sortedBy { it.priority })
    }

    fun deleteContact(id: String) = update { it.copy(contacts = it.contacts.filterNot { c -> c.id == id }) }

    fun updateDeviceAlertConfig(transform: (DeviceAlertConfig) -> DeviceAlertConfig) = update { state ->
        state.copy(deviceAlertConfig = transform(state.deviceAlertConfig))
    }

    fun recordDeviceAlertState(
        alertState: DeviceAlertRules.State,
        events: List<DeviceAlertEvent>,
        spoken: Boolean = false,
    ) = update { state ->
        state.copy(
            deviceAlertEvents = (state.deviceAlertEvents + events.map { it.copy(spoken = spoken) }).takeLast(300),
            lastLowBatteryAlertAt = if (events.any { it.kind == DeviceAlertEvent.Kind.BATERIA_BAIXA }) alertState.lastLowAt else state.lastLowBatteryAlertAt,
            lastCriticalBatteryAlertAt = if (events.any { it.kind == DeviceAlertEvent.Kind.BATERIA_CRITICA }) alertState.lastCriticalAt else state.lastCriticalBatteryAlertAt,
            lastIdleAlertAt = if (events.any { it.kind == DeviceAlertEvent.Kind.CELULAR_PARADO }) alertState.lastIdleAt else state.lastIdleAlertAt,
            lastBatterySpeakAt = alertState.lastSpeakAt,
            deviceLowSent = alertState.lowSent,
            deviceCriticalSent = alertState.criticalSent,
            deviceIdleSent = alertState.idleSent,
            deviceIdleSince = alertState.idleSince,
            deviceIdleDay = alertState.idleDay,
        )
    }

    fun recordUserInteraction(at: Long = System.currentTimeMillis()) = update { state ->
        state.copy(lastUserInteractionAt = maxOf(state.lastUserInteractionAt, at))
    }

    fun recordLocation(fix: LocationFix) = update { state ->
        state.copy(locations = (state.locations + fix).takeLast(200))
    }

    fun startHelpIncident(incident: HelpIncident) = update { state ->
        state.copy(
            helpIncidents = (state.helpIncidents + incident).takeLast(150),
            lastHelpAt = incident.startedAt,
            lastHelpSignature = EmergencyRules.signature(incident.level),
        )
    }

    fun updateHelpIncident(id: String, transform: (HelpIncident) -> HelpIncident) = update { state ->
        state.copy(helpIncidents = state.helpIncidents.map { if (it.id == id) transform(it) else it })
    }

    /** Resumo idempotente por dia, gerado localmente sem IA. */
    fun getOrBuildDailySummary(at: Long = System.currentTimeMillis()): DailySummary = synchronized(lock) {
        val state = store.load()
        val key = DailySummaryBuilder.dateKey(at)
        state.summaries.lastOrNull { it.dateKey == key } ?: run {
            val summary = DailySummaryBuilder.build(state, at)
            val next = state.copy(summaries = (state.summaries + summary).takeLast(60))
            store.save(next)
            _state.value = next
            summary
        }
    }

    fun markSummarySent(dateKey: String, smsSent: Boolean) = update { state ->
        state.copy(summaries = state.summaries.map {
            if (it.dateKey == dateKey) it.copy(smsSent = smsSent, sentAt = System.currentTimeMillis()) else it
        })
    }

    // ── PIN do Modo Cuidador (PBKDF2, comparação em tempo constante) ─────────

    fun setCaregiverPin(pin: String) {
        require(pin.length in 4..6 && pin.all { it.isDigit() }) { "O PIN deve ter 4 a 6 dígitos." }
        val salt = ByteArray(16).also { SecureRandom().nextBytes(it) }
        val hash = pbkdf2(pin, salt)
        updateSettings {
            it.copy(
                caregiverPinSalt = Base64.getEncoder().encodeToString(salt),
                caregiverPinHash = Base64.getEncoder().encodeToString(hash),
            )
        }
    }

    fun verifyCaregiverPin(pin: String): Boolean {
        val s = current().settings
        val salt = s.caregiverPinSalt ?: return false
        val expected = s.caregiverPinHash ?: return false
        val hash = pbkdf2(pin, Base64.getDecoder().decode(salt))
        return MessageDigest.isEqual(Base64.getDecoder().decode(expected), hash)
    }

    fun hasCaregiverPin(): Boolean = current().settings.caregiverPinHash != null

    private fun pbkdf2(pin: String, salt: ByteArray): ByteArray {
        val spec = PBEKeySpec(pin.toCharArray(), salt, 10_000, 256)
        return try {
            SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256").generateSecret(spec).encoded
        } finally {
            spec.clearPassword()
        }
    }

    fun exportJson(): String = store.exportJson()

    fun eraseAll() = synchronized(lock) {
        store.erase()
        val fresh = EvaState()
        _state.value = fresh
    }
}
