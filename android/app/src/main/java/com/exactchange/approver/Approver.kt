package com.exactchange.approver

import android.os.Build
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyInfo
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.MessageDigest
import java.security.Signature
import java.security.spec.ECGenParameterSpec

/**
 * Holds the device-bound approval key and signs run approvals with it.
 *
 * The key is an EC P-256 keypair generated inside the Android Keystore, backed
 * by StrongBox (a dedicated secure chip) when the device has one, otherwise the
 * Trusted Execution Environment. The private key is non-exportable: it never
 * leaves secure hardware. The app only ever asks the hardware to *sign*; it
 * cannot read the private key, and neither can malware with the app's data.
 *
 * This is the "something you have" factor for approving an ExactChange run: a
 * server that holds this device's public key can verify an approval token
 * without the private key ever touching the network.
 */
object Approver {
    private const val ALIAS = "exactchange_approval_key"
    private const val STORE = "AndroidKeyStore"
    private const val SIG_ALG = "SHA256withECDSA"

    private val keyStore: KeyStore by lazy {
        KeyStore.getInstance(STORE).apply { load(null) }
    }

    data class KeyStatus(
        val publicKeyB64: String,
        val fingerprint: String,
        val inSecureHardware: Boolean,
        val strongBox: Boolean,
    )

    /** Creates the key on first use and returns its status. */
    fun ensureKey(): KeyStatus {
        if (!keyStore.containsAlias(ALIAS)) {
            generate(strongBox = true)
        }
        return status()
    }

    private fun generate(strongBox: Boolean) {
        val gen = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, STORE)
        try {
            gen.initialize(spec(strongBox))
            gen.generateKeyPair()
        } catch (e: Exception) {
            if (strongBox) {
                // No StrongBox on this device — fall back to the TEE.
                gen.initialize(spec(false))
                gen.generateKeyPair()
            } else {
                throw e
            }
        }
    }

    private fun spec(strongBox: Boolean): KeyGenParameterSpec {
        val b = KeyGenParameterSpec.Builder(
            ALIAS,
            KeyProperties.PURPOSE_SIGN or KeyProperties.PURPOSE_VERIFY,
        )
            .setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1"))
            .setDigests(KeyProperties.DIGEST_SHA256)
        if (strongBox && Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            b.setIsStrongBoxBacked(true)
        }
        return b.build()
    }

    private fun privateEntry(): KeyStore.PrivateKeyEntry =
        keyStore.getEntry(ALIAS, null) as KeyStore.PrivateKeyEntry

    /** Reports where the key lives and a short public-key fingerprint. */
    fun status(): KeyStatus {
        val entry = privateEntry()
        val encoded = entry.certificate.publicKey.encoded // X.509 SubjectPublicKeyInfo
        val fingerprint = MessageDigest.getInstance("SHA-256").digest(encoded)
            .take(8)
            .joinToString(":") { "%02X".format(it) }
        val info = KeyFactory.getInstance(entry.privateKey.algorithm, STORE)
            .getKeySpec(entry.privateKey, KeyInfo::class.java) as KeyInfo
        val (secure, sb) = securityLevel(info)
        return KeyStatus(
            publicKeyB64 = Base64.encodeToString(encoded, Base64.NO_WRAP),
            fingerprint = fingerprint,
            inSecureHardware = secure,
            strongBox = sb,
        )
    }

    private fun securityLevel(info: KeyInfo): Pair<Boolean, Boolean> {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            val level = info.securityLevel
            val secure = level == KeyProperties.SECURITY_LEVEL_TRUSTED_ENVIRONMENT ||
                level == KeyProperties.SECURITY_LEVEL_STRONGBOX
            val sb = level == KeyProperties.SECURITY_LEVEL_STRONGBOX
            return secure to sb
        }
        @Suppress("DEPRECATION")
        return info.isInsideSecureHardware to false
    }

    /** The exact string that is signed, so a server can reconstruct it byte-for-byte. */
    fun canonical(target: String, nonce: String): String =
        "exactchange.approve\u001F$target\u001F$nonce"

    /** Signs the approval with the device key and returns a base64 token. */
    fun approve(target: String, nonce: String): String {
        val sig = Signature.getInstance(SIG_ALG)
        sig.initSign(privateEntry().privateKey)
        sig.update(canonical(target, nonce).toByteArray())
        return Base64.encodeToString(sig.sign(), Base64.NO_WRAP)
    }

    /** Verifies a token against this device's public key — what the server does. */
    fun verify(target: String, nonce: String, tokenB64: String): Boolean = try {
        val sig = Signature.getInstance(SIG_ALG)
        sig.initVerify(privateEntry().certificate.publicKey)
        sig.update(canonical(target, nonce).toByteArray())
        sig.verify(Base64.decode(tokenB64, Base64.NO_WRAP))
    } catch (e: Exception) {
        false
    }
}
