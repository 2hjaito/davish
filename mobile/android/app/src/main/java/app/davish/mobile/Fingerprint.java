package app.davish.mobile;

import android.app.Activity;
import androidx.biometric.BiometricManager;
import androidx.biometric.BiometricPrompt;
import androidx.core.content.ContextCompat;
import androidx.fragment.app.FragmentActivity;
import app.davish.mobilecore.Biometric;
import com.getcapacitor.Plugin;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.atomic.AtomicReference;

/**
 * The app lock's biometric unlock on Android: the system's fingerprint or
 * face sheet (BiometricPrompt, strong biometrics only). The core calls it
 * from a binding's thread and waits for the person's answer.
 */
final class Fingerprint implements Biometric {

    private static final int STRONG = BiometricManager.Authenticators.BIOMETRIC_STRONG;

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
        Activity a = plugin.getActivity();
        if (!(a instanceof FragmentActivity)) {
            throw new Exception("no window to ask in");
        }
        FragmentActivity activity = (FragmentActivity) a;
        CountDownLatch done = new CountDownLatch(1);
        AtomicReference<String> failure = new AtomicReference<>();
        activity.runOnUiThread(() -> {
            BiometricPrompt prompt = new BiometricPrompt(
                activity,
                ContextCompat.getMainExecutor(activity),
                new BiometricPrompt.AuthenticationCallback() {
                    @Override
                    public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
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
            prompt.authenticate(
                new BiometricPrompt.PromptInfo.Builder()
                    .setTitle("Davish")
                    .setSubtitle(reason)
                    .setNegativeButtonText(activity.getString(android.R.string.cancel))
                    .setAllowedAuthenticators(STRONG)
                    .build()
            );
        });
        done.await();
        if (failure.get() != null) {
            throw new Exception(failure.get());
        }
    }
}
