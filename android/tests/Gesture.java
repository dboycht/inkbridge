package com.inkbridge.gesturetest;

import android.app.Instrumentation;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.InputDevice;
import android.view.MotionEvent;

public class Gesture extends Instrumentation {
    private int x, y;
    private long start;
    private String draw;

    @Override public void onCreate(Bundle args) {
        x = Integer.parseInt(args.getString("x"));
        y = Integer.parseInt(args.getString("y"));
        draw = args.getString("draw");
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

    private void sendCurve() {
        send(MotionEvent.ACTION_DOWN, x);
        MotionEvent.PointerProperties pointer = new MotionEvent.PointerProperties();
        pointer.id = 2;
        pointer.toolType = MotionEvent.TOOL_TYPE_FINGER;
        MotionEvent.PointerCoords point = new MotionEvent.PointerCoords();
        point.x = x + 30;
        point.y = y + 20;
        point.pressure = 1;
        point.size = 1;
        MotionEvent.PointerCoords[] points = {point};
        long now = SystemClock.uptimeMillis();
        MotionEvent event = MotionEvent.obtain(start, now - 16, MotionEvent.ACTION_MOVE, 1,
                new MotionEvent.PointerProperties[]{pointer}, points, 0, 0, 1, 1, 0, 0,
                InputDevice.SOURCE_TOUCHSCREEN, 0);
        point.x = x + 60;
        point.y = y + 46;
        event.addBatch(now - 8, points, 0);
        point.x = x + 90;
        point.y = y + 20;
        event.addBatch(now, points, 0);
        if (!getUiAutomation().injectInputEvent(event, true)) throw new AssertionError();
        event.recycle();
        SystemClock.sleep(50);
        send(MotionEvent.ACTION_UP, x + 120);
    }

    @Override public void onStart() {
        getUiAutomation();
        start = SystemClock.uptimeMillis();
        if (draw.equals("curve")) {
            sendCurve();
            finish(-1, new Bundle());
            return;
        }
        int d = x / 4;
        int a = x - d, b = x + d;
        boolean startDrawing = draw.equals("yes");
        send(MotionEvent.ACTION_DOWN, startDrawing ? a - d : a);
        if (startDrawing) send(MotionEvent.ACTION_MOVE, a);
        send(MotionEvent.ACTION_POINTER_DOWN | (1 << MotionEvent.ACTION_POINTER_INDEX_SHIFT), a, b);
        int dx = startDrawing ? -d : d;
        send(MotionEvent.ACTION_MOVE, a + dx, b + dx);
        send(MotionEvent.ACTION_POINTER_UP | (1 << MotionEvent.ACTION_POINTER_INDEX_SHIFT), a + dx, b + dx);
        send(MotionEvent.ACTION_MOVE, x + d);
        send(MotionEvent.ACTION_UP, x + d);
        finish(-1, new Bundle());
    }
}
