package io.github.bruhautomation.openigor;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.os.Build;
import android.provider.Settings;
import android.util.Log;

/**
 * Opens the panel after a restart and after an update. It opens the panel and does not start the service
 * alone, because Android gives the microphone only to an app that has been seen.
 */
public final class StartReceiver extends BroadcastReceiver {
    @Override public void onReceive(Context c, Intent i) {
        if (!Prefs.boot(c) || !Prefs.met(c)) return;
        String what = i.getAction();
        if (!Intent.ACTION_BOOT_COMPLETED.equals(what) && !Intent.ACTION_MY_PACKAGE_REPLACED.equals(what)) return;
        if (may(c)) {
            try {
                c.startActivity(PanelActivity.open(c));
                return;
            } catch (RuntimeException e) {
                Log.w("openigor", "The panel could not be opened", e);
            }
        }
        IgorService.invite(c);
    }

    /** Whether Android lets the app open a page by itself. */
    static boolean may(Context c) { return Build.VERSION.SDK_INT < 29 || Settings.canDrawOverlays(c) || Owner.is(c); }
}
