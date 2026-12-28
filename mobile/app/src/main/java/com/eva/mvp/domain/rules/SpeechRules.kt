package com.eva.mvp.domain.rules

/** Regras de fala pt-BR herdadas do EVA (persona da Dona Zete, Salvador). */
object SpeechRules {
    const val EMERGENCIA_REPLY =
        "Calma, dona Zete, estou aqui com a senhora. Já avisei seu filho agora mesmo. Se for algo grave, ligue para o SAMU, um nove dois."
    const val AJUDA_REPLY =
        "Calma, já avisei seu filho. Se for algo grave, ligue para o SAMU, um nove dois."
    const val BATTERY_SPEAK_TEXT =
        "Dona Zete, a bateria do celular está acabando. Por favor, coloque o celular para carregar."

    /** Nomes de pessoas em Salvador nunca levam artigo ("de tio Paulo", "Evandro ligou"). */
    private val personNames = listOf(
        "Evandro", "Ana Paula", "Amanda", "Júnior", "Junior", "tio Paulo", "Tio Paulo", "Zete", "dona Zete"
    )
    private val articleBeforeName = Regex(
        "\\b(o|O|a|A|os|Os|as|As|do|Do|da|Da|dos|Dos|das|Das|no|No|na|Na)\\s+(" +
            personNames.joinToString("|") { Regex.escape(it) } + ")\\b"
    )
    private val emojiOrMarkdown = Regex("[\\uD83C-\\uDBFF\\uDC00-\\uDFFF\\u2600-\\u27BF*_`#>\\[\\]]")

    /** Sanitiza texto para TTS: sem markdown, emojis, links ou artigo antes de nome de pessoa. */
    fun sanitize(text: String): String {
        var out = text.replace(emojiOrMarkdown, " ")
            .replace(Regex("https?://\\S+"), " ")
            .replace(Regex("\\s+"), " ")
            .trim()
        // "de tio Paulo" é a forma correta em Salvador: sem artigo antes do nome.
        out = articleBeforeName.replace(out) { m ->
            val article = m.groupValues[1].lowercase()
            val name = m.groupValues[2]
            when (article) {
                "do", "da", "dos", "das", "no", "na" -> "de $name"
                else -> name
            }
        }
        return out.replace(Regex("\\s+"), " ").trim()
    }

    /** "192" falado como "um nove dois" (sem jamais discar automaticamente). */
    fun speakable(text: String): String = sanitize(text).replace(Regex("\\b192\\b"), "um nove dois")

    fun calmReply(level: com.eva.mvp.domain.model.HelpLevel): String =
        when (level) {
            com.eva.mvp.domain.model.HelpLevel.EMERGENCIA -> EMERGENCIA_REPLY
            com.eva.mvp.domain.model.HelpLevel.AJUDA -> AJUDA_REPLY
        }
}
