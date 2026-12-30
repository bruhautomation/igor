package io.github.bruhautomation.openigor;

import android.content.Context;
import android.opengl.GLES20;
import android.opengl.GLSurfaceView;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;

import javax.microedition.khronos.egl.EGLConfig;
import javax.microedition.khronos.opengles.GL10;

/** Shows the picture on the whole of the screen, turned by the graphics chip. */
final class Glass extends GLSurfaceView implements GLSurfaceView.Renderer {
    // The corners, clockwise from the top left: on the glass, and in the picture.
    private static final float[] AT = {-1, 1, 1, 1, 1, -1, -1, -1}, IN = {0, 0, 1, 0, 1, 1, 0, 1};

    private final int[] has = new int[2];
    private final FloatBuffer at = floats(), in = floats();
    private int program, texture, turned = -1;
    /** How far Android has turned the page, in degrees clockwise. */
    volatile int page;
    volatile boolean dark;

    Glass(Context c) {
        super(c);
        setEGLContextClientVersion(2);
        setEGLConfigChooser(8, 8, 8, 0, 0, 0);
        setPreserveEGLContextOnPause(true);
        setRenderer(this);
        setRenderMode(RENDERMODE_WHEN_DIRTY);
        at.put(AT).position(0);
    }

    private static FloatBuffer floats() { return ByteBuffer.allocateDirect(32).order(ByteOrder.nativeOrder()).asFloatBuffer(); }

    @Override public void onSurfaceCreated(GL10 gl, EGLConfig c) {
        has[0] = has[1] = 0;
        turned = -1;
        program = GLES20.glCreateProgram();
        add(GLES20.GL_VERTEX_SHADER, "attribute vec4 at; attribute vec2 in_; varying vec2 p; void main() { gl_Position = at; p = in_; }");
        add(GLES20.GL_FRAGMENT_SHADER, "precision highp float; varying vec2 p; uniform sampler2D t; void main() { gl_FragColor = vec4(texture2D(t, p).rgb, 1.0); }");
        GLES20.glBindAttribLocation(program, 0, "at");
        GLES20.glBindAttribLocation(program, 1, "in_");
        GLES20.glLinkProgram(program);
        int[] t = new int[1];
        GLES20.glGenTextures(1, t, 0);
        texture = t[0];
        GLES20.glBindTexture(GLES20.GL_TEXTURE_2D, texture);
        GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D, GLES20.GL_TEXTURE_MIN_FILTER, GLES20.GL_LINEAR);
        GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D, GLES20.GL_TEXTURE_MAG_FILTER, GLES20.GL_LINEAR);
        GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D, GLES20.GL_TEXTURE_WRAP_S, GLES20.GL_CLAMP_TO_EDGE);
        GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D, GLES20.GL_TEXTURE_WRAP_T, GLES20.GL_CLAMP_TO_EDGE);
    }

    private void add(int kind, String text) {
        int s = GLES20.glCreateShader(kind);
        GLES20.glShaderSource(s, text);
        GLES20.glCompileShader(s);
        GLES20.glAttachShader(program, s);
    }

    @Override public void onSurfaceChanged(GL10 gl, int w, int h) {
        GLES20.glViewport(0, 0, w, h);
        // The first picture on a new surface can arrive with its lower part missing (seen on Android 16, in the
        // emulator), and on a clock the next one may be a minute away.
        for (int ms : new int[] {100, 400, 1500}) postDelayed(this::requestRender, ms);
    }

    @Override public void onDrawFrame(GL10 gl) {
        Core c = IgorService.core;
        GLES20.glBindTexture(GLES20.GL_TEXTURE_2D, texture);
        int turn = c == null ? -1 : c.picture.take(has);
        GLES20.glClearColor(0, 0, 0, 1);
        GLES20.glClear(GLES20.GL_COLOR_BUFFER_BIT);
        if (turn < 0 || dark) return;
        int by = ((turn - page) / 90 % 4 + 4) % 4;
        if (by != turned) {
            in.position(0);
            for (int i = 0; i < 4; i++) in.put(IN, (i + 4 - by) % 4 * 2, 2);
            in.position(0);
            turned = by;
        }
        GLES20.glUseProgram(program);
        GLES20.glEnableVertexAttribArray(0);
        GLES20.glEnableVertexAttribArray(1);
        GLES20.glVertexAttribPointer(0, 2, GLES20.GL_FLOAT, false, 0, at);
        GLES20.glVertexAttribPointer(1, 2, GLES20.GL_FLOAT, false, 0, in);
        GLES20.glDrawArrays(GLES20.GL_TRIANGLE_FAN, 0, 4);
    }
}
