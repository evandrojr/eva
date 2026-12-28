package com.eva.mvp.domain.store

import com.eva.mvp.domain.model.EvaState
import org.json.JSONObject
import java.io.File

/**
 * Persistência local. A implementação em produção criptografa o JSON com chave
 * no AndroidKeyStore e faz escrita atômica com rotação de backup, para que
 * corrupção nunca apague silenciosamente a rotina ou os contatos.
 */
interface LocalStore {
    fun load(): EvaState
    fun save(state: EvaState)
    fun erase()
    fun exportJson(): String
}

class InMemoryStore(private var state: EvaState = EvaState.initial()) : LocalStore {
    override fun load(): EvaState = state
    override fun save(state: EvaState) { this.state = state }
    override fun erase() { state = EvaState() }
    override fun exportJson(): String = EvaStateSerializer.serialize(state)
}

/** Cifra simétrica de texto; no Android usa AES/GCM com chave no KeyStore. */
interface TextCipher {
    fun encrypt(plain: String): String
    fun decrypt(cipherText: String): String
}

class PassThroughCipher : TextCipher {
    override fun encrypt(plain: String): String = plain
    override fun decrypt(cipherText: String): String = cipherText
}

class JsonFileStore(
    private val file: File,
    private val cipher: TextCipher = PassThroughCipher(),
    private val maxBackups: Int = 2,
) : LocalStore {

    private val backupDir = File(file.parentFile, "${file.name}.backups")

    override fun load(): EvaState {
        val candidates = listOf(file) + backupFiles()
        for (candidate in candidates) {
            if (!candidate.exists()) continue
            val raw = runCatching { candidate.readText(Charsets.UTF_8) }.getOrNull() ?: continue
            val state = runCatching {
                val payload = if (raw.startsWith("{")) {
                    JSONObject(raw).optString("data", raw)
                } else raw
                EvaStateSerializer.deserialize(cipher.decrypt(payload))
            }.getOrNull()
            if (state != null) return state
            // Arquivo corrompido é renomeado para não ser reaberto; tenta o backup seguinte.
            runCatching { candidate.renameTo(File(candidate.parentFile, "${candidate.name}.corrupt-${System.currentTimeMillis()}")) }
        }
        return EvaState.initial()
    }

    override fun save(state: EvaState) {
        file.parentFile?.mkdirs()
        val envelope = JSONObject().apply {
            put("version", 1)
            put("data", cipher.encrypt(EvaStateSerializer.serialize(state)))
        }.toString()
        if (file.exists()) rotateBackup()
        val tmp = File(file.parentFile, "${file.name}.tmp")
        tmp.writeText(envelope, Charsets.UTF_8)
        // Escrita atômica no mesmo sistema de arquivos.
        if (!tmp.renameTo(file)) {
            tmp.delete()
            error("Falha ao gravar estado local da Eva")
        }
    }

    override fun erase() {
        file.delete()
        backupFiles().forEach { it.delete() }
        backupDir.delete()
    }

    override fun exportJson(): String = EvaStateSerializer.serialize(load())

    private fun backupFiles(): List<File> =
        backupDir.listFiles()?.sortedByDescending { it.name } ?: emptyList()

    private fun rotateBackup() {
        backupDir.mkdirs()
        val stamp = System.currentTimeMillis()
        runCatching { file.copyTo(File(backupDir, "state-$stamp.json"), overwrite = true) }
        val all = backupFiles()
        if (all.size > maxBackups) all.drop(maxBackups).forEach { it.delete() }
    }
}
