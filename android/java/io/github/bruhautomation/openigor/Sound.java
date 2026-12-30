package io.github.bruhautomation.openigor;

import android.content.Context;
import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioRecord;
import android.media.AudioTimestamp;
import android.media.AudioTrack;
import android.media.MediaRecorder;
import android.net.LocalSocket;
import android.os.SystemClock;
import android.system.ErrnoException;
import android.system.Os;
import android.system.OsConstants;
import android.system.StructPollfd;
import android.util.Log;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;

/** The speaker and the microphone, each with the time at which a sound is in the air. */
final class Sound {
    private static final String TAG = "openigor";
    private static final int OUT = 48000, PIECE = OUT / 50, IN = 16000, STEP = IN / 50;
    private static final long SECOND = 1_000_000_000L;

    private final Core core;
    private final AudioManager manager;
    private volatile float gain = 1;
    private volatile AudioTrack track;
    private volatile boolean may;
    /** What is wrong with the microphone, for people, or null. */
    volatile String wrong;

    Sound(Core c) {
        core = c;
        manager = (AudioManager) c.c.getSystemService(Context.AUDIO_SERVICE);
    }

    /** Looks again whether the microphone may be used. */
    void allowed() { may = IgorService.mic(core.c); }

    /** Android has a few steps only; the sound itself makes up for what is between them. */
    void volume(double v) {
        v = Math.min(Math.max(v, 0), 1);
        float g = (float) v;
        if (!manager.isVolumeFixed()) {
            int most = manager.getStreamMaxVolume(AudioManager.STREAM_MUSIC), step = (int) Math.ceil(v * most - 1e-6);
            g = step == 0 ? 0 : (float) (v * most / step);
            try {
                if (manager.getStreamVolume(AudioManager.STREAM_MUSIC) != step) manager.setStreamVolume(AudioManager.STREAM_MUSIC, step, 0);
            } catch (SecurityException e) {
                Log.w(TAG, "Android keeps the volume as it is", e);
            }
        }
        gain = g;
        AudioTrack t = track;
        if (t != null) t.setVolume(g);
    }

    /** Plays what comes, and says of each piece when it begins to be heard. */
    void play(LocalSocket s, InputStream in, OutputStream out) throws IOException {
        int least = AudioTrack.getMinBufferSize(OUT, AudioFormat.CHANNEL_OUT_STEREO, AudioFormat.ENCODING_PCM_16BIT);
        AudioTrack t = new AudioTrack(new AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MUSIC).build(),
            new AudioFormat.Builder().setSampleRate(OUT).setChannelMask(AudioFormat.CHANNEL_OUT_STEREO).setEncoding(AudioFormat.ENCODING_PCM_16BIT).build(),
            Math.max(least, 4 * 4 * PIECE), AudioTrack.MODE_STREAM, AudioManager.AUDIO_SESSION_ID_GENERATE);
        if (t.getState() != AudioTrack.STATE_INITIALIZED) throw new IOException("Android has no speaker for it");
        t.setVolume(gain);
        track = t;
        int room = t.getBufferSizeInFrames();
        byte[] b = new byte[4 * PIECE], none = new byte[4 * PIECE], at = new byte[8];
        AudioTimestamp ts = new AudioTimestamp();
        StructPollfd p = new StructPollfd();
        p.fd = s.getFileDescriptor();
        p.events = (short) OsConstants.POLLIN;
        long given = 0, asked = 0; // frames since it began to play; when the time was asked for last
        boolean plays = false, known = false;
        int quiet = 0;
        try {
            while (true) {
                p.revents = 0;
                int n;
                try { n = Os.poll(new StructPollfd[] {p}, plays ? 60 : -1); } catch (ErrnoException e) {
                    if (e.errno == OsConstants.EINTR) continue;
                    throw new IOException(e);
                }
                if (n == 0) { // Android plays only what comes after more, so a short sound is followed by silence
                    if (quiet++ == 0) {
                        for (int left = room; left > 0; left -= PIECE) given += t.write(none, 0, none.length) / 4;
                    } else if (quiet > 8) {
                        t.pause();
                        t.flush();
                        plays = known = false;
                    }
                    continue;
                }
                Wire.fill(in, b, b.length);
                quiet = 0;
                if (!plays) {
                    given = asked = 0;
                    t.play();
                    plays = true;
                }
                long first = given;
                int k = t.write(b, 0, b.length);
                if (k < 0) throw new IOException("Android's speaker said " + k);
                given += k / 4;
                long now = System.nanoTime(), heard;
                if (now - asked > SECOND / 10) {
                    asked = now;
                    known = t.getTimestamp(ts) && ts.framePosition > 0 && now - ts.nanoTime < SECOND;
                }
                if (known) heard = ts.nanoTime + (first - ts.framePosition) * SECOND / OUT;
                else heard = now + (first - (t.getPlaybackHeadPosition() & 0xffffffffL)) * SECOND / OUT + SECOND / 30;
                Wire.time(at, 0, Math.max(heard, now));
                out.write(at);
            }
        } finally {
            if (track == t) track = null;
            t.release();
        }
    }

    private static final int NONE = 20 * 50; // steps, 20 seconds of them

    /** Hears without end. While it may not or shall not, it hears nothing, at the same pace. */
    void hear(OutputStream out) throws IOException {
        AudioRecord r = null;
        AudioTimestamp ts = new AudioTimestamp();
        short[] b = new short[STEP];
        byte[] p = new byte[8 + 2 * STEP];
        long had = 0, next = System.nanoTime(), again = 0;
        int none = 0, most = NONE; // the steps without any sound, and how many of them are too many
        allowed();
        try {
            while (true) {
                boolean on = may && !core.muted();
                if (!on && r != null) {
                    r.release();
                    r = null;
                    next = System.nanoTime();
                }
                if (on && r == null && SystemClock.elapsedRealtime() >= again) {
                    r = open();
                    had = 0;
                    if (r == null) again = SystemClock.elapsedRealtime() + 3000;
                    wrong(r == null ? "Another app has it, or Android refuses it" : null);
                } else if (!may) wrong("Not allowed");
                if (r != null) {
                    int k = 0;
                    while (k < STEP) {
                        int n = r.read(b, k, STEP - k);
                        if (n <= 0) break;
                        k += n;
                    }
                    if (k < STEP) {
                        r.release();
                        r = null;
                        again = SystemClock.elapsedRealtime() + 1000;
                        next = System.nanoTime();
                        continue;
                    }
                    int any = 0;
                    for (short v : b) any |= v;
                    if (any != 0) {
                        none = 0;
                        most = NONE;
                    } else if (++none >= most) {
                        // No room is as silent as this. A recording can get stuck so, for good; a new one hears
                        // again. Where it does not, somebody turned the microphone off: try less and less often.
                        Log.i(TAG, "The microphone gives nothing but silence, so it is opened anew");
                        r.release();
                        r = null;
                        none = 0;
                        most = Math.min(most * 2, 32 * NONE);
                        next = System.nanoTime();
                        continue;
                    }
                    had += STEP;
                    long now = System.nanoTime(), at = now;
                    if (r.getTimestamp(ts, AudioTimestamp.TIMEBASE_MONOTONIC) == AudioRecord.SUCCESS) at = ts.nanoTime + (had - ts.framePosition) * SECOND / IN;
                    Wire.time(p, 0, Math.min(at, now));
                    for (int i = 0; i < STEP; i++) {
                        p[8 + 2 * i] = (byte) b[i];
                        p[9 + 2 * i] = (byte) (b[i] >> 8);
                    }
                } else {
                    next += SECOND / 50;
                    long left = next - System.nanoTime();
                    if (left > 0) SystemClock.sleep(left / 1_000_000 + 1);
                    java.util.Arrays.fill(p, (byte) 0);
                    Wire.time(p, 0, System.nanoTime());
                }
                out.write(p);
            }
        } finally {
            if (r != null) r.release();
        }
    }

    private void wrong(String now) {
        if (java.util.Objects.equals(now, wrong)) return;
        wrong = now;
        core.facts();
    }

    private AudioRecord open() {
        try {
            int least = AudioRecord.getMinBufferSize(IN, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT);
            AudioRecord r = new AudioRecord(MediaRecorder.AudioSource.VOICE_RECOGNITION, IN, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, Math.max(least, IN / 5 * 2));
            if (r.getState() == AudioRecord.STATE_INITIALIZED) {
                r.startRecording();
                if (r.getRecordingState() == AudioRecord.RECORDSTATE_RECORDING) return r;
            }
            r.release();
        } catch (RuntimeException e) {
            Log.w(TAG, "The microphone could not be opened", e);
        }
        return null;
    }
}
