package io.github.bruhautomation.openigor;

import android.opengl.GLES20;

import java.io.FileDescriptor;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.nio.channels.FileChannel;

/** The picture as the program drew it last, and what of it is not on the glass yet. */
final class Picture {
    private static final long UNSEEN = 500; // while nobody sees it, that many ms go by between two pictures

    private ByteBuffer pix;
    private int w, h, turn;
    private int from, to; // the lines that are new
    private boolean owed; // the program waits for this one to be taken
    private Glass glass;

    synchronized void glass(Glass g) {
        glass = g;
        if (g != null && w > 0) g.requestRender();
    }

    void serve(InputStream in, OutputStream out, FileDescriptor memory, int pixels) throws IOException {
        ByteBuffer b;
        if (memory != null) {
            try (FileInputStream f = new FileInputStream(memory)) {
                b = f.getChannel().map(FileChannel.MapMode.READ_ONLY, 0, 4L * pixels);
            }
        } else {
            b = ByteBuffer.allocateDirect(4 * pixels);
        }
        synchronized (this) {
            pix = b;
            w = h = from = to = 0;
        }
        byte[] n = new byte[20], some = new byte[64 << 10];
        while (true) {
            Wire.fill(in, n, 20);
            int nw = Wire.number(n, 0), nh = Wire.number(n, 4), y0 = Wire.number(n, 12), y1 = Wire.number(n, 16);
            if (nw <= 0 || nh <= 0 || (long) nw * nh != pixels || y0 < 0 || y1 < y0 || y1 > nh) throw new IOException("a picture of " + nw + " by " + nh);
            if (memory == null) {
                ByteBuffer at = b.duplicate();
                at.position(4 * nw * y0);
                for (int left = 4 * nw * (y1 - y0); left > 0; ) {
                    int k = Math.min(left, some.length);
                    Wire.fill(in, some, k);
                    at.put(some, 0, k);
                    left -= k;
                }
            }
            synchronized (this) {
                if (nw != w || nh != h) {
                    y0 = 0;
                    y1 = nh;
                    from = to = 0;
                }
                w = nw;
                h = nh;
                turn = Wire.number(n, 8);
                if (y1 > y0) {
                    from = to > from ? Math.min(from, y0) : y0;
                    to = Math.max(to, y1);
                }
                owed = true;
                if (glass != null) glass.requestRender();
                long until = System.nanoTime() + UNSEEN * 1_000_000;
                try {
                    for (long left; owed && (left = (until - System.nanoTime()) / 1_000_000) > 0; ) wait(left);
                } catch (InterruptedException e) {
                    return;
                }
                owed = false;
            }
            out.write(1);
        }
    }

    /**
     * Puts what is new into the texture that is bound, which was last given as {width, height}, and tells the
     * program to go on. Gives how far the picture is turned, or -1 when there is none.
     */
    synchronized int take(int[] has) {
        if (pix == null || w == 0) return -1;
        ByteBuffer b = pix.duplicate();
        if (has[0] != w || has[1] != h) {
            b.position(0);
            GLES20.glTexImage2D(GLES20.GL_TEXTURE_2D, 0, GLES20.GL_RGBA, w, h, 0, GLES20.GL_RGBA, GLES20.GL_UNSIGNED_BYTE, b);
            has[0] = w;
            has[1] = h;
        } else if (to > from) {
            b.position(4 * w * from);
            GLES20.glTexSubImage2D(GLES20.GL_TEXTURE_2D, 0, 0, from, w, to - from, GLES20.GL_RGBA, GLES20.GL_UNSIGNED_BYTE, b);
        }
        from = to = 0;
        if (owed) {
            owed = false;
            notifyAll();
        }
        return turn;
    }
}
