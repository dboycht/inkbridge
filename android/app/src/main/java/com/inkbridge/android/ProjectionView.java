package com.inkbridge.android;

import android.annotation.SuppressLint;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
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
        void onViewport(RemoteSession.Viewport viewport);
    }

    private enum Mode { IDLE, PENDING, DRAW, PAN }

    private final Listener listener;
    private final Paint paint = new Paint();
    private final RectF desktop = new RectF();
    private final RectF tile = new RectF();
    private final int slop, doubleSlop;
    private RemoteSession.Frame frame;
    private RemoteSession.Viewport viewport;
    private int sourceWidth, sourceHeight;
    private float originX, originY;
    private int scale = 2;
    private Mode mode = Mode.IDLE;
    private int first, second;
    private float startX, startY, centerX, centerY, tapX, tapY;
    private long lastTap = -1;

    ProjectionView(Context context, Listener listener) {
        super(context);
        this.listener = listener;
        paint.setFilterBitmap(false);
        setBackgroundColor(Color.BLACK);
        setClickable(true);
        ViewConfiguration config = ViewConfiguration.get(context);
        slop = config.getScaledTouchSlop();
        doubleSlop = config.getScaledDoubleTapSlop();
    }

    void setDesktop(int width, int height) {
        sourceWidth = width;
        sourceHeight = height;
        frame = null;
        setContentDescription(null);
        viewport = null;
        layoutDesktop(false);
    }

    void setFrame(RemoteSession.Frame received) {
        if (frame == null) setContentDescription(getContext().getString(R.string.canvas));
        frame = received;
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
        if (sourceWidth == 0 || sourceHeight == 0 || getWidth() == 0 || getHeight() == 0) {
            desktop.setEmpty();
            invalidate();
            return;
        }
        float cx = getWidth() / 2f, cy = getHeight() / 2f;
        float u = keepCenter && !desktop.isEmpty() ? (cx - desktop.left) / desktop.width() : .5f;
        float v = keepCenter && !desktop.isEmpty() ? (cy - desktop.top) / desktop.height() : .5f;
        desktop.set(0, 0, sourceWidth * scale, sourceHeight * scale);
        position(cx - u * desktop.width(), cy - v * desktop.height());
    }

    private static float bound(float origin, float space) {
        return space >= 0 ? space / 2 : Math.max(space, Math.min(0, origin));
    }

    private void position(float left, float top) {
        originX = bound(left, getWidth() - desktop.width());
        originY = bound(top, getHeight() - desktop.height());
        int w = Math.min(sourceWidth, (getWidth() + scale - 1) / scale);
        int h = Math.min(sourceHeight, (getHeight() + scale - 1) / scale);
        int x = Math.min(sourceWidth - w, Math.round(-originX / scale));
        int y = Math.min(sourceHeight - h, Math.round(-originY / scale));
        x = Math.max(0, x);
        y = Math.max(0, y);
        desktop.offsetTo(desktop.width() > getWidth() ? -x * scale : Math.round(originX),
                desktop.height() > getHeight() ? -y * scale : Math.round(originY));
        RemoteSession.Viewport next = new RemoteSession.Viewport(x, y, w, h);
        if (!next.equals(viewport)) {
            viewport = next;
            listener.onViewport(next);
        }
    }

    String visibleArea() {
        if (viewport == null) return "\u2014";
        return viewport.width() + " \u00d7 " + viewport.height() + " px";
    }

    @Override protected void onDraw(Canvas canvas) {
        if (frame == null || desktop.isEmpty()) return;
        Bitmap bitmap = frame.bitmap();
        float left = desktop.left + frame.x() * scale;
        float top = desktop.top + frame.y() * scale;
        tile.set(left, top, left + bitmap.getWidth() * scale, top + bitmap.getHeight() * scale);
        canvas.drawBitmap(bitmap, null, tile, paint);
    }

    private float axis(float point, float origin, int count) {
        int pixel = (int) Math.floor((point - origin) / scale);
        return Math.max(0, Math.min(count - 1, pixel)) / (float) Math.max(1, count - 1);
    }

    private void input(String kind, float x, float y) {
        listener.onInput(kind, axis(x, desktop.left, sourceWidth), axis(y, desktop.top, sourceHeight));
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
            position(originX + cx - centerX, originY + cy - centerY);
            centerX = cx;
            centerY = cy;
            invalidate();
        } else if (action == MotionEvent.ACTION_MOVE || action == MotionEvent.ACTION_UP) {
            if (mode == Mode.PENDING && Math.hypot(x - startX, y - startY) > slop) {
                lastTap = -1;
                if (frame == null || !tile.contains(startX, startY)) {
                    cancelGesture();
                    return true;
                }
                mode = Mode.DRAW;
                input("down", startX, startY);
            }
            if (mode == Mode.DRAW) {
                boolean up = action == MotionEvent.ACTION_UP;
                for (int i = 0; i < event.getHistorySize(); i++) {
                    input("move", event.getHistoricalX(a, i), event.getHistoricalY(a, i));
                }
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
