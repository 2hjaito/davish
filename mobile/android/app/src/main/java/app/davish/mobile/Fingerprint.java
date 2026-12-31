package app.davish.mobile;

import android.app.Activity;
import android.content.Context;
import android.content.SharedPreferences;
import android.os.Build;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyPermanentlyInvalidatedException;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import androidx.biometric.BiometricManager;
import androidx.biometric.BiometricPrompt;
import androidx.core.content.ContextCompat;
import androidx.fragment.app.FragmentActivity;
import app.davish.mobilecore.Biometric;
import app.davish.mobilecore.Mobilecore;
import com.getcapacitor.Plugin;
import java.nio.charset.StandardCharsets;
import java.security.KeyFactory;
import java.security.KeyPairGenerator;
import java.security.KeyStore;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.spec.MGF1ParameterSpec;
import java.security.spec.X509EncodedKeySpec;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.atomic.AtomicReference;
import javax.crypto.Cipher;
import javax.crypto.spec.OAEPParameterSpec;
import javax.crypto.spec.PSource;

/**
 * The app lock's biometric unlock on Android: the system's fingerprint or
 * face sheet (BiometricPrompt, strong biometrics only). The core calls it
 * from a binding's thread and waits for the person's answer.
 *
 * It also keeps the lock's data key so the sheet opens the lock after the
 * system closed the app (ADR 0055): the key is encrypted to an RSA key pair
 * in the Android Keystore whose private half only decrypts inside a passed
 * BiometricPrompt, and is dropped when a finger or face is enrolled. Only
 * the encrypted bytes are stored, in the app's private preferences.
 */
final class Fingerprint implements Biometric {

    private static final int STRONG = BiometricManager.Authenticators.BIOMETRIC_STRONG;
    private static final String KEYSTORE = "AndroidKeyStore";
    private static final String ALIAS = "davish-lock-biometric";
    private static final String PREFS = "davish-lock-biometric";
    private static final String SEALED = "data-key";
    private static final String OAEP = "RSA/ECB/OAEPWithSHA-256AndMGF1Padding";
    // The Keystore's OAEP takes SHA-1 for MGF1 on every release.
    private static final OAEPParameterSpec SPEC = new OAEPParameterSpec(
        "SHA-256", "MGF1", MGF1ParameterSpec.SHA1, PSource.PSpecified.DEFAULT);

    private final Plugin plugin;

    Fingerprint(Plugin plugin) {
        this.plugin = plugin;
    }

    @Override
    public boolean available() {
        return BiometricManager.from(plugin.getContext()).canAuthenticate(STRONG) == BiometricManager.BIOMETRIC_SUCCESS;
    }

    @Override
    public void authenticate(String reason) throws Exception {
        prompt(reason, null);
    }

    @Override
    public synchronized boolean hasKey() {
        try {
            return prefs().contains(SEALED) && keyStore().containsAlias(ALIAS);
        } catch (Exception e) {
            return false;
        }
    }

    @Override
    public synchronized void saveKey(String keyBase64) throws Exception {
        deleteKey();
        KeyPairGenerator gen = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_RSA, KEYSTORE);
        KeyGenParameterSpec.Builder spec = new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_DECRYPT)
            .setKeySize(2048)
            .setDigests(KeyProperties.DIGEST_SHA256, KeyProperties.DIGEST_SHA1)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_RSA_OAEP)
            .setUserAuthenticationRequired(true)
            .setInvalidatedByBiometricEnrollment(true);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            spec.setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG);
        }
        gen.initialize(spec.build());
        gen.generateKeyPair();
        // The public half encrypts outside the Keystore: no sheet to save.
        PublicKey stored = keyStore().getCertificate(ALIAS).getPublicKey();
        PublicKey pub = KeyFactory.getInstance(stored.getAlgorithm()).generatePublic(new X509EncodedKeySpec(stored.getEncoded()));
        Cipher c = Cipher.getInstance(OAEP);
        c.init(Cipher.ENCRYPT_MODE, pub, SPEC);
        byte[] sealed = c.doFinal(keyBase64.getBytes(StandardCharsets.UTF_8));
        if (!prefs().edit().putString(SEALED, Base64.encodeToString(sealed, Base64.NO_WRAP)).commit()) {
            throw new Exception("vault: could not save");
        }
    }

    @Override
    public String loadKey(String reason) throws Exception {
        byte[] sealed;
        Cipher c;
        synchronized (this) {
            String stored = prefs().getString(SEALED, null);
            KeyStore ks = keyStore();
            if (stored == null || !ks.containsAlias(ALIAS)) {
                throw new Exception(Mobilecore.VaultKeyGone);
            }
            sealed = Base64.decode(stored, Base64.NO_WRAP);
            c = Cipher.getInstance(OAEP);
            try {
                c.init(Cipher.DECRYPT_MODE, (PrivateKey) ks.getKey(ALIAS, null), SPEC);
            } catch (KeyPermanentlyInvalidatedException e) {
                deleteKey();
                throw new Exception(Mobilecore.VaultKeyGone);
            }
        }
        Cipher passed = prompt(reason, new BiometricPrompt.CryptoObject(c));
        return new String(passed.doFinal(sealed), StandardCharsets.UTF_8);
    }

    @Override
    public synchronized void deleteKey() throws Exception {
        prefs().edit().remove(SEALED).commit();
        KeyStore ks = keyStore();
        if (ks.containsAlias(ALIAS)) {
            ks.deleteEntry(ALIAS);
        }
    }

    /** Shows the sheet and waits; returns crypto's cipher once it passed. */
    private Cipher prompt(String reason, BiometricPrompt.CryptoObject crypto) throws Exception {
        Activity a = plugin.getActivity();
        if (!(a instanceof FragmentActivity)) {
            throw new Exception("no window to ask in");
        }
        FragmentActivity activity = (FragmentActivity) a;
        CountDownLatch done = new CountDownLatch(1);
        AtomicReference<String> failure = new AtomicReference<>();
        AtomicReference<Cipher> cipher = new AtomicReference<>();
        activity.runOnUiThread(() -> {
            BiometricPrompt prompt = new BiometricPrompt(
                activity,
                ContextCompat.getMainExecutor(activity),
                new BiometricPrompt.AuthenticationCallback() {
                    @Override
                    public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
                        BiometricPrompt.CryptoObject got = result.getCryptoObject();
                        if (got != null) {
                            cipher.set(got.getCipher());
                        }
                        done.countDown();
                    }

                    @Override
                    public void onAuthenticationError(int code, CharSequence msg) {
                        failure.set(msg.toString());
                        done.countDown();
                    }
                    // onAuthenticationFailed is one bad finger; the sheet stays.
                }
            );
            BiometricPrompt.PromptInfo info = new BiometricPrompt.PromptInfo.Builder()
                .setTitle("Davish")
                .setSubtitle(reason)
                .setNegativeButtonText(activity.getString(android.R.string.cancel))
                .setAllowedAuthenticators(STRONG)
                .build();
            if (crypto == null) {
                prompt.authenticate(info);
            } else {
                prompt.authenticate(info, crypto);
            }
        });
        done.await();
        if (failure.get() != null) {
            throw new Exception(failure.get());
        }
        if (crypto != null && cipher.get() == null) {
            throw new Exception("biometric passed without its key");
        }
        return cipher.get();
    }

    private SharedPreferences prefs() {
        return plugin.getContext().getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    private static KeyStore keyStore() throws Exception {
        KeyStore ks = KeyStore.getInstance(KEYSTORE);
        ks.load(null);
        return ks;
    }
}
