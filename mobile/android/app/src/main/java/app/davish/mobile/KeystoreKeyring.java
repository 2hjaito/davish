package app.davish.mobile;

import android.content.Context;
import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import app.davish.mobilecore.Keyring;
import app.davish.mobilecore.Mobilecore;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

/**
 * The core's keychain on Android. Each secret is sealed with AES-256-GCM
 * under a key that lives in the Android Keystore and never leaves it; only
 * the sealed bytes are stored, in the app's private preferences. The entry's
 * name is the GCM associated data, so a sealed secret cannot be moved to
 * another entry.
 */
final class KeystoreKeyring implements Keyring {

    private static final String KEYSTORE = "AndroidKeyStore";
    private static final String ALIAS = "davish-keyring";
    private static final String PREFS = "davish-keyring";
    private static final int IV_BYTES = 12;
    private static final int TAG_BITS = 128;

    private final SharedPreferences prefs;

    KeystoreKeyring(Context ctx) {
        prefs = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    @Override
    public synchronized void set(String service, String user, String secret) throws Exception {
        byte[] name = name(service, user);
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.ENCRYPT_MODE, key());
        c.updateAAD(name);
        byte[] sealed = c.doFinal(secret.getBytes(StandardCharsets.UTF_8));
        byte[] iv = c.getIV();
        byte[] out = ByteBuffer.allocate(iv.length + sealed.length).put(iv).put(sealed).array();
        if (!prefs.edit().putString(entry(name), Base64.encodeToString(out, Base64.NO_WRAP)).commit()) {
            throw new Exception("keyring: could not save");
        }
    }

    @Override
    public synchronized String get(String service, String user) throws Exception {
        byte[] name = name(service, user);
        String stored = prefs.getString(entry(name), null);
        if (stored == null) {
            throw new Exception(Mobilecore.KeyringNotFound);
        }
        byte[] in = Base64.decode(stored, Base64.NO_WRAP);
        if (in.length <= IV_BYTES) {
            throw new Exception("keyring: damaged entry");
        }
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.DECRYPT_MODE, key(), new GCMParameterSpec(TAG_BITS, in, 0, IV_BYTES));
        c.updateAAD(name);
        return new String(c.doFinal(in, IV_BYTES, in.length - IV_BYTES), StandardCharsets.UTF_8);
    }

    @Override
    public synchronized void delete(String service, String user) throws Exception {
        String e = entry(name(service, user));
        if (!prefs.contains(e)) {
            throw new Exception(Mobilecore.KeyringNotFound);
        }
        if (!prefs.edit().remove(e).commit()) {
            throw new Exception("keyring: could not delete");
        }
    }

    private static byte[] name(String service, String user) {
        return (service + "\u0000" + user).getBytes(StandardCharsets.UTF_8);
    }

    /** The preference key: the entry's name, which may hold any character. */
    private static String entry(byte[] name) {
        return Base64.encodeToString(name, Base64.NO_WRAP | Base64.URL_SAFE);
    }

    private static SecretKey key() throws Exception {
        KeyStore ks = KeyStore.getInstance(KEYSTORE);
        ks.load(null);
        KeyStore.Entry e = ks.getEntry(ALIAS, null);
        if (e instanceof KeyStore.SecretKeyEntry) {
            return ((KeyStore.SecretKeyEntry) e).getSecretKey();
        }
        KeyGenerator gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE);
        gen.init(
            new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build()
        );
        return gen.generateKey();
    }
}
