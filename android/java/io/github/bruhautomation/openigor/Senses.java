package io.github.bruhautomation.openigor;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.hardware.Sensor;
import android.hardware.SensorEvent;
import android.hardware.SensorEventListener;
import android.hardware.SensorManager;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.net.wifi.WifiManager;
import android.os.BatteryManager;
import android.os.Build;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.PowerManager;
import android.os.SystemClock;
import android.os.VibrationEffect;
import android.os.Vibrator;
import android.util.Log;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.net.InetAddress;
import java.net.NetworkInterface;
import java.net.SocketException;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** What the device measures, and what its network is. It is said when it changes, and all of it at first. */
final class Senses implements SensorEventListener {
    private static final String TAG = "openigor";
    private static final float G = SensorManager.GRAVITY_EARTH;

    private final Core core;
    private final Context c;
    private final SensorManager sensors;
    private final ConnectivityManager links;
    private final Map<Network, LinkProperties> nets = new LinkedHashMap<>();
    private final Map<String, Object> last = new LinkedHashMap<>(); // the newest of each, for a program that starts
    private final List<ConnectivityManager.NetworkCallback> calls = new ArrayList<>();
    private HandlerThread thread;
    private Handler at;
    private long pulled;
    private float lux = -1;

    Senses(Core k) {
        core = k;
        c = k.c;
        sensors = (SensorManager) c.getSystemService(Context.SENSOR_SERVICE);
        links = (ConnectivityManager) c.getSystemService(Context.CONNECTIVITY_SERVICE);
    }

    List<String> has() {
        List<String> l = new ArrayList<>();
        if (sensors.getDefaultSensor(Sensor.TYPE_LIGHT) != null) l.add("light");
        if (sensors.getDefaultSensor(Sensor.TYPE_ACCELEROMETER) != null) l.add("motion");
        Intent b = c.registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
        if (b != null && b.getBooleanExtra(BatteryManager.EXTRA_PRESENT, false)) l.add("battery");
        if (vibrator().hasVibrator()) l.add("buzzer");
        return l;
    }

    @SuppressWarnings("deprecation")
    private Vibrator vibrator() { return (Vibrator) c.getSystemService(Context.VIBRATOR_SERVICE); }

    void start() {
        thread = new HandlerThread("igor-senses");
        thread.start();
        at = new Handler(thread.getLooper());
        for (int kind : new int[] {Sensor.TYPE_LIGHT, Sensor.TYPE_ACCELEROMETER}) {
            Sensor s = sensors.getDefaultSensor(kind);
            if (s != null) sensors.registerListener(this, s, SensorManager.SENSOR_DELAY_NORMAL, at);
        }
        IntentFilter f = new IntentFilter(Intent.ACTION_BATTERY_CHANGED);
        f.addAction(Intent.ACTION_SCREEN_ON);
        f.addAction(Intent.ACTION_TIMEZONE_CHANGED);
        c.registerReceiver(system, f, null, at);
        say("muted", core.muted());
        facts();
        for (int kind : new int[] {NetworkCapabilities.TRANSPORT_WIFI, NetworkCapabilities.TRANSPORT_ETHERNET}) {
            ConnectivityManager.NetworkCallback k = new Watch(); // one each: a callback can be used only once
            calls.add(k);
            links.registerNetworkCallback(new NetworkRequest.Builder().addTransportType(kind).removeCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET).build(), k);
        }
        say("net", net());
        if (Build.VERSION.SDK_INT < 29) at.post(this::strength);
    }

    void stop() {
        if (thread == null) return;
        sensors.unregisterListener(this);
        c.unregisterReceiver(system);
        for (ConnectivityManager.NetworkCallback k : calls) links.unregisterNetworkCallback(k);
        thread.quitSafely();
    }

    /** All there is to say, in one line. */
    String all() {
        synchronized (last) { return new JSONObject(last).toString(); }
    }

    private void say(String key, Object v) {
        synchronized (last) { last.put(key, v); }
        core.say(key, v);
    }

    @SuppressWarnings("deprecation")
    void buzz(long ms) {
        ms = Math.min(ms, 3000);
        if (Build.VERSION.SDK_INT >= 26) vibrator().vibrate(VibrationEffect.createOneShot(ms, VibrationEffect.DEFAULT_AMPLITUDE)); else vibrator().vibrate(ms);
    }

    /** Lights a screen that Android has put out. */
    @SuppressWarnings("deprecation")
    void wake() {
        PowerManager p = (PowerManager) c.getSystemService(Context.POWER_SERVICE);
        if (!p.isInteractive()) p.newWakeLock(PowerManager.SCREEN_BRIGHT_WAKE_LOCK | PowerManager.ACQUIRE_CAUSES_WAKEUP, "openigor:wakes").acquire(3000);
    }

    @Override public void onAccuracyChanged(Sensor s, int a) { }

    @Override public void onSensorChanged(SensorEvent e) {
        if (e.sensor.getType() == Sensor.TYPE_LIGHT) {
            float v = e.values[0];
            if (lux >= 0 && Math.abs(v - lux) < Math.max(.3f, lux * .02f)) return; // the same as before
            lux = v;
            say("light", (double) v);
        } else if (e.timestamp - pulled > 300_000_000L) {
            pulled = e.timestamp;
            try {
                say("pull", new JSONArray().put(round(e.values[0] / G)).put(round(e.values[1] / G)).put(round(e.values[2] / G)));
            } catch (JSONException x) {
                Log.w(TAG, "The accelerometer made no sense", x);
            }
        }
    }

    private static double round(double v) { return Math.round(v * 1000) / 1000.0; }

    private final BroadcastReceiver system = new BroadcastReceiver() {
        @Override public void onReceive(Context c, Intent i) {
            String what = i.getAction();
            if (Intent.ACTION_BATTERY_CHANGED.equals(what)) {
                try { say("battery", battery(i)); } catch (JSONException e) { Log.w(TAG, "The battery made no sense", e); }
            } else if (Intent.ACTION_SCREEN_ON.equals(what)) {
                if (core.lit) return;
                // Its power button lit the screen: to the panel that is a touch, but beside the glass.
                core.say("{\"touch\":[9,0,-1,-1,0]}");
                core.say("{\"touch\":[9,2,-1,-1,0]}");
            } else if (Intent.ACTION_TIMEZONE_CHANGED.equals(what)) {
                core.again();
            }
        }
    };

    private static JSONObject battery(Intent i) throws JSONException {
        int level = i.getIntExtra(BatteryManager.EXTRA_LEVEL, -1), scale = i.getIntExtra(BatteryManager.EXTRA_SCALE, 0);
        int status = i.getIntExtra(BatteryManager.EXTRA_STATUS, 0), health = i.getIntExtra(BatteryManager.EXTRA_HEALTH, 0);
        double volts = i.getIntExtra(BatteryManager.EXTRA_VOLTAGE, 0);
        String care = "";
        switch (health) {
            case BatteryManager.BATTERY_HEALTH_OVERHEAT: care = "hot"; break;
            case BatteryManager.BATTERY_HEALTH_COLD: care = "cold"; break;
            case BatteryManager.BATTERY_HEALTH_DEAD: case BatteryManager.BATTERY_HEALTH_OVER_VOLTAGE: case BatteryManager.BATTERY_HEALTH_UNSPECIFIED_FAILURE: care = "fault"; break;
        }
        return new JSONObject().put("volts", volts > 100 ? volts / 1000 : volts).put("percent", level < 0 || scale <= 0 ? -1 : Math.round(100f * level / scale))
            .put("celsius", i.getIntExtra(BatteryManager.EXTRA_TEMPERATURE, 0) / 10.0).put("plugged", i.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) != 0)
            .put("charging", status == BatteryManager.BATTERY_STATUS_CHARGING).put("care", care);
    }

    /* the network: Android 11 and later tell a program nothing of it, so the app does */

    private final class Watch extends ConnectivityManager.NetworkCallback {
        /** Android 7 says no more than this of a network that was there before. */
        @Override public void onAvailable(Network n) {
            LinkProperties p = links.getLinkProperties(n);
            if (p != null) onLinkPropertiesChanged(n, p);
        }

        @Override public void onLinkPropertiesChanged(Network n, LinkProperties p) {
            synchronized (nets) { nets.put(n, p); }
            say("net", net());
        }

        @Override public void onLost(Network n) {
            synchronized (nets) { nets.remove(n); }
            say("net", net());
        }

        @Override public void onCapabilitiesChanged(Network n, NetworkCapabilities k) {
            if (Build.VERSION.SDK_INT >= 29 && k.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) signal(k.getSignalStrength());
        }
    }

    private JSONObject net() {
        JSONArray all = new JSONArray(), names = new JSONArray();
        synchronized (nets) {
            for (LinkProperties p : nets.values()) {
                String name = p.getInterfaceName();
                if (name == null) continue;
                JSONArray ips = new JSONArray();
                for (LinkAddress a : p.getLinkAddresses()) ips.put(a.getAddress().getHostAddress());
                for (InetAddress a : p.getDnsServers()) names.put(a.getHostAddress());
                try {
                    all.put(new JSONObject().put("name", name).put("index", index(name)).put("ips", ips));
                } catch (JSONException e) {
                    Log.w(TAG, name, e);
                }
            }
        }
        try {
            return new JSONObject().put("links", all).put("names", names);
        } catch (JSONException e) {
            throw new IllegalStateException(e);
        }
    }

    private static int index(String name) {
        try {
            NetworkInterface i = NetworkInterface.getByName(name);
            return i == null ? 0 : i.getIndex();
        } catch (SocketException e) {
            return 0;
        }
    }

    private void signal(int dbm) {
        if (dbm < 0 && dbm > -127) say("signal", (double) dbm);
    }

    @SuppressWarnings("deprecation")
    private void strength() {
        WifiManager w = (WifiManager) c.getApplicationContext().getSystemService(Context.WIFI_SERVICE);
        if (w != null && w.getConnectionInfo() != null) signal(w.getConnectionInfo().getRssi());
        at.postDelayed(this::strength, 15_000);
    }

    /** What the app has to say of itself, for the page about the device. */
    void facts() {
        JSONArray f = new JSONArray();
        String wrong = core.sound.wrong;
        fact(f, "Android", Build.VERSION.RELEASE);
        fact(f, "Microphone", core.muted() ? "Off" : !IgorService.mic(c) ? "Not allowed: open This app in the notification" : wrong != null ? wrong : "Allowed");
        fact(f, "Starts by itself", !Prefs.boot(c) ? "No, as set" : StartReceiver.may(c) ? "Yes" : "Only after a tap: it may not appear on top");
        if (Prefs.front(c)) fact(f, "Stays in front", Owner.is(c) ? "Yes, it owns the device" : "Pinned: Android lets a person leave it");
        fact(f, "Battery saving", ((PowerManager) c.getSystemService(Context.POWER_SERVICE)).isIgnoringBatteryOptimizations(c.getPackageName()) ? "Android leaves the app alone" : "Android may stop the app");
        say("facts", f);
    }

    private static void fact(JSONArray to, String name, String is) { to.put(new JSONArray().put(name).put(is)); }
}
