package io.github.bruhautomation.igor;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.net.Uri;
import android.util.Log;

import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;

/** Offers a newer Igor when the app opens. At most one offer a run, never again for a version that was skipped. */
final class Updates {
    private static boolean checked;

    static void maybeAsk(Activity a) {
        if (checked) return;
        checked = true;
        Core.run("updates", () -> check(a));
    }

    private static void check(Activity a) {
        try {
            HttpURLConnection c = (HttpURLConnection) new URL("https://api.github.com/repos/bruhautomation/igor/releases/latest").openConnection();
            c.setRequestProperty("Accept", "application/vnd.github+json");
            c.setRequestProperty("User-Agent", "igor-app");
            c.setConnectTimeout(6000);
            c.setReadTimeout(6000);
            if (c.getResponseCode() != 200) return;
            StringBuilder b = new StringBuilder();
            try (BufferedReader r = new BufferedReader(new InputStreamReader(c.getInputStream(), StandardCharsets.UTF_8))) {
                for (String s; (s = r.readLine()) != null; ) b.append(s);
            }
            JSONObject o = new JSONObject(b.toString());
            String tag = o.optString("tag_name");
            if (tag.startsWith("v")) tag = tag.substring(1);
            String here = version(a);
            if (!newer(tag, here)) return;
            if (tag.equals(Prefs.of(a).getString("updates.skip", ""))) return;
            String url = o.optString("html_url");
            String offered = tag;
            a.runOnUiThread(() -> ask(a, offered, url));
        } catch (Exception e) {
            Log.w("igor", "update check", e);
        }
    }

    private static boolean newer(String there, String here) {
        String[] a = there.split("\\."), b = here.split("\\.");
        for (int i = 0; i < Math.max(a.length, b.length); i++) {
            int x = i < a.length ? asInt(a[i]) : 0;
            int y = i < b.length ? asInt(b[i]) : 0;
            if (x != y) return x > y;
        }
        return false;
    }

    private static int asInt(String s) {
        StringBuilder b = new StringBuilder();
        for (char c : s.toCharArray()) if (c >= '0' && c <= '9') b.append(c);
        return b.length() == 0 ? 0 : Integer.parseInt(b.toString());
    }

    private static void ask(Activity a, String tag, String url) {
        if (a.isFinishing()) return;
        new AlertDialog.Builder(a)
            .setTitle("Igor " + tag + " is out")
            .setMessage("Open the release page to download it. You have " + version(a) + ".")
            .setPositiveButton("Download", (d, w) -> {
                Intent i = new Intent(Intent.ACTION_VIEW, Uri.parse(url));
                i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                a.startActivity(i);
            })
            .setNegativeButton("Skip this update", (d, w) ->
                Prefs.of(a).edit().putString("updates.skip", tag).apply())
            .show();
    }

    private static String version(Activity a) {
        try {
            return a.getPackageManager().getPackageInfo(a.getPackageName(), 0).versionName;
        } catch (Exception e) {
            return "";
        }
    }

    private Updates() {}
}
