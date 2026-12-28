package app.davish.mobile;

import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.ConnectivityManager;
import android.net.Network;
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
import com.getcapacitor.annotation.ActivityCallback;
import com.getcapacitor.annotation.CapacitorPlugin;
import androidx.activity.result.ActivityResult;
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

    /**
     * Android's webview keeps navigator.onLine true unless the app says
     * otherwise; the home screen reads it to tell "no network" from a
     * server that is not connected.
     */
    private void watchNetwork() {
        ConnectivityManager cm = getContext().getSystemService(ConnectivityManager.class);
        if (cm == null) return;
        setOnline(cm.getActiveNetwork() != null);
        cm.registerDefaultNetworkCallback(
            new ConnectivityManager.NetworkCallback() {
                @Override
                public void onAvailable(Network network) {
                    setOnline(true);
                    // A new default network (Wi-Fi to mobile data, say):
                    // connections made over the old one are likely dead.
                    notifyListeners("network", new JSObject());
                }

                @Override
                public void onLost(Network network) {
                    setOnline(false);
                }
            }
        );
    }

    private void setOnline(boolean on) {
        getActivity().runOnUiThread(() -> getBridge().getWebView().setNetworkAvailable(on));
    }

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
        link(getActivity().getIntent());
        shortcut(getActivity().getIntent());
        openAlert(getActivity().getIntent());
        watchNetwork();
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
        link(intent);
        shortcut(intent);
        openAlert(intent);
    }

    /**
     * A tapped alert notification: the webview opens its server and what
     * the alert points at (a service's log, the disk). Kept until the
     * webview listens, for a tap that started the app.
     */
    private void openAlert(Intent intent) {
        if (intent == null || !OPEN_ALERT.equals(intent.getAction())) return;
        JSObject ev = new JSObject();
        ev.put("id", intent.getStringExtra("alertID"));
        ev.put("serverID", intent.getStringExtra("serverID"));
        notifyListeners("openAlert", ev, true);
        intent.setAction(Intent.ACTION_MAIN);
    }

    private static final String OPEN_ALERT = "app.davish.mobile.OPEN_ALERT";

    /** The longest davish:// link passed on (lib/deeplink.ts reads it). */
    private static final int MAX_LINK = 12 * 1024;

    /**
     * A davish:// link opened in another app or the browser: the webview
     * opens the Access app with it filled in. Kept until the webview
     * listens, for a link that started the app.
     */
    private void link(Intent intent) {
        if (intent == null || !Intent.ACTION_VIEW.equals(intent.getAction())) return;
        Uri data = intent.getData();
        if (data == null || !"davish".equalsIgnoreCase(data.getScheme())) return;
        String url = data.toString();
        if (url.length() > MAX_LINK) return;
        JSObject ev = new JSObject();
        ev.put("url", url);
        notifyListeners("link", ev, true);
        // Handled once: a later restart of the activity must not open it again.
        intent.setAction(Intent.ACTION_MAIN);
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
        if (intent == null) return;
        String action = intent.getAction();
        if (!Intent.ACTION_SEND.equals(action) && !Intent.ACTION_SEND_MULTIPLE.equals(action)) return;
        // Files shared to Davish go to a server through Files (shareFiles).
        java.util.List<Uri> streams = new java.util.ArrayList<>();
        if (Intent.ACTION_SEND_MULTIPLE.equals(action)) {
            java.util.ArrayList<Uri> list = intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM);
            if (list != null) streams.addAll(list);
        } else {
            Uri one = intent.getParcelableExtra(Intent.EXTRA_STREAM);
            if (one != null) streams.add(one);
        }
        if (!streams.isEmpty()) {
            intent.setAction(Intent.ACTION_MAIN);
            calls.execute(() -> {
                JSObject ev = new JSObject();
                ev.put("paths", copyToUpload(streams));
                notifyListeners("shareFiles", ev, true);
            });
            return;
        }
        if (!"text/plain".equals(intent.getType())) return;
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
    /** The clipboard's text: the webview may not read it itself. */
    @PluginMethod
    public void clipboardRead(PluginCall call) {
        getActivity().runOnUiThread(() -> {
            String text = "";
            android.content.ClipboardManager cm = getContext().getSystemService(android.content.ClipboardManager.class);
            if (cm != null && cm.hasPrimaryClip()) {
                android.content.ClipData clip = cm.getPrimaryClip();
                if (clip != null && clip.getItemCount() > 0) {
                    CharSequence cs = clip.getItemAt(0).coerceToText(getContext());
                    if (cs != null) text = cs.toString();
                }
            }
            JSObject r = new JSObject();
            r.put("text", text);
            call.resolve(r);
        });
    }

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
    /** Shows a notification: the alert channel, private, a tap opens Davish. */
    private void showNotification(int tag, String title, String body, String alertID, String serverID) {
        android.app.NotificationManager nm = getContext().getSystemService(android.app.NotificationManager.class);
        if (nm == null) return;
        if (Build.VERSION.SDK_INT >= 26 && nm.getNotificationChannel(ALERTS) == null) {
            nm.createNotificationChannel(
                new android.app.NotificationChannel(ALERTS, getContext().getString(R.string.alerts_channel), android.app.NotificationManager.IMPORTANCE_HIGH)
            );
        }
        Intent open = new Intent(getContext(), MainActivity.class)
            .setFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
            .setAction(OPEN_ALERT)
            .putExtra("alertID", alertID)
            .putExtra("serverID", serverID);
        // One request code per alert, so each keeps its own extras.
        android.app.PendingIntent tap = android.app.PendingIntent.getActivity(
            getContext(), tag, open, android.app.PendingIntent.FLAG_IMMUTABLE | android.app.PendingIntent.FLAG_UPDATE_CURRENT);
        android.app.Notification.Builder b = Build.VERSION.SDK_INT >= 26
            ? new android.app.Notification.Builder(getContext(), ALERTS)
            : new android.app.Notification.Builder(getContext());
        b.setSmallIcon(R.drawable.ic_stat_davish)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(new android.app.Notification.BigTextStyle().bigText(body))
            .setContentIntent(tap)
            .setAutoCancel(true)
            .setVisibility(android.app.Notification.VISIBILITY_PRIVATE);
        try {
            nm.notify(tag, b.build());
        } catch (SecurityException ignored) {
            // notifications not allowed: nothing to show
        }
    }

    /**
     * Picks files to upload with the phone's own chooser (Files on the
     * server, ADR 0050), and copies them as streams into one folder in the
     * app's cache, emptied first, so the core uploads them as it uploads a
     * computer's files. Resolves the copies' paths; none when cancelled.
     */
    @PluginMethod
    public void pickFiles(PluginCall call) {
        Intent pick = new Intent(Intent.ACTION_OPEN_DOCUMENT)
            .addCategory(Intent.CATEGORY_OPENABLE)
            .setType("*/*")
            .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
        startActivityForResult(call, pick, "pickedFiles");
    }

    @ActivityCallback
    private void pickedFiles(PluginCall call, ActivityResult result) {
        Intent data = result.getData();
        java.util.List<Uri> uris = new java.util.ArrayList<>();
        if (result.getResultCode() == android.app.Activity.RESULT_OK && data != null) {
            if (data.getClipData() != null) {
                for (int i = 0; i < data.getClipData().getItemCount(); i++) uris.add(data.getClipData().getItemAt(i).getUri());
            } else if (data.getData() != null) {
                uris.add(data.getData());
            }
        }
        calls.execute(() -> {
            JSObject res = new JSObject();
            res.put("paths", copyToUpload(uris));
            call.resolve(res);
        });
    }

    /**
     * Copies files the phone handed over (picked, or shared from another
     * app) as streams into one folder of the app's cache, emptied first, one
     * subfolder each so two of the same name both go; their paths.
     */
    private com.getcapacitor.JSArray copyToUpload(java.util.List<Uri> uris) {
        File dir = new File(getContext().getFilesDir(), "davish/cache/upload");
        deleteTree(dir);
        com.getcapacitor.JSArray paths = new com.getcapacitor.JSArray();
        int n = 0;
        for (Uri uri : uris) {
            File into = new File(dir, String.valueOf(n++));
            File out = new File(into, displayName(uri));
            try {
                if (!into.mkdirs()) throw new java.io.IOException("no folder");
                try (java.io.InputStream in = getContext().getContentResolver().openInputStream(uri);
                     java.io.OutputStream o = new java.io.FileOutputStream(out)) {
                    if (in == null) throw new java.io.IOException("cannot read");
                    byte[] buf = new byte[64 * 1024];
                    for (int r; (r = in.read(buf)) > 0; ) o.write(buf, 0, r);
                }
                // 0644, as a file the person made would be: the upload keeps
                // the mode, and the app's own folder stays closed to others.
                //noinspection ResultOfMethodCallIgnored
                out.setReadable(true, false);
                paths.put(out.getAbsolutePath());
            } catch (java.io.IOException | SecurityException e) {
                Log.w(TAG, "a file could not be read");
            }
        }
        return paths;
    }

    /** The file's name as the chooser shows it, safe as one path element. */
    private String displayName(Uri uri) {
        String name = null;
        try (android.database.Cursor c = getContext().getContentResolver().query(uri, new String[] { android.provider.OpenableColumns.DISPLAY_NAME }, null, null, null)) {
            if (c != null && c.moveToFirst()) name = c.getString(0);
        } catch (RuntimeException ignored) {
            // no name: a plain one below
        }
        if (name == null || name.isEmpty()) name = "file";
        name = name.replace('/', '_').replace('\\', '_');
        if (name.equals(".") || name.equals("..")) name = "file";
        return name;
    }

    private static void deleteTree(File f) {
        File[] kids = f.listFiles();
        if (kids != null) for (File k : kids) deleteTree(k);
        //noinspection ResultOfMethodCallIgnored
        f.delete();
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

    /** Whether Davish is on screen; alerts become notifications only when not. */
    private volatile boolean onScreen = true;
    /** The alert text in the UI's language, and whether the app lock is on. */
    private volatile String alertBody = "";
    /** The words for a Davish Access notification (ADR 0051), set like alertBody. */
    private volatile String accessBody = "";
    private volatile boolean alertLocked = false;
    private final java.util.Set<String> alerted = java.util.Collections.synchronizedSet(new java.util.HashSet<>());

    /** Settings → Alerts → Watch in the background (WatchService). */
    private volatile boolean watch = false;

    @Override
    protected void handleOnPause() {
        onScreen = false;
        if (watch) {
            Intent svc = new Intent(getContext(), WatchService.class);
            try {
                if (Build.VERSION.SDK_INT >= 26) getContext().startForegroundService(svc);
                else getContext().startService(svc);
            } catch (RuntimeException e) {
                Log.w(TAG, "background watch did not start");
            }
        }
    }

    @Override
    protected void handleOnResume() {
        onScreen = true;
        getContext().stopService(new Intent(getContext(), WatchService.class));
    }

    /**
     * The words for alert notifications, set by the webview while it runs
     * (frontend/src/mobile/MobileShell.svelte): the webview sleeps in the
     * background, so the alert itself is turned into a notification here.
     */
    @PluginMethod
    public void alertConfig(PluginCall call) {
        alertBody = call.getString("body", "");
        accessBody = call.getString("access", "");
        alertLocked = Boolean.TRUE.equals(call.getBoolean("locked", false));
        watch = Boolean.TRUE.equals(call.getBoolean("watch", false));
        call.resolve();
    }

    /**
     * A warning or an error the core raised while Davish is in the
     * background, once per alert: the server's name (none while the app
     * lock is on) and the set text. A tap opens Davish, which shows it.
     */
    private void alertInBackground(String payloadJSON) {
        try {
            org.json.JSONObject a = new org.json.JSONObject(payloadJSON);
            if (onScreen || alertBody.isEmpty()) {
                // Seen on screen: not told again once Davish is behind.
                alerted.add(a.optString("id"));
                return;
            }
            String level = a.optString("level");
            String id = a.optString("id");
            if (!("warn".equals(level) || "error".equals(level)) || id.isEmpty() || !alerted.add(id)) return;
            String title = "Davish";
            if (!alertLocked) {
                org.json.JSONArray rows = DavishWidget.rows(getContext());
                for (int i = 0; i < rows.length(); i++) {
                    org.json.JSONObject r = rows.optJSONObject(i);
                    if (r != null && a.optString("serverID").equals(r.optString("id"))) title = r.optString("name", title);
                }
            }
            showNotification(Math.abs(id.hashCode()), title, alertBody, id, a.optString("serverID"));
        } catch (org.json.JSONException ignored) {
            // not an alert this side can read: the app shows it when opened
        }
    }

    /** Called by the core from its own threads. */
    @Override
    public void emit(String name, String payloadJSON) {
        if ("notify:new".equals(name)) alertInBackground(payloadJSON);
        // Davish Access: a request, a certificate or a shared list arrived
        // through the account. One generic notification, nothing to read.
        if ("access:inbox".equals(name) && !onScreen && !accessBody.isEmpty()) {
            showNotification("access-inbox".hashCode() & 0x7fffffff, "Davish", accessBody, "access-inbox", "");
        }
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
