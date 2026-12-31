package com.inkbridge.android;

import android.annotation.SuppressLint;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewConfiguration;

// This view is created in Java so the input listener is always available.
@SuppressLint("ViewConstructor")
final class ProjectionView extends View {
    interface Listener {
        void onInput(String kind, float x, float y);
        void onOpenSettings();
    }

    private enum Mode { IDLE, PENDING, DRAW, PAN }

    private final Listener listener;
    private final Paint paint = new Paint(Paint.FILTER_BITMAP_FLAG);
    private final RectF desktop = new RectF();
    private final int slop, doubleSlop;
    private Bitmap frame;
    private int scale = 2;
    private Mode mode = Mode.IDLE;
    private int first, second;
    private float startX, startY, centerX, centerY, tapX, tapY;
    private long lastTap = -1;

    ProjectionView(Context context, Listener listener) {
        super(context);
        this.listener = listener;
        setClickable(true);
        setContentDescription(context.getString(R.string.canvas));
        ViewConfiguration config = ViewConfiguration.get(context);
        slop = config.getScaledTouchSlop();
        doubleSlop = config.getScaledDoubleTapSlop();
    }

    void setFrame(Bitmap bitmap) {
        boolean changed = frame == null || bitmap == null
                || frame.getWidth() != bitmap.getWidth() || frame.getHeight() != bitmap.getHeight();
        frame = bitmap;
        if (changed) layoutDesktop(false);
        invalidate();
    }

    void setScale(int value) {
        int next = Math.max(1, Math.min(4, value));
        if (scale == next) return;
        scale = next;
        layoutDesktop(true);
        invalidate();
    }

    @Override protected void onSizeChanged(int w, int h, int oldW, int oldH) {
        layoutDesktop(false);
    }

    private void layoutDesktop(boolean keepCenter) {
        cancelGesture();
        if (frame == null || getWidth() == 0 || getHeight() == 0) {
            desktop.setEmpty();
            return;
        }
        float cx = getWidth() / 2f, cy = getHeight() / 2f;
        float u = keepCenter && !desktop.isEmpty() ? (cx - desktop.left) / desktop.width() : .5f;
        float v = keepCenter && !desktop.isEmpty() ? (cy - desktop.top) / desktop.height() : .5f;
        float factor = scale * Math.min((float) getWidth() / frame.getWidth(),
                (float) getHeight() / frame.getHeight());
        desktop.set(0, 0, frame.getWidth() * factor, frame.getHeight() * factor);
        position(cx - u * desktop.width(), cy - v * desktop.height());
    }

    private static float bound(float origin, float space) {
        return space >= 0 ? space / 2 : Math.max(space, Math.min(0, origin));
    }

    private void position(float left, float top) {
        desktop.offsetTo(bound(left, getWidth() - desktop.width()),
                bound(top, getHeight() - desktop.height()));
    }

    String visibleArea() {
        if (desktop.isEmpty()) return "\u2014";
        int w = Math.min(frame.getWidth(), Math.round(frame.getWidth() * (getWidth() / desktop.width())));
        int h = Math.min(frame.getHeight(), Math.round(frame.getHeight() * (getHeight() / desktop.height())));
        return w + " \u00d7 " + h + " px";
    }

    @Override protected void onDraw(Canvas canvas) {
        if (frame != null && !desktop.isEmpty()) canvas.drawBitmap(frame, null, desktop, paint);
    }

    private static float axis(float point, float origin, float size) {
        return Math.max(0, Math.min(1, (point - origin) / size));
    }

    private void input(String kind, float x, float y) {
        listener.onInput(kind, axis(x, desktop.left, desktop.width()),
                axis(y, desktop.top, desktop.height()));
    }

    void cancelGesture() {
        boolean release = mode == Mode.DRAW;
        mode = Mode.IDLE;
        lastTap = -1;
        if (release) listener.onInput("cancel", 0, 0);
    }

    @Override public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (!focused) cancelGesture();
    }

    @Override protected void onDetachedFromWindow() {
        cancelGesture();
        super.onDetachedFromWindow();
    }

    @Override public boolean performClick() {
        super.performClick();
        listener.onOpenSettings();
        return true;
    }

    @Override public boolean onTouchEvent(MotionEvent event) {
        int action = event.getActionMasked();
        if (action == MotionEvent.ACTION_DOWN) {
            if (mode != Mode.IDLE) cancelGesture();
            first = event.getPointerId(0);
            startX = event.getX();
            startY = event.getY();
            if (event.getEventTime() - lastTap > ViewConfiguration.getDoubleTapTimeout()
                    || Math.hypot(startX - tapX, startY - tapY) > doubleSlop) lastTap = -1;
            mode = Mode.PENDING;
            return true;
        }
        // After a multi-touch release, ignore all pointers until a fresh DOWN.
        if (mode == Mode.IDLE) return true;
        int a = event.findPointerIndex(first);
        if (a < 0 || action == MotionEvent.ACTION_CANCEL || action == MotionEvent.ACTION_POINTER_UP
                || event.getPointerCount() > 2) {
            cancelGesture();
            return true;
        }
        float x = event.getX(a), y = event.getY(a);
        if (action == MotionEvent.ACTION_POINTER_DOWN) {
            cancelGesture();
            int b = event.getActionIndex();
            second = event.getPointerId(b);
            centerX = (x + event.getX(b)) / 2;
            centerY = (y + event.getY(b)) / 2;
            mode = Mode.PAN;
        } else if (mode == Mode.PAN) {
            int b = event.findPointerIndex(second);
            if (b < 0) {
                cancelGesture();
                return true;
            }
            float cx = (x + event.getX(b)) / 2, cy = (y + event.getY(b)) / 2;
            position(desktop.left + cx - centerX, desktop.top + cy - centerY);
            centerX = cx;
            centerY = cy;
            invalidate();
        } else if (action == MotionEvent.ACTION_MOVE || action == MotionEvent.ACTION_UP) {
            if (mode == Mode.PENDING && Math.hypot(x - startX, y - startY) > slop) {
                lastTap = -1;
                if (!desktop.contains(startX, startY)) {
                    cancelGesture();
                    return true;
                }
                mode = Mode.DRAW;
                input("down", startX, startY);
            }
            if (mode == Mode.DRAW) {
                boolean up = action == MotionEvent.ACTION_UP;
                if (up) mode = Mode.IDLE;
                input(up ? "up" : "move", x, y);
            } else if (mode == Mode.PENDING && action == MotionEvent.ACTION_UP) {
                mode = Mode.IDLE;
                if (event.getEventTime() - event.getDownTime() > ViewConfiguration.getDoubleTapTimeout()) {
                    lastTap = -1;
                } else if (lastTap >= 0) {
                    lastTap = -1;
                    performClick();
                } else {
                    lastTap = event.getEventTime();
                    tapX = startX;
                    tapY = startY;
                }
            }
        }
        return true;
    }
}
