package app.davish.mobile;

import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Build;
import android.util.Log;
import androidx.activity.OnBackPressedCallback;
import app.davish.mobilecore.Events;
import app.davish.mobilecore.Mobilecore;
import com.getcapacitor.JSObject;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;
import java.io.File;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * The Go core (cmd/mobilecore, ADR 0050) for the webview: "call" runs one
 * of the desktop bindings by name, and the core's events arrive as "event"
 * listeners with the payload as JSON. lib/api/mobile/bridge.ts is the other
 * side.
 */
@CapacitorPlugin(name = "DavishCore")
public class DavishCorePlugin extends Plugin implements Events {

    private static final String TAG = "DavishCore";

    // A binding can wait seconds on a server (connect, a sudo command), so
    // each call runs on its own thread instead of the plugin's one queue.
    private final ExecutorService calls = Executors.newCachedThreadPool();

    @Override
    public void load() {
        File data = new File(getContext().getFilesDir(), "davish");
        try {
            Mobilecore.start(data.getAbsolutePath(), version(), Build.MANUFACTURER + " " + Build.MODEL, new KeystoreKeyring(getContext()), new Fingerprint(this), this);
        } catch (Exception e) {
            // Calls then answer "core not started" with the reason logged.
            Log.e(TAG, "core did not start: " + e.getMessage());
        }
        // The webview decides what Back does (close the drawer, go to the
        // home screen); when there is nothing left, it calls background.
        getActivity().runOnUiThread(() ->
            getActivity()
                .getOnBackPressedDispatcher()
                .addCallback(
                    getActivity(),
                    new OnBackPressedCallback(true) {
                        @Override
                        public void handleOnBackPressed() {
                            notifyListeners("back", new JSObject());
                        }
                    }
                )
        );
    }

    /** Leaves the app the way Home does: it keeps running behind. */
    @PluginMethod
    public void background(PluginCall call) {
        getActivity().runOnUiThread(() -> getActivity().moveTaskToBack(true));
        call.resolve();
    }

    /**
     * Opens an https link in the phone's browser: the davish.app sign-in
     * page, a release note. Anything else is refused, so a page in the
     * webview cannot start another app through a crafted scheme.
     */
    @PluginMethod
    public void openUrl(PluginCall call) {
        String url = call.getString("url", "");
        Uri uri = Uri.parse(url);
        if (!"https".equals(uri.getScheme()) || uri.getHost() == null || uri.getHost().isEmpty()) {
            call.reject("not an https link");
            return;
        }
        Intent view = new Intent(Intent.ACTION_VIEW, uri).addCategory(Intent.CATEGORY_BROWSABLE);
        try {
            getActivity().startActivity(view);
            call.resolve();
        } catch (ActivityNotFoundException e) {
            call.reject("no browser");
        }
    }

    @PluginMethod
    public void call(PluginCall call) {
        String method = call.getString("method");
        String args = call.getString("args", "[]");
        if (method == null) {
            call.reject("{\"code\":\"INVALID_INPUT\",\"message\":\"no method\"}");
            return;
        }
        calls.execute(() -> {
            try {
                JSObject out = new JSObject();
                out.put("result", Mobilecore.call(method, args));
                call.resolve(out);
            } catch (Exception e) {
                // The message is the {code,message} JSON lib/api reads.
                call.reject(e.getMessage());
            }
        });
    }

    /** Called by the core from its own threads. */
    @Override
    public void emit(String name, String payloadJSON) {
        JSObject ev = new JSObject();
        ev.put("name", name);
        ev.put("payload", payloadJSON);
        notifyListeners("event", ev);
    }

    @Override
    protected void handleOnDestroy() {
        Mobilecore.stop();
        calls.shutdown();
    }

    private String version() {
        try {
            String v = getContext().getPackageManager().getPackageInfo(getContext().getPackageName(), 0).versionName;
            return v != null ? v : "dev";
        } catch (PackageManager.NameNotFoundException e) {
            return "dev";
        }
    }
}
