package io.github.bruhautomation.openigor;

import android.app.admin.DeviceAdminReceiver;
import android.app.admin.DevicePolicyManager;
import android.content.ComponentName;
import android.content.Context;

/** Is there for a computer to make the app the device's owner. With that, the panel can really be all there is. */
public final class Owner extends DeviceAdminReceiver {
    static boolean is(Context c) {
        DevicePolicyManager m = (DevicePolicyManager) c.getSystemService(Context.DEVICE_POLICY_SERVICE);
        return m != null && m.isDeviceOwnerApp(c.getPackageName());
    }

    /** Has Android keep to this app when asked, and says whether it will. */
    static boolean lock(Context c, boolean on) {
        if (!is(c)) return false;
        DevicePolicyManager m = (DevicePolicyManager) c.getSystemService(Context.DEVICE_POLICY_SERVICE);
        ComponentName me = new ComponentName(c, Owner.class);
        m.setLockTaskPackages(me, on ? new String[] {c.getPackageName()} : new String[0]);
        m.setKeyguardDisabled(me, on);
        return true;
    }
}
