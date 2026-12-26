package app.davish.mobile;

import android.app.Activity;
import android.appwidget.AppWidgetManager;
import android.content.Intent;
import android.os.Bundle;
import android.widget.ArrayAdapter;
import android.widget.ListView;
import android.widget.TextView;
import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONObject;

/**
 * Picks what a home-screen widget shows: one server, or all of them as a
 * list. The servers are the ones the app last sent (DavishWidget.rows).
 * Shown when a widget is added, and again from the widget's settings.
 */
public class WidgetConfigActivity extends Activity {

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        int widgetID = getIntent().getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID);
        // Backing out leaves the widget unplaced, as Android expects.
        setResult(RESULT_CANCELED, new Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widgetID));
        if (widgetID == AppWidgetManager.INVALID_APPWIDGET_ID) {
            finish();
            return;
        }

        List<String> labels = new ArrayList<>();
        List<String> ids = new ArrayList<>();
        labels.add(getString(R.string.widget_all_servers));
        ids.add("");
        JSONArray rows = DavishWidget.rows(this);
        for (int i = 0; i < rows.length(); i++) {
            JSONObject row = rows.optJSONObject(i);
            if (row != null && !row.optString("id").isEmpty()) {
                labels.add(row.optString("name"));
                ids.add(row.optString("id"));
            }
        }

        TextView title = new TextView(this);
        title.setText(R.string.widget_pick);
        title.setTextSize(18);
        title.setPadding(48, 40, 48, 16);
        ListView list = new ListView(this);
        list.addHeaderView(title, null, false);
        list.setAdapter(new ArrayAdapter<>(this, android.R.layout.simple_list_item_single_choice, labels));
        list.setChoiceMode(ListView.CHOICE_MODE_SINGLE);
        String current = DavishWidget.serverOf(this, widgetID);
        list.setItemChecked(Math.max(0, ids.indexOf(current)) + 1, true);
        list.setOnItemClickListener((parent, view, position, id) -> {
            DavishWidget.setServer(this, widgetID, ids.get(position - 1));
            setResult(RESULT_OK, new Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widgetID));
            finish();
        });
        setContentView(list);
    }
}
