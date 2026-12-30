package io.github.bruhautomation.openigor;

import android.content.Context;
import android.content.SharedPreferences;

/** The settings that are the app's business. They are kept by the program; this is a copy, for before it runs. */
final class Prefs {
    static SharedPreferences of(Context c) { return c.getSharedPreferences("app", Context.MODE_PRIVATE); }

    static boolean boot(Context c) { return of(c).getBoolean("boot", true); }
    static boolean front(Context c) { return of(c).getBoolean("front", false); }
    /** Whether "off" is really off, and not only black. */
    static boolean dark(Context c) { return !"off".equals(of(c).getString("off", "dark")); }
    static boolean muted(Context c) { return of(c).getBoolean("muted", false); }
    /** Whether the first page was seen. */
    static boolean met(Context c) { return of(c).getBoolean("met", false); }

    private Prefs() {}
}
