package io.github.bruhautomation.igor;

import android.content.Context;
import android.content.pm.PackageManager;
import android.content.res.AssetManager;
import android.hardware.display.DisplayManager;
import android.net.LocalServerSocket;
import android.net.LocalSocket;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.Process;
import android.os.SystemClock;
import android.util.DisplayMetrics;
import android.util.Log;
import android.view.Display;
import android.view.Surface;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.File;
import java.io.FileDescriptor;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.Map;
import java.util.TimeZone;
import java.util.UUID;
import java.util.concurrent.LinkedBlockingQueue;

/**
 * Runs the program, which is the same as on every other device, and does the hardware for it. What the two
 * say to each other is written down in internal/hw/helper/helper.go.
 */
final class Core {
    private static final String TAG = "igor";
    private static final int VERSION = 1, LONGEST = 1920; // more pixels than that only cost time

    final IgorService c;
    final Sound sound;
    final Picture picture = new Picture();
    /** What the program wants of the screen. */
    volatile boolean lit = true;
    volatile float bright = 1;
    /** The panel as it is drawn, the way Android calls natural. */
    volatile int wide, high;

    private final Handler main = new Handler(Looper.getMainLooper());
    private final Senses senses;
    private final String name = "igor-" + UUID.randomUUID(); // nobody else can guess it, and nobody else is let in
    private final ArrayDeque<String> said = new ArrayDeque<>(); // the last lines of the program's log
    private LinkedBlockingQueue<String> line; // what is to be said to the program
    private LocalServerSocket door;
    private volatile java.lang.Process program;
    private volatile boolean over;
    private PanelActivity panel;
    private double edge; // the screen's shorter side in inches, as Android counts them

    Core(IgorService c) {
        this.c = c;
        sound = new Sound(this);
        senses = new Senses(this);
    }

    boolean muted() { return Prefs.muted(c); }

    void start() {
        measure();
        try {
            door = new LocalServerSocket(name);
        } catch (IOException e) {
            Log.e(TAG, "There is no door for the program", e);
            return;
        }
        senses.start();
        run("door", this::listen);
        run("program", this::keep);
    }

    void stop() {
        over = true;
        senses.stop();
        java.lang.Process p = program;
        if (p != null) p.destroy();
        try { door.close(); } catch (IOException | NullPointerException ignored) { }
    }

    static void run(String what, Runnable r) {
        Thread t = new Thread(() -> {
            try { r.run(); } catch (RuntimeException e) { Log.e(TAG, what + " ended", e); }
        }, "igor-" + what);
        t.setDaemon(true);
        t.start();
    }

    /* the program */

    private void keep() {
        long wait = 1000;
        while (!over) {
            long began = SystemClock.elapsedRealtime();
            try {
                File models = unpack();
                File state = new File(c.getFilesDir(), "state");
                state.mkdirs();
                java.util.ArrayList<String> args = new java.util.ArrayList<>();
                args.add(c.getApplicationInfo().nativeLibraryDir + "/libigord.so");
                args.add("-helper"); args.add("@" + name);
                args.add("-state"); args.add(state.getPath());
                args.add("-models"); args.add(models.getPath());
                args.add("-web"); args.add(":8080");
                if (Prefs.demo(c)) args.add("-demo");
                ProcessBuilder b = new ProcessBuilder(args);
                b.redirectErrorStream(true).directory(c.getFilesDir());
                Map<String, String> env = b.environment();
                env.put("TZ", TimeZone.getDefault().getID());
                env.put("HOME", c.getFilesDir().getPath());
                env.put("TMPDIR", c.getCacheDir().getPath());
                env.put("SSL_CERT_DIR", "/apex/com.android.conscrypt/cacerts:/system/etc/security/cacerts");
                java.lang.Process p = b.start();
                program = p;
                if (over) p.destroy();
                try (BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream(), StandardCharsets.UTF_8))) {
                    for (String s; (s = r.readLine()) != null; ) {
                        Log.i("igord", s);
                        synchronized (said) {
                            if (said.size() >= 200) said.removeFirst();
                            said.add(s);
                        }
                    }
                }
                Log.w(TAG, "The program ended with " + p.waitFor());
            } catch (IOException e) {
                Log.e(TAG, "The program does not start", e);
            } catch (InterruptedException e) {
                return;
            }
            wait = SystemClock.elapsedRealtime() - began > 60_000 ? 1000 : Math.min(wait * 2, 30_000);
            if (!over) SystemClock.sleep(wait);
        }
    }

    /** Has the program begin again, for what it asks only then. */
    void again() {
        java.lang.Process p = program;
        if (p != null) p.destroy();
    }

    String log() {
        synchronized (said) { return android.text.TextUtils.join("\n", said); }
    }

    /** The wake words, as files, once for each version of the app. */
    private File unpack() throws IOException {
        File to = new File(c.getFilesDir(), "models"), mark = new File(to, ".of");
        String of;
        try {
            of = String.valueOf(c.getPackageManager().getPackageInfo(c.getPackageName(), 0).lastUpdateTime);
        } catch (PackageManager.NameNotFoundException e) {
            throw new IOException(e);
        }
        if (mark.length() == of.length() && of.equals(read(mark))) return to;
        to.mkdirs();
        AssetManager a = c.getAssets();
        for (String n : a.list("models")) {
            try (InputStream in = a.open("models/" + n); OutputStream out = new FileOutputStream(new File(to, n))) {
                byte[] b = new byte[64 << 10];
                for (int k; (k = in.read(b)) > 0; ) out.write(b, 0, k);
            }
        }
        try (OutputStream out = new FileOutputStream(mark)) { out.write(of.getBytes(StandardCharsets.UTF_8)); }
        return to;
    }

    private static String read(File f) throws IOException {
        try (InputStream in = new java.io.FileInputStream(f)) {
            byte[] b = new byte[(int) f.length()];
            Wire.fill(in, b, b.length);
            return new String(b, StandardCharsets.UTF_8);
        }
    }

    /* its four connections */

    private void listen() {
        while (!over) {
            LocalSocket s;
            try {
                s = door.accept();
            } catch (IOException e) {
                if (!over) Log.e(TAG, "The door closed", e);
                return;
            }
            run("line", () -> answer(s));
        }
    }

    private void answer(LocalSocket s) {
        String what = "a line";
        try {
            if (s.getPeerCredentials().getUid() != Process.myUid()) return;
            InputStream in = s.getInputStream();
            OutputStream out = s.getOutputStream();
            FileDescriptor memory = null;
            StringBuilder b = new StringBuilder();
            for (int k; (k = in.read()) != '\n'; ) {
                if (k < 0 || b.length() > 20) return;
                b.append((char) k);
                FileDescriptor[] f = s.getAncillaryFileDescriptors();
                if (f != null && f.length > 0) memory = f[0];
            }
            what = b.toString();
            switch (what) {
                case "talk": talk(in, out); break;
                case "picture": case "lines": picture.serve(in, out, memory, wide * high); break;
                case "speaker": sound.play(s, in, out); break;
                case "mic": sound.hear(out); break;
                case "camera": new Eye(c, asked(in).contains("\"back\"")).serve(in, out); break;
            }
        } catch (IOException e) {
            Log.i(TAG, what + " ended: " + e.getMessage());
        } finally {
            try { s.close(); } catch (IOException ignored) { }
        }
    }

    /** The line that says what is wanted. */
    private static String asked(InputStream in) throws IOException {
        StringBuilder b = new StringBuilder();
        for (int k; (k = in.read()) != '\n'; b.append((char) k)) if (k < 0 || b.length() > 200) throw new IOException("nothing was asked for");
        return b.toString();
    }

    private void talk(InputStream in, OutputStream out) throws IOException {
        LinkedBlockingQueue<String> q = new LinkedBlockingQueue<>();
        lit = true;
        q.add(hello());
        q.add(senses.all());
        synchronized (this) { line = q; }
        run("says", () -> {
            try {
                for (String s; !(s = q.take()).isEmpty(); ) out.write((s + "\n").getBytes(StandardCharsets.UTF_8));
            } catch (IOException | InterruptedException ignored) { }
        });
        try {
            BufferedReader r = new BufferedReader(new InputStreamReader(in, StandardCharsets.UTF_8));
            for (String s; (s = r.readLine()) != null; ) {
                try { told(new JSONObject(s)); } catch (JSONException e) { Log.w(TAG, "Not understood: " + s); }
            }
        } finally {
            synchronized (this) { if (line == q) line = null; }
            q.add("");
        }
    }

    /** Says something to the program, if it is there. */
    synchronized void say(String s) { if (line != null) line.add(s); }

    void say(String key, Object value) {
        try {
            say(new JSONObject().put(key, value).toString());
        } catch (JSONException e) {
            Log.w(TAG, key, e);
        }
    }

    private String hello() {
        try {
            JSONArray has = new JSONArray(senses.has()), buttons = new JSONArray();
            PackageManager m = c.getPackageManager();
            has.put("speaker");
            if (m.hasSystemFeature(PackageManager.FEATURE_MICROPHONE)) has.put("mic");
            if (Build.VERSION.SDK_INT >= 30) has.put("memory");
            if (Eye.has(false)) has.put("camera");
            if (Eye.has(true)) has.put("behind");
            buttons.put("volume-up").put("volume-down");
            String maker = Build.MANUFACTURER;
            return new JSONObject().put("hello", VERSION).put("id", "android")
                .put("maker", maker.isEmpty() ? maker : Character.toUpperCase(maker.charAt(0)) + maker.substring(1)).put("model", Build.MODEL)
                .put("screen", new JSONArray().put(wide).put(high)).put("edge", edge).put("has", has).put("buttons", buttons).toString();
        } catch (JSONException e) {
            throw new IllegalStateException(e);
        }
    }

    private void told(JSONObject o) throws JSONException {
        if (o.has("backlight")) {
            bright = (float) o.getDouble("backlight");
            main.post(() -> { if (panel != null) panel.light(); });
        }
        if (o.has("screen")) {
            lit = o.getBoolean("screen");
            main.post(() -> {
                if (lit) senses.wake();
                if (panel != null) panel.light();
            });
        }
        if (o.has("buzz")) senses.buzz(o.getLong("buzz"));
        if (o.has("mute")) mute(o.getBoolean("mute"));
        if (o.has("volume")) sound.volume(o.getDouble("volume"));
        JSONObject a = o.optJSONObject("ask");
        if (a != null) {
            Object v = a.opt("value");
            switch (a.optString("key")) {
                case "app.boot": Prefs.of(c).edit().putBoolean("boot", Boolean.TRUE.equals(v)).apply(); break;
                case "app.off": Prefs.of(c).edit().putString("off", String.valueOf(v)).apply(); break;
                case "app.front":
                    Prefs.of(c).edit().putBoolean("front", Boolean.TRUE.equals(v)).apply();
                    main.post(() -> { if (panel != null) panel.front(); });
                    break;
            }
            senses.facts();
        }
    }

    /** Turns the microphone off for good, or on again. While it is off, Android shows that nobody listens. */
    void mute(boolean on) {
        Prefs.of(c).edit().putBoolean("muted", on).apply();
        say("muted", on);
        main.post(c::tell);
    }

    /** The page that shows the panel, or null. On the main thread. */
    void panel(PanelActivity p) {
        panel = p;
        picture.glass(p == null ? null : p.glass);
        senses.facts();
    }

    PanelActivity panel() { return panel; }

    /** Says again what there is to say of the app. */
    void facts() { senses.facts(); }

    /** How large the panel is, and so how large it is drawn. Says whether that is new. */
    @SuppressWarnings("deprecation")
    boolean measure() {
        Display d = ((DisplayManager) c.getSystemService(Context.DISPLAY_SERVICE)).getDisplay(Display.DEFAULT_DISPLAY);
        DisplayMetrics m = new DisplayMetrics();
        d.getRealMetrics(m);
        boolean lies = d.getRotation() == Surface.ROTATION_90 || d.getRotation() == Surface.ROTATION_270;
        int w = lies ? m.heightPixels : m.widthPixels, h = lies ? m.widthPixels : m.heightPixels;
        edge = Math.round(100.0 * Math.min(w, h) / Math.max(m.densityDpi, 1)) / 100.0;
        double s = Math.min(1, (double) LONGEST / Math.max(w, h));
        w = (int) Math.round(w * s) & ~1;
        h = (int) Math.round(h * s) & ~1;
        boolean is = w != wide || h != high;
        wide = w;
        high = h;
        return is;
    }
}
