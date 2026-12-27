package org.openread.offline

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import org.openread.bridge.mobile.SecretStore
import java.io.File
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal class ReaderSecrets(data: File) : SecretStore {
    private val store = AtomicFile(File(data, "services.enc"))

    @Synchronized
    override fun load(): String {
        if (!store.baseFile.exists()) return ""
        val envelope = store.readFully()
        require(envelope.size > IV_BYTES && envelope[0] == VERSION)
        val cipher = Cipher.getInstance(CIPHER)
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, envelope, 1, IV_BYTES))
        return cipher.doFinal(envelope, 1 + IV_BYTES, envelope.size - 1 - IV_BYTES).decodeToString()
    }

    @Synchronized
    override fun save(value: String) {
        val cipher = Cipher.getInstance(CIPHER)
        cipher.init(Cipher.ENCRYPT_MODE, key())
        check(cipher.iv.size == IV_BYTES)
        val bytes = cipher.doFinal(value.encodeToByteArray())
        val output = store.startWrite()
        try {
            output.write(VERSION.toInt())
            output.write(cipher.iv)
            output.write(bytes)
            store.finishWrite(output)
        } catch (failure: Exception) {
            store.failWrite(output)
            throw failure
        }
    }

    private fun key(): SecretKey {
        val keystore = KeyStore.getInstance(PROVIDER).apply { load(null) }
        (keystore.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, PROVIDER).run {
            init(KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .build())
            generateKey()
        }
    }

    private companion object {
        const val PROVIDER = "AndroidKeyStore"
        const val ALIAS = "openread-online-services"
        const val CIPHER = "AES/GCM/NoPadding"
        const val IV_BYTES = 12
        const val VERSION: Byte = 1
    }
}
