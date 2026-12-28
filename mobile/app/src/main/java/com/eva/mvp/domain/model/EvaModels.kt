package com.eva.mvp.domain.model

/**
 * Modelos locais do MVP determinístico da Eva.
 *
 * Nenhum modelo representa IA local, endpoint remoto, reconhecimento de voz,
 * detecção de queda ou confirmação obrigatória de "já tomei".
 */

import com.eva.mvp.domain.rules.ReminderRules

data class Reminder(
    val id: String,
    val name: String,
    val hour: Int,
    val minute: Int,
    val message: String,
    val messageBefore: String? = null,
    val messageAfter: String? = null,
    /** Primeiro dia da janela de 5 dias (AAAA-MM-DD no fuso local), quando aplicável. */
    val startDate: String? = null,
    /** Duração da janela em dias a partir de startDate; 0 = sem janela. */
    val days: Int = 0,
    val enabled: Boolean = true,
    val createdBy: String = "sistema",
    val updatedAt: Long = 0L,
) {
    val timeLabel: String get() = "%02d:%02d".format(hour, minute)
}

/** Registro de disparo do lembrete. Nunca solicita confirmação à usuária. */
data class ReminderLogEntry(
    val id: String,
    val reminderId: String,
    val name: String,
    val message: String,
    val sentAt: Long,
    val status: ReminderDeliveryStatus = ReminderDeliveryStatus.ENVIADO,
    val spoken: Boolean = false,
    val late: Boolean = false,
    val channel: String = "notificacao+tts",
) {
    enum class ReminderDeliveryStatus { ENVIADO, FALHOU }
}

/** Registro de adesão feito EXCLUSIVAMENTE pelo cuidador no Modo Cuidador. */
data class AdherenceRecord(
    val id: String,
    val reminderId: String,
    val dateKey: String,
    val status: AdherenceStatus,
    val registeredAt: Long,
    val registeredBy: String = "cuidador",
) {
    enum class AdherenceStatus { TOMOU, NAO_TOMOU }
}

data class EmergencyContact(
    val id: String,
    val name: String,
    val phone: String = "",
    val priority: Int,
    /** true = número ainda não confirmado; nunca disca nem envia SMS. */
    val pending: Boolean = true,
    val canReceiveSummary: Boolean = true,
    val relation: String? = null,
)

enum class HelpLevel { AJUDA, EMERGENCIA }

data class HelpEvent(
    val at: Long,
    val type: String,
    val contactName: String? = null,
    val phoneMasked: String? = null,
    val detail: String? = null,
)

data class HelpIncident(
    val id: String,
    val level: HelpLevel,
    val origin: String = "botao",
    val startedAt: Long,
    val status: String = "iniciado",
    val batteryPct: Int? = null,
    val charging: Boolean = false,
    val deviceName: String = "Celular da dona Zete",
    val calmReply: String,
    val events: List<HelpEvent> = emptyList(),
    val smsSent: Boolean = false,
    val callSequenceStopped: Boolean = false,
    val lastLocation: LocationFix? = null,
)

data class LocationFix(
    val id: String,
    val latitude: Double,
    val longitude: Double,
    val accuracyM: Float,
    val provider: String,
    val source: LocationSource,
    val capturedAt: Long,
    val stale: Boolean = false,
) {
    enum class LocationSource { GPS, REDE, ULTIMO }

    val mapsUrl: String get() = "https://www.google.com/maps?q=$latitude,$longitude"
}

data class DeviceAlertConfig(
    val enabled: Boolean = true,
    val lowPct: Int = 15,
    val criticalPct: Int = 5,
    val rearmPct: Int = 20,
    val idleHours: Float = 4f,
    val dayStartHour: Int = 8,
    val dayEndHour: Int = 21,
    val speakEnabled: Boolean = true,
    val speakStartHour: Int = 7,
    val speakEndHour: Int = 21,
    val speakCooldownMin: Int = 30,
    val cooldownMin: Int = 60,
    val speakText: String = "Dona Zete, a bateria do celular está acabando. Por favor, coloque o celular para carregar.",
)

data class DeviceAlertEvent(
    val id: String,
    val kind: Kind,
    val at: Long,
    val detail: String,
    val spoken: Boolean = false,
    val smsSent: Boolean = false,
) {
    enum class Kind { BATERIA_BAIXA, BATERIA_CRITICA, CELULAR_PARADO }
}

/** Resumo diário determinístico das 21h30, sem nenhum texto gerado por IA. */
data class DailySummary(
    val dateKey: String,
    val generatedAt: Long,
    val text: String,
    val remindersSent: Int,
    val helpIncidents: Int,
    val deviceAlerts: Int,
    val smsSent: Boolean = false,
    val sentAt: Long? = null,
)

data class AppSettings(
    val onboardingDone: Boolean = false,
    val consentAccepted: Boolean = false,
    val caregiverPinHash: String? = null,
    val caregiverPinSalt: String? = null,
    val voiceEnabled: Boolean = true,
    val remindersMasterEnabled: Boolean = true,
    val summaryEnabled: Boolean = true,
    val summaryHour: Int = 21,
    val summaryMinute: Int = 30,
    val smsEnabled: Boolean = true,
    val helpCooldownSec: Int = 60,
    val helpDedupeSec: Int = 120,
    val callTimeoutSec: Int = 45,
    val deviceName: String = "Celular da dona Zete",
    val speechRate: Float = 0.85f,
    val lastCaregiverUnlockAt: Long = 0L,
)

/** Estado completo persistido localmente no aparelho, criptografado. */
data class EvaState(
    val settings: AppSettings = AppSettings(),
    val reminders: List<Reminder> = emptyList(),
    val reminderLogs: List<ReminderLogEntry> = emptyList(),
    val adherence: List<AdherenceRecord> = emptyList(),
    val contacts: List<EmergencyContact> = emptyList(),
    val helpIncidents: List<HelpIncident> = emptyList(),
    val locations: List<LocationFix> = emptyList(),
    val deviceAlertConfig: DeviceAlertConfig = DeviceAlertConfig(),
    val deviceAlertEvents: List<DeviceAlertEvent> = emptyList(),
    val summaries: List<DailySummary> = emptyList(),
    val lastUserInteractionAt: Long = 0L,
    val lastHelpAt: Long = 0L,
    val lastHelpSignature: String? = null,
    val lastLowBatteryAlertAt: Long = 0L,
    val lastCriticalBatteryAlertAt: Long = 0L,
    val lastIdleAlertAt: Long = 0L,
    val lastBatterySpeakAt: Long = 0L,
    val deviceLowSent: Boolean = false,
    val deviceCriticalSent: Boolean = false,
    val deviceIdleSent: Boolean = false,
    val deviceIdleSince: Long = 0L,
    val deviceIdleDay: String = "",
) {
    companion object {
        /** Valores iniciais reaproveitados de scripts/lembretes-mae.sh (origin/main). */
        fun initial(): EvaState = EvaState(
            settings = AppSettings(),
            reminders = ReminderRules.defaultRoutine(),
            contacts = ReminderRules.defaultContacts(),
            deviceAlertConfig = DeviceAlertConfig(),
        )
    }
}
