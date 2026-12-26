package app.davish.mobile;

import android.app.PendingIntent;
import android.appwidget.AppWidgetManager;
import android.appwidget.AppWidgetProvider;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.text.SpannableStringBuilder;
import android.text.Spanned;
import android.text.format.DateFormat;
import android.text.style.ForegroundColorSpan;
import android.view.View;
import android.widget.RemoteViews;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * The home-screen widget (ADR 0050). Davish runs nothing on the servers, so
 * it shows the state the app last saw, with the time it saw it; the webview
 * sends the rows (frontend/src/mobile/widgetFeed.ts) through the plugin's
 * "widget" method while the app runs. A tap opens Davish.
 */
public class DavishWidget extends AppWidgetProvider {

    private static final String PREFS = "davish_widget";
    private static final int[] ROWS = { R.id.widget_row1, R.id.widget_row2, R.id.widget_row3, R.id.widget_row4 };

    /** The server widget id shows, or "" for the list (WidgetConfigActivity). */
    static String serverOf(Context context, int id) {
        return context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString("server_" + id, "");
    }

    static void setServer(Context context, int id, String serverID) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString("server_" + id, serverID).apply();
        AppWidgetManager.getInstance(context).updateAppWidget(id, render(context, id));
    }

    /** The rows the app last sent, for the widgets and the server picker. */
    static JSONArray rows(Context context) {
        try {
            return new JSONArray(context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString("rows", "[]"));
        } catch (JSONException e) {
            return new JSONArray();
        }
    }

    @Override
    public void onDeleted(Context context, int[] ids) {
        SharedPreferences.Editor edit = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit();
        for (int id : ids) {
            edit.remove("server_" + id);
        }
        edit.apply();
    }

    /** Keeps the rows and redraws every Davish widget on the home screen. */
    static void save(Context context, String rowsJSON) {
        context
            .getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit()
            .putString("rows", rowsJSON)
            .putLong("at", System.currentTimeMillis())
            .apply();
        AppWidgetManager manager = AppWidgetManager.getInstance(context);
        int[] ids = manager.getAppWidgetIds(new ComponentName(context, DavishWidget.class));
        for (int id : ids) {
            manager.updateAppWidget(id, render(context, id));
        }
    }

    @Override
    public void onUpdate(Context context, AppWidgetManager manager, int[] ids) {
        for (int id : ids) {
            manager.updateAppWidget(id, render(context, id));
        }
    }

    private static final int[] VALUES = { R.id.widget_value1, R.id.widget_value2, R.id.widget_value3 };
    private static final int[] LABELS = { R.id.widget_label1, R.id.widget_label2, R.id.widget_label3 };

    /** The widget id: one server when set to one that is still there, else the list. */
    static RemoteViews render(Context context, int widgetID) {
        SharedPreferences prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
        long at = prefs.getLong("at", 0);
        String time = at == 0 ? "" : DateFormat.getTimeFormat(context).format(at);
        JSONArray rows = rows(context);
        String server = serverOf(context, widgetID);
        JSONObject one = null;
        for (int i = 0; !server.isEmpty() && i < rows.length(); i++) {
            JSONObject row = rows.optJSONObject(i);
            if (row != null && server.equals(row.optString("id"))) {
                one = row;
            }
        }
        RemoteViews views = one != null ? single(context, one) : list(context, rows);
        views.setTextViewText(R.id.widget_time, time);
        Intent open = new Intent(context, MainActivity.class).setFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        views.setOnClickPendingIntent(
            R.id.widget_root,
            PendingIntent.getActivity(context, 0, open, PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT)
        );
        return views;
    }

    /** One server: its dot and name, and its readings large. */
    private static RemoteViews single(Context context, JSONObject row) {
        RemoteViews views = new RemoteViews(context.getPackageName(), R.layout.davish_widget_server);
        SpannableStringBuilder name = new SpannableStringBuilder("● ");
        name.setSpan(new ForegroundColorSpan(color(row.optString("tone"))), 0, 1, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        name.append(row.optString("name"));
        views.setTextViewText(R.id.widget_name, name);
        JSONArray readings = row.optJSONArray("readings");
        for (int i = 0; i < VALUES.length; i++) {
            JSONObject r = readings == null ? null : readings.optJSONObject(i);
            views.setTextViewText(VALUES[i], r == null ? "–" : r.optString("value"));
            views.setTextViewText(LABELS[i], r == null ? "" : r.optString("label"));
        }
        return views;
    }

    /** Every server, the first four, one line each. */
    private static RemoteViews list(Context context, JSONArray rows) {
        RemoteViews views = new RemoteViews(context.getPackageName(), R.layout.davish_widget);
        for (int i = 0; i < ROWS.length; i++) {
            JSONObject row = rows.optJSONObject(i);
            if (row == null) {
                views.setViewVisibility(ROWS[i], View.GONE);
                continue;
            }
            views.setViewVisibility(ROWS[i], View.VISIBLE);
            views.setTextViewText(ROWS[i], line(row));
        }
        return views;
    }

    /** "● name   readings", the dot in the rail's color for the state. */
    private static CharSequence line(JSONObject row) {
        SpannableStringBuilder s = new SpannableStringBuilder("● ");
        s.setSpan(new ForegroundColorSpan(color(row.optString("tone"))), 0, 1, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        s.append(row.optString("name"));
        String detail = row.optString("detail");
        if (!detail.isEmpty()) {
            int from = s.length();
            s.append("   ").append(detail);
            s.setSpan(new ForegroundColorSpan(0xB3FFFFFF), from, s.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        }
        return s;
    }

    private static int color(String tone) {
        switch (tone) {
            case "ok":
                return 0xFF34C759;
            case "bad":
                return 0xFFFF453A;
            case "busy":
                return 0xFFFF9F0A;
            default:
                return 0xFF8E8E93;
        }
    }
}
