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
            manager.updateAppWidget(id, render(context));
        }
    }

    @Override
    public void onUpdate(Context context, AppWidgetManager manager, int[] ids) {
        for (int id : ids) {
            manager.updateAppWidget(id, render(context));
        }
    }

    private static RemoteViews render(Context context) {
        RemoteViews views = new RemoteViews(context.getPackageName(), R.layout.davish_widget);
        SharedPreferences prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
        long at = prefs.getLong("at", 0);
        views.setTextViewText(R.id.widget_time, at == 0 ? "" : DateFormat.getTimeFormat(context).format(at));
        JSONArray rows;
        try {
            rows = new JSONArray(prefs.getString("rows", "[]"));
        } catch (JSONException e) {
            rows = new JSONArray();
        }
        for (int i = 0; i < ROWS.length; i++) {
            JSONObject row = rows.optJSONObject(i);
            if (row == null) {
                views.setViewVisibility(ROWS[i], View.GONE);
                continue;
            }
            views.setViewVisibility(ROWS[i], View.VISIBLE);
            views.setTextViewText(ROWS[i], line(row));
        }
        Intent open = new Intent(context, MainActivity.class).setFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        views.setOnClickPendingIntent(
            R.id.widget_root,
            PendingIntent.getActivity(context, 0, open, PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT)
        );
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
