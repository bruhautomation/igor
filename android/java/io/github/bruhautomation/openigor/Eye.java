package io.github.bruhautomation.openigor;

import android.Manifest;
import android.content.Context;
import android.content.pm.PackageManager;
import android.graphics.ImageFormat;
import android.graphics.SurfaceTexture;
import android.os.SystemClock;
import android.util.Log;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.List;

/** One of the device's cameras, on for as long as the program's line is open. */
@SuppressWarnings("deprecation") // the newer way is not there on every old tablet, and needs ten times as much
final class Eye implements android.hardware.Camera.PreviewCallback {
    private static final int SETTLES = 12; // the first pictures, which are too dark or too bright

    private final Context c;
    private final boolean back;
    private android.hardware.Camera camera;
    private SurfaceTexture nowhere;
    private int w, h, turn, seen;
    private byte[] last;

    Eye(Context c, boolean back) {
        this.c = c;
        this.back = back;
    }

    static boolean allowed(Context c) { return c.checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED; }

    private static int find(boolean back) {
        android.hardware.Camera.CameraInfo i = new android.hardware.Camera.CameraInfo();
        for (int n = 0; n < android.hardware.Camera.getNumberOfCameras(); n++) {
            android.hardware.Camera.getCameraInfo(n, i);
            if (i.facing == (back ? android.hardware.Camera.CameraInfo.CAMERA_FACING_BACK : android.hardware.Camera.CameraInfo.CAMERA_FACING_FRONT)) return n;
        }
        return -1;
    }

    static boolean has(boolean back) {
        try { return find(back) >= 0; } catch (RuntimeException e) { return false; }
    }

    /** Answers the program: a picture for every byte that comes, until the line ends. */
    void serve(InputStream in, OutputStream out) throws IOException {
        try {
            while (in.read() >= 0) {
                String why = look();
                byte[] b = why == null ? pixels() : why.getBytes(java.nio.charset.StandardCharsets.UTF_8), n = new byte[8];
                boolean flat = turn % 180 == 0;
                Wire.number(n, 0, why != null ? 0 : flat ? w : h);
                Wire.number(n, 4, why != null ? b.length : flat ? h : w);
                out.write(n);
                out.write(b);
            }
        } finally {
            close();
        }
    }

    /** Waits for a new picture, or says why there is none. */
    private String look() {
        if (!allowed(c)) return "the camera has to be allowed on the device first: on the app's own page";
        try {
            if (camera == null) open();
        } catch (IOException | RuntimeException e) {
            Log.w("openigor", "The camera does not start", e);
            close();
            return "the camera cannot be used now";
        }
        synchronized (this) {
            long until = SystemClock.elapsedRealtime() + 6000;
            int from = seen;
            while (seen < SETTLES || seen == from) {
                long left = until - SystemClock.elapsedRealtime();
                if (left <= 0) return "the camera gives no picture";
                try { wait(left); } catch (InterruptedException e) { return "the camera was interrupted"; }
            }
        }
        return null;
    }

    private void open() throws IOException {
        int id = find(back);
        if (id < 0) throw new IOException("there is none");
        camera = android.hardware.Camera.open(id);
        android.hardware.Camera.Parameters p = camera.getParameters();
        android.hardware.Camera.Size best = null;
        for (android.hardware.Camera.Size s : p.getSupportedPreviewSizes()) { // as large as it goes up to 1280 wide
            if (best == null || s.width <= 1280 && (best.width > 1280 || s.width * s.height > best.width * best.height)) best = s;
        }
        if (best != null) p.setPreviewSize(best.width, best.height);
        p.setPreviewFormat(ImageFormat.NV21);
        List<String> f = p.getSupportedFocusModes();
        if (f != null && f.contains(android.hardware.Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE)) p.setFocusMode(android.hardware.Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
        camera.setParameters(p);
        w = camera.getParameters().getPreviewSize().width;
        h = camera.getParameters().getPreviewSize().height;
        android.hardware.Camera.CameraInfo i = new android.hardware.Camera.CameraInfo();
        android.hardware.Camera.getCameraInfo(id, i);
        turn = i.orientation; // so that it is right for a device that stands the way it was made; the program does the rest
        nowhere = new SurfaceTexture(10);
        camera.setPreviewTexture(nowhere);
        seen = 0;
        for (int n = 0; n < 2; n++) camera.addCallbackBuffer(new byte[w * h * 3 / 2]);
        camera.setPreviewCallbackWithBuffer(this);
        camera.startPreview();
    }

    @Override public synchronized void onPreviewFrame(byte[] b, android.hardware.Camera k) {
        if (k != camera || b == null) return;
        byte[] free = last;
        last = b;
        seen++;
        if (free != null) k.addCallbackBuffer(free);
        notifyAll();
    }

    /** The last picture in red, green, blue and one that means nothing, turned. */
    private synchronized byte[] pixels() {
        byte[] out = new byte[w * h * 4];
        int wide = turn % 180 == 0 ? w : h;
        for (int y = 0; y < h; y++) {
            for (int x = 0; x < w; x++) {
                int at = w * h + (y >> 1) * w + (x & ~1), l = 298 * Math.max((last[y * w + x] & 255) - 16, 0), v = (last[at] & 255) - 128, u = (last[at + 1] & 255) - 128;
                int tx = x, ty = y;
                switch (turn) {
                    case 90: tx = h - 1 - y; ty = x; break;
                    case 180: tx = w - 1 - x; ty = h - 1 - y; break;
                    case 270: tx = y; ty = w - 1 - x; break;
                }
                int to = 4 * (ty * wide + tx);
                out[to] = part(l + 409 * v);
                out[to + 1] = part(l - 100 * u - 208 * v);
                out[to + 2] = part(l + 516 * u);
                out[to + 3] = -1;
            }
        }
        return out;
    }

    private static byte part(int v) { return (byte) Math.min(Math.max((v + 128) >> 8, 0), 255); }

    private synchronized void close() {
        if (camera != null) {
            camera.setPreviewCallbackWithBuffer(null);
            camera.stopPreview();
            camera.release();
        }
        if (nowhere != null) nowhere.release();
        camera = null;
        nowhere = null;
        last = null;
    }
}
