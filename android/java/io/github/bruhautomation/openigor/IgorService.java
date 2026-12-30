package io.github.bruhautomation.openigor;

import android.Manifest;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ServiceInfo;
import android.net.wifi.WifiManager;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;
import android.util.Log;

/** Keeps the program going, also while something else is in front. */
public final class IgorService extends Service {
    private static final String STAYS = "running", CALLS = "start";
    private static final String MUTE = "mute";

    /** The one that runs, or null. */
    static volatile Core core;

    private PowerManager.WakeLock awake;
    private WifiManager.WifiLock wifi;
    private WifiManager.MulticastLock group;

    /** Starts it, or has it look again at what it may do. Call it while a page of the app is in front. */
    static void start(Context c) {
        Intent i = new Intent(c, IgorService.class);
        try {
            if (Build.VERSION.SDK_INT >= 26) c.startForegroundService(i); else c.startService(i);
        } catch (RuntimeException e) {
            Log.w("openigor", "The service was not started", e);
        }
    }

    static boolean mic(Context c) { return c.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED; }

    @Override public IBinder onBind(Intent i) { return null; }

    @Override public int onStartCommand(Intent i, int flags, int id) {
        try {
            Notification n = note();
            if (Build.VERSION.SDK_INT >= 30) {
                startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK | (mic(this) ? ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE : 0));
            } else if (Build.VERSION.SDK_INT == 29) {
                startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK);
            } else {
                startForeground(1, n);
            }
        } catch (RuntimeException e) { // Android brought it back by itself, and will not have it do that unseen
            Log.w("openigor", "The service may not run now", e);
            if (core == null) {
                again();
                stopSelf();
                return START_NOT_STICKY;
            }
        }
        if (core == null) {
            locks();
            core = new Core(this);
            core.start();
        }
        if (i != null && MUTE.equals(i.getAction())) core.mute(!core.muted());
        core.sound.allowed();
        return START_STICKY;
    }

    /** Opens the panel again, or asks to be. */
    private void again() {
        if (StartReceiver.may(this)) startActivity(PanelActivity.open(this)); else invite(this);
    }

    @SuppressWarnings("deprecation")
    private void locks() {
        PowerManager p = (PowerManager) getSystemService(POWER_SERVICE);
        awake = p.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "openigor:runs");
        awake.acquire();
        WifiManager w = (WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE);
        if (w == null) return;
        wifi = w.createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "openigor:runs");
        wifi.acquire();
        group = w.createMulticastLock("openigor:finds"); // without it nobody finds the device
        group.acquire();
    }

    @Override public void onDestroy() {
        if (core != null) {
            core.stop();
            core = null;
        }
        if (awake != null) awake.release();
        if (wifi != null) wifi.release();
        if (group != null) group.release();
        super.onDestroy();
    }

    /** Shows the notification again when what it says has changed. */
    void tell() {
        ((NotificationManager) getSystemService(NOTIFICATION_SERVICE)).notify(1, note());
    }

    private Notification note() {
        boolean mic = mic(this), off = core != null ? core.muted() : Prefs.muted(this);
        PendingIntent mute = PendingIntent.getService(this, 2, new Intent(this, IgorService.class).setAction(MUTE), flag());
        PendingIntent set = PendingIntent.getActivity(this, 3, new Intent(this, SetupActivity.class), flag());
        Notification.Builder b = builder(this, STAYS, "Running", NotificationManager.IMPORTANCE_LOW)
            .setContentTitle(!mic ? "OpenIgor cannot listen" : off ? "The microphone is off" : "OpenIgor is listening for its wake word")
            .setContentText(!mic ? "It may not use the microphone" : null)
            .setOngoing(true).setShowWhen(false);
        if (mic) b.addAction(new Notification.Action.Builder(null, off ? "Microphone on" : "Microphone off", mute).build());
        b.addAction(new Notification.Action.Builder(null, "This app", set).build());
        if (Build.VERSION.SDK_INT >= 31) b.setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE);
        return b.build();
    }

    /** Asks for a tap, where Android lets the app do no more after a restart. */
    static void invite(Context c) {
        Notification n = builder(c, CALLS, "After a restart", NotificationManager.IMPORTANCE_HIGH)
            .setContentTitle("Tap to start OpenIgor").setContentText("It could not open by itself.").setAutoCancel(true).build();
        ((NotificationManager) c.getSystemService(NOTIFICATION_SERVICE)).notify(2, n);
    }

    @SuppressWarnings("deprecation")
    private static Notification.Builder builder(Context c, String channel, String name, int weight) {
        Notification.Builder b;
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationChannel k = new NotificationChannel(channel, name, weight);
            k.setShowBadge(false);
            ((NotificationManager) c.getSystemService(NOTIFICATION_SERVICE)).createNotificationChannel(k);
            b = new Notification.Builder(c, channel);
        } else {
            b = new Notification.Builder(c).setPriority(weight == NotificationManager.IMPORTANCE_HIGH ? Notification.PRIORITY_HIGH : Notification.PRIORITY_LOW);
        }
        return b.setSmallIcon(R.drawable.sign).setColor(0xff4fd6a0).setContentIntent(PendingIntent.getActivity(c, 1, PanelActivity.open(c), flag()));
    }

    private static int flag() { return PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE; }
}
