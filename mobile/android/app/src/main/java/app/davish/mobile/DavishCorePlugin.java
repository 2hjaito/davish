package app.davish.mobile;

import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Build;
import androidx.core.content.FileProvider;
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
        share(getActivity().getIntent());
        shortcut(getActivity().getIntent());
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

    /** The longest shared text passed on; a command line is far shorter. */
    private static final int MAX_SHARED = 4096;

    @Override
    protected void handleOnNewIntent(Intent intent) {
        share(intent);
        shortcut(intent);
    }

    /** The launcher's "Terminal" shortcut (res/xml/shortcuts.xml). */
    private void shortcut(Intent intent) {
        if (intent == null || !"app.davish.mobile.OPEN_TERMINAL".equals(intent.getAction())) {
            return;
        }
        JSObject ev = new JSObject();
        ev.put("app", "terminal");
        notifyListeners("open", ev, true);
        intent.setAction(Intent.ACTION_MAIN);
    }

    /**
     * Passes text shared from another app to the webview, which types it
     * at a Terminal prompt without running it. Kept until the webview
     * listens, for a share that started the app.
     */
    private void share(Intent intent) {
        if (intent == null || !Intent.ACTION_SEND.equals(intent.getAction()) || !"text/plain".equals(intent.getType())) {
            return;
        }
        CharSequence text = intent.getCharSequenceExtra(Intent.EXTRA_TEXT);
        if (text == null || text.length() == 0 || text.length() > MAX_SHARED) {
            return;
        }
        JSObject ev = new JSObject();
        ev.put("text", text.toString());
        notifyListeners("share", ev, true);
        // Handled once: a later restart of the activity must not share it again.
        intent.setAction(Intent.ACTION_MAIN);
    }

    /**
     * Offers a file Files downloaded to the share sheet, to save it to the
     * phone's Files or another app. Only files in Davish's download folder.
     */
    @PluginMethod
    public void shareFile(PluginCall call) {
        File dir = new File(getContext().getFilesDir(), "davish/Downloads");
        File file = new File(call.getString("path", ""));
        try {
            String inside = dir.getCanonicalPath() + File.separator;
            if (!file.getCanonicalPath().startsWith(inside) || !file.isFile()) {
                call.reject("not a downloaded file");
                return;
            }
        } catch (java.io.IOException e) {
            call.reject("not a downloaded file");
            return;
        }
        Uri uri = FileProvider.getUriForFile(getContext(), getContext().getPackageName() + ".fileprovider", file);
        String type = getContext().getContentResolver().getType(uri);
        Intent send = new Intent(Intent.ACTION_SEND)
            .setType(type != null ? type : "application/octet-stream")
            .putExtra(Intent.EXTRA_STREAM, uri)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        getActivity().startActivity(Intent.createChooser(send, file.getName()));
        call.resolve();
    }

    /**
     * Offers text to the share sheet (the sync Emergency Kit, a server's
     * status): nothing is written to the phone's storage on the way.
     */
    @PluginMethod
    public void shareText(PluginCall call) {
        String text = call.getString("text", "");
        if (text.isEmpty() || text.length() > 16384) {
            call.reject("no text");
            return;
        }
        Intent send = new Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text);
        String title = call.getString("title", "");
        if (!title.isEmpty()) send.putExtra(Intent.EXTRA_SUBJECT, title);
        getActivity().startActivity(Intent.createChooser(send, title.isEmpty() ? null : title));
        call.resolve();
    }

    /**
     * Offers a server's status picture (frontend/src/mobile/statusImage.ts)
     * to the share sheet. It is written to one file in the app's cache,
     * replaced by the next one; the file provider shares only that folder.
     */
    @PluginMethod
    public void shareImage(PluginCall call) {
        byte[] png;
        try {
            png = android.util.Base64.decode(call.getString("png", ""), android.util.Base64.DEFAULT);
        } catch (IllegalArgumentException e) {
            call.reject("not a picture");
            return;
        }
        if (png.length < 8 || png.length > 8 * 1024 * 1024 || png[1] != 'P' || png[2] != 'N' || png[3] != 'G') {
            call.reject("not a picture");
            return;
        }
        File dir = new File(getContext().getFilesDir(), "davish/cache/share");
        File file = new File(dir, "status.png");
        try {
            if (!dir.isDirectory() && !dir.mkdirs()) throw new java.io.IOException("no folder");
            try (java.io.FileOutputStream out = new java.io.FileOutputStream(file)) {
                out.write(png);
            }
        } catch (java.io.IOException e) {
            call.reject("cannot write the picture");
            return;
        }
        Uri uri = FileProvider.getUriForFile(getContext(), getContext().getPackageName() + ".fileprovider", file);
        Intent send = new Intent(Intent.ACTION_SEND)
            .setType("image/png")
            .putExtra(Intent.EXTRA_STREAM, uri)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        getActivity().startActivity(Intent.createChooser(send, null));
        call.resolve();
    }

    private static final String ALERTS = "alerts";

    /**
     * Asks for the fingerprint (or face) before a destructive action, when
     * Settings → Security says so (frontend/src/mobile/guard.ts). Resolves
     * ok false when the person cancels; a phone without one set up passes.
     */
    @PluginMethod
    public void confirmBiometric(PluginCall call) {
        String reason = call.getString("reason", "");
        calls.execute(() -> {
            Fingerprint f = new Fingerprint(this);
            JSObject out = new JSObject();
            if (!f.available()) {
                out.put("ok", true);
                call.resolve(out);
                return;
            }
            try {
                f.authenticate(reason);
                out.put("ok", true);
            } catch (Exception e) {
                out.put("ok", false);
            }
            call.resolve(out);
        });
    }

    /** Asks for permission to notify, once, where Android asks (13 and later). */
    @PluginMethod
    public void askNotify(PluginCall call) {
        if (Build.VERSION.SDK_INT >= 33
            && getContext().checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            getActivity().requestPermissions(new String[] { android.Manifest.permission.POST_NOTIFICATIONS }, 7);
        }
        call.resolve();
    }

    /**
     * Shows an alert that arrived while Davish was in the background
     * (frontend/src/mobile/alertPush.ts). A tap opens Davish. Private on
     * the lock screen: the frontend sends a plain line while the app lock
     * is on, and the phone hides the text of a private notification.
     */
    @PluginMethod
    public void notify(PluginCall call) {
        android.app.NotificationManager nm = getContext().getSystemService(android.app.NotificationManager.class);
        if (nm == null) {
            call.reject("no notifications");
            return;
        }
        if (Build.VERSION.SDK_INT >= 26 && nm.getNotificationChannel(ALERTS) == null) {
            nm.createNotificationChannel(
                new android.app.NotificationChannel(ALERTS, getContext().getString(R.string.alerts_channel), android.app.NotificationManager.IMPORTANCE_HIGH)
            );
        }
        Intent open = new Intent(getContext(), MainActivity.class).setFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP);
        android.app.PendingIntent tap = android.app.PendingIntent.getActivity(
            getContext(), 0, open, android.app.PendingIntent.FLAG_IMMUTABLE | android.app.PendingIntent.FLAG_UPDATE_CURRENT);
        android.app.Notification.Builder b = Build.VERSION.SDK_INT >= 26
            ? new android.app.Notification.Builder(getContext(), ALERTS)
            : new android.app.Notification.Builder(getContext());
        b.setSmallIcon(R.drawable.ic_stat_davish)
            .setContentTitle(call.getString("title", "Davish"))
            .setContentText(call.getString("body", ""))
            .setStyle(new android.app.Notification.BigTextStyle().bigText(call.getString("body", "")))
            .setContentIntent(tap)
            .setAutoCancel(true)
            .setVisibility(android.app.Notification.VISIBILITY_PRIVATE);
        try {
            nm.notify(call.getInt("tag", 1), b.build());
        } catch (SecurityException e) {
            call.reject("not allowed");
            return;
        }
        call.resolve();
    }

    /** The home-screen widget's rows, as JSON (DavishWidget). */
    @PluginMethod
    public void widget(PluginCall call) {
        String rows = call.getString("rows", "[]");
        if (rows.length() > 8192) {
            call.reject("too long");
            return;
        }
        DavishWidget.save(getContext(), rows);
        call.resolve();
    }

    /** A short buzz for a confirmed destructive action. */
    @PluginMethod
    public void haptic(PluginCall call) {
        getActivity().runOnUiThread(() -> {
            int kind = Build.VERSION.SDK_INT >= 30 ? android.view.HapticFeedbackConstants.CONFIRM : android.view.HapticFeedbackConstants.LONG_PRESS;
            getBridge().getWebView().performHapticFeedback(kind);
            call.resolve();
        });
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

    /**
     * Opens Android's installer on the update the core downloaded and
     * checked against the signed checksum list (internal/update). Only that
     * one file is accepted; Android then asks the person, and refuses an
     * APK not signed with this app's key.
     */
    @PluginMethod
    public void installApk(PluginCall call) {
        File apk = new File(getContext().getFilesDir(), "davish/cache/update/Davish.apk");
        String asked = call.getString("path", "");
        try {
            if (!apk.getCanonicalPath().equals(new File(asked).getCanonicalPath()) || !apk.isFile()) {
                call.reject("not the downloaded update");
                return;
            }
        } catch (java.io.IOException e) {
            call.reject("not the downloaded update");
            return;
        }
        Uri uri = FileProvider.getUriForFile(getContext(), getContext().getPackageName() + ".fileprovider", apk);
        Intent install = new Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, "application/vnd.android.package-archive")
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
        try {
            getActivity().startActivity(install);
            call.resolve();
        } catch (ActivityNotFoundException e) {
            call.reject("no installer");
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
