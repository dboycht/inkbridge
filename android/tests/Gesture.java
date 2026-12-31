package com.inkbridge.gesturetest;

import android.app.Instrumentation;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.InputDevice;
import android.view.MotionEvent;

public class Gesture extends Instrumentation {
    private int x, y;
    private long start;
    private boolean draw;

    @Override public void onCreate(Bundle args) {
        x = Integer.parseInt(args.getString("x"));
        y = Integer.parseInt(args.getString("y"));
        draw = args.getString("draw").equals("yes");
        start();
    }

    private void send(int action, int... points) {
        int n = points.length;
        MotionEvent.PointerProperties[] p = new MotionEvent.PointerProperties[n];
        MotionEvent.PointerCoords[] c = new MotionEvent.PointerCoords[n];
        for (int i = 0; i < n; i++) {
            p[i] = new MotionEvent.PointerProperties();
            p[i].id = 2 + i;
            p[i].toolType = MotionEvent.TOOL_TYPE_FINGER;
            c[i] = new MotionEvent.PointerCoords();
            c[i].x = points[i];
            c[i].y = y;
            c[i].pressure = 1;
            c[i].size = 1;
        }
        MotionEvent ev = MotionEvent.obtain(start, SystemClock.uptimeMillis(), action, n, p, c,
            0, 0, 1, 1, 0, 0, InputDevice.SOURCE_TOUCHSCREEN, 0);
        if (!getUiAutomation().injectInputEvent(ev, true)) throw new AssertionError();
        ev.recycle();
        SystemClock.sleep(50);
    }

    @Override public void onStart() {
        getUiAutomation();
        start = SystemClock.uptimeMillis();
        int d = x / 4;
        int a = x - d, b = x + d;
        send(MotionEvent.ACTION_DOWN, draw ? a - d : a);
        if (draw) send(MotionEvent.ACTION_MOVE, a);
        send(MotionEvent.ACTION_POINTER_DOWN | (1 << MotionEvent.ACTION_POINTER_INDEX_SHIFT), a, b);
        int dx = draw ? -d : d;
        send(MotionEvent.ACTION_MOVE, a + dx, b + dx);
        send(MotionEvent.ACTION_POINTER_UP | (1 << MotionEvent.ACTION_POINTER_INDEX_SHIFT), a + dx, b + dx);
        send(MotionEvent.ACTION_MOVE, x + d);
        send(MotionEvent.ACTION_UP, x + d);
        finish(-1, new Bundle());
    }
}
