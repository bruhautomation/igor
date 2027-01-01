package io.github.bruhautomation.igor;

import android.app.Activity;
import android.app.ActivityManager;
import android.content.Context;
import android.content.Intent;
import android.content.res.Configuration;
import android.os.Build;
import android.os.Bundle;
import android.util.Log;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.Surface;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;

/** The panel, on all of the screen: it shows what the program draws, and tells it where the fingers are. */
public final class PanelActivity extends Activity {
    private static final int DOWN = 0, MOVE = 1, UP = 2, LOST = 3;

    Glass glass;
    private final Runnable joins = this::join;
    private boolean asked; // to stay in front; Android asks the person, and once is enough
    private int waits;

    static Intent open(Context c) {
        return new Intent(c, PanelActivity.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP);
    }

    @SuppressWarnings("deprecation")
    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        if (Build.VERSION.SDK_INT >= 28) {
            WindowManager.LayoutParams p = getWindow().getAttributes();
            p.layoutInDisplayCutoutMode = Build.VERSION.SDK_INT >= 30 ? WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS : WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES;
            getWindow().setAttributes(p);
        }
        glass = new Glass(this);
        setContentView(glass);
        glass.setOnTouchListener((v, e) -> { fingers(e); return true; });
        turned();
    }

    @Override protected void onResume() {
        super.onResume();
        if (!Prefs.met(this)) {
            startActivity(new Intent(this, SetupActivity.class));
            return;
        }
        glass.onResume();
        bare();
        IgorService.start(this);
        waits = 0;
        join();
        if (!Prefs.demo(this)) Updates.maybeAsk(this);
    }

    /** The service makes the core a moment after it was asked to start. */
    private void join() {
        Core c = IgorService.core;
        if (c == null) {
            if (waits++ < 100) glass.postDelayed(joins, 50);
            return;
        }
        if (isDestroyed()) return;
        c.panel(this);
        if (c.measure()) c.again();
        light();
        front();
    }

    @Override protected void onPause() {
        glass.removeCallbacks(joins);
        glass.onPause();
        super.onPause();
    }

    @Override protected void onStop() {
        Core c = IgorService.core;
        if (c != null && c.panel() == this) c.panel(null);
        if (Prefs.demo(this)) { // it ends when it is left; the app then opens with its first page again
            Prefs.of(this).edit().putBoolean("met", false).putBoolean("demo", false).apply();
            if (c != null) c.again();
        }
        super.onStop();
    }

    @Override public void onConfigurationChanged(Configuration to) {
        super.onConfigurationChanged(to);
        turned();
        Core c = IgorService.core;
        if (c != null && c.measure()) c.again(); // a screen that folds
    }

    @Override public void onWindowFocusChanged(boolean has) {
        super.onWindowFocusChanged(has);
        if (has) bare();
    }

    @SuppressWarnings("deprecation")
    private int rotation() { return getWindowManager().getDefaultDisplay().getRotation(); }

    private void turned() {
        glass.page = rotation() * 90; // Surface.ROTATION_90 is 1, and so on
        glass.requestRender();
    }

    /** Nothing but the panel. */
    @SuppressWarnings("deprecation")
    private void bare() {
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            WindowInsetsController i = getWindow().getInsetsController();
            if (i != null) {
                i.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                i.hide(WindowInsets.Type.systemBars());
            }
        } else {
            getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY | View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_LAYOUT_STABLE);
        }
    }

    /** Has the screen as bright as the program wants it. */
    void light() {
        Core c = IgorService.core;
        if (c == null) return;
        boolean lit = c.lit;
        WindowManager.LayoutParams p = getWindow().getAttributes();
        // The program's levels are even steps to the eye, Android's are even steps of light.
        float to = lit ? Math.max((float) Math.pow(Math.min(Math.max(c.bright, 0), 1), 1.6), .004f) : 0;
        if (p.screenBrightness != to) {
            p.screenBrightness = to;
            getWindow().setAttributes(p);
        }
        if (lit || Prefs.dark(this)) getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON); // Android puts it out after its own time
        if (glass.dark == lit) {
            glass.dark = !lit;
            glass.requestRender();
        }
    }

    /** Keeps the panel in front, or no longer. */
    @SuppressWarnings("deprecation")
    void front() {
        boolean on = Prefs.front(this), is = ((ActivityManager) getSystemService(ACTIVITY_SERVICE)).getLockTaskModeState() != ActivityManager.LOCK_TASK_MODE_NONE;
        if (Build.VERSION.SDK_INT >= 27) {
            setShowWhenLocked(on);
            setTurnScreenOn(on);
        } else if (on) {
            getWindow().addFlags(WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED | WindowManager.LayoutParams.FLAG_TURN_SCREEN_ON);
        } else {
            getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED | WindowManager.LayoutParams.FLAG_TURN_SCREEN_ON);
        }
        try {
            if (on && !is && !asked) {
                asked = !Owner.lock(this, true);
                startLockTask();
            } else if (!on) {
                asked = false;
                if (is) stopLockTask();
                Owner.lock(this, false);
            }
        } catch (RuntimeException e) { // it is not in front at the moment, or a profile forbids it
            Log.w("igor", "The panel cannot be kept in front", e);
        }
    }

    private void fingers(MotionEvent e) {
        int i = e.getActionIndex();
        switch (e.getActionMasked()) {
            case MotionEvent.ACTION_DOWN: case MotionEvent.ACTION_POINTER_DOWN: finger(e, i, DOWN); break;
            case MotionEvent.ACTION_MOVE: for (i = 0; i < e.getPointerCount(); i++) finger(e, i, MOVE); break;
            case MotionEvent.ACTION_UP: case MotionEvent.ACTION_POINTER_UP: finger(e, i, Build.VERSION.SDK_INT >= 33 && (e.getFlags() & MotionEvent.FLAG_CANCELED) != 0 ? LOST : UP); break;
            case MotionEvent.ACTION_CANCEL: for (i = 0; i < e.getPointerCount(); i++) finger(e, i, LOST); break;
        }
    }

    /** Says where a finger is, on the panel as it was made and in the pixels that are drawn. */
    private void finger(MotionEvent e, int i, int phase) {
        Core c = IgorService.core;
        if (c == null || glass.getWidth() == 0 || glass.getHeight() == 0) return;
        float x = e.getX(i) / glass.getWidth(), y = e.getY(i) / glass.getHeight(), px = x, py = y;
        switch (rotation()) {
            case Surface.ROTATION_90: px = 1 - y; py = x; break;
            case Surface.ROTATION_180: px = 1 - x; py = 1 - y; break;
            case Surface.ROTATION_270: px = y; py = 1 - x; break;
        }
        int w = c.wide, h = c.high;
        c.say("{\"touch\":[" + e.getPointerId(i) + "," + phase + "," + Math.min(Math.max((int) (px * w), 0), w - 1) + "," + Math.min(Math.max((int) (py * h), 0), h - 1)
            + "," + e.getEventTime() * 1_000_000 + "]}");
    }

    @Override public boolean dispatchKeyEvent(KeyEvent e) {
        String name;
        switch (e.getKeyCode()) {
            case KeyEvent.KEYCODE_VOLUME_UP: name = "volume-up"; break;
            case KeyEvent.KEYCODE_VOLUME_DOWN: name = "volume-down"; break;
            default: return e.getKeyCode() == KeyEvent.KEYCODE_BACK && Prefs.front(this) || super.dispatchKeyEvent(e);
        }
        Core c = IgorService.core;
        if (c != null && e.getRepeatCount() == 0) c.say("{\"key\":\"" + name + "\",\"down\":" + (e.getAction() == KeyEvent.ACTION_DOWN) + "}");
        return true;
    }

    @SuppressWarnings("deprecation")
    @Override public void onBackPressed() { moveTaskToBack(true); }
}
