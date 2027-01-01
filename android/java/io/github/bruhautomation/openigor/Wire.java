package io.github.bruhautomation.openigor;

import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;

/** Reading and writing what goes to the program and back: numbers are little-endian. */
final class Wire {
    static void fill(InputStream in, byte[] b, int n) throws IOException {
        for (int at = 0; at < n; ) {
            int k = in.read(b, at, n - at);
            if (k < 0) throw new EOFException("the program is gone");
            at += k;
        }
    }

    static int number(byte[] b, int at) {
        return b[at] & 255 | (b[at + 1] & 255) << 8 | (b[at + 2] & 255) << 16 | (b[at + 3] & 255) << 24;
    }

    static void number(byte[] b, int at, int v) { for (int i = 0; i < 4; i++) b[at + i] = (byte) (v >> 8 * i); }

    static void time(byte[] b, int at, long v) { for (int i = 0; i < 8; i++) b[at + i] = (byte) (v >> 8 * i); }

    private Wire() {}
}
