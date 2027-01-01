package com.inkbridge.android;

import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.os.SystemClock;

import java.io.BufferedInputStream;
import java.io.DataInputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URI;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;

final class RemoteSession {
    static final int HOST_FPS = 60;
    private static final int MAX_FRAME = 32 << 20;
    private static final int MAX_INPUT_QUEUE = 128;
    private static final int MAX_INPUT_BATCH = 64;

    interface Listener {
        void onDesktop(int width, int height);
        void onFrame(Frame frame, Stats stats);
        void onFailure(int message);
    }

    record Stats(double fps, double receivedFps, double mib, double decodeMs, int skipped) {
        static final Stats EMPTY = new Stats(0, 0, 0, 0, 0);
    }

    record Viewport(int x, int y, int width, int height) {}

    record Frame(Bitmap bitmap, int x, int y, int limit) {}

    record Address(int port, String key) {
        static Address parse(String input) {
            URI uri = URI.create(input.trim());
            String key = uri.getRawFragment();
            int port = uri.getPort();
            if (!"inkbridge".equalsIgnoreCase(uri.getScheme()) || !"127.0.0.1".equals(uri.getHost())
                    || uri.getRawUserInfo() != null || uri.getRawQuery() != null
                    || !uri.getRawPath().matches("/?") || key == null || !key.matches("[0-9a-f]{32}")
                    || port < 1 || port > 65535) {
                throw new IllegalArgumentException();
            }
            return new Address(port, key);
        }
    }

    private record Input(String kind, float x, float y) {}
    private record InputBatch(Viewport viewport, int fps, byte[] bytes) {}

    private final Address address;
    private final Listener listener;
    private final ArrayDeque<Input> events = new ArrayDeque<>();
    private final Object frames = new Object();
    private volatile boolean closed;
    private Socket socket;
    private Viewport viewport;
    private int fps;
    private byte[] pendingFrame;
    private int received, skipped;
    private long receivedBytes;

    RemoteSession(Address address, int fps, Listener listener) {
        this.address = address;
        this.fps = fps;
        this.listener = listener;
    }

    void start() {
        new Thread(this::open, "InkBridge USB connection").start();
    }

    void setFps(int value) {
        synchronized (events) {
            fps = value;
            events.notifyAll();
        }
    }

    void setViewport(Viewport value) {
        synchronized (events) {
            viewport = value;
            events.notifyAll();
        }
    }

    void input(String kind, float x, float y) {
        synchronized (events) {
            if (closed || socket == null) return;
            if (events.size() < MAX_INPUT_QUEUE) {
                events.addLast(new Input(kind, x, y));
                events.notifyAll();
                return;
            }
        }
        stop(R.string.input_backlog);
    }

    void close() {
        stop(0);
    }

    private void stop(int error) {
        Socket active;
        synchronized (events) {
            if (closed) return;
            closed = true;
            active = socket;
            events.clear();
            events.notifyAll();
        }
        synchronized (frames) {
            pendingFrame = null;
            frames.notifyAll();
        }
        if (active != null) {
            try {
                active.close();
            } catch (IOException ignored) {
                // Windows also releases the button when its USB input lease expires.
            }
        }
        if (error != 0) listener.onFailure(error);
    }

    private void open() {
        Socket active;
        synchronized (events) {
            if (closed) return;
            active = new Socket();
            socket = active;
        }
        boolean connected = false;
        try {
            active.connect(new InetSocketAddress("127.0.0.1", address.port()), 2500);
            active.setTcpNoDelay(true);
            active.setSoTimeout(2500);
            OutputStream output = active.getOutputStream();
            output.write(address.key().getBytes(StandardCharsets.US_ASCII));
            DataInputStream input = new DataInputStream(new BufferedInputStream(active.getInputStream(), 64 * 1024));
            if (input.readInt() != 0x49425531) throw new IOException();
            int width = input.readInt(), height = input.readInt();
            if (width <= 0 || height <= 0 || width > 65535 || height > 65535) throw new IOException();
            connected = true;
            if (closed) return;
            listener.onDesktop(width, height);
            new Thread(() -> runInput(output), "InkBridge USB input").start();
            new Thread(() -> runDecoder(width, height), "InkBridge PNG decoder").start();
            receiveVideo(input);
        } catch (IOException e) {
            stop(connected ? R.string.video_closed : R.string.connection_failed);
        }
    }

    private void runInput(OutputStream output) {
        Viewport sent = null;
        int sentFps = 0;
        try {
            while (!closed) {
                InputBatch batch = nextBatch(sent, sentFps);
                if (batch == null) return;
                output.write(batch.bytes());
                sent = batch.viewport();
                sentFps = batch.fps();
            }
        } catch (IOException | InterruptedException e) {
            stop(R.string.input_closed);
        }
    }

    private InputBatch nextBatch(Viewport sent, int sentFps) throws InterruptedException {
        synchronized (events) {
            while (!closed && viewport == null) events.wait();
            if (!closed && events.isEmpty() && viewport.equals(sent) && fps == sentFps) events.wait(350);
            if (closed) return null;
            Viewport view = viewport;
            StringBuilder json = new StringBuilder("{\"view\":{\"x\":").append(view.x())
                .append(",\"y\":").append(view.y()).append(",\"w\":").append(view.width())
                .append(",\"h\":").append(view.height()).append(",\"limit\":").append(fps)
                .append("},\"events\":[");
            for (int i = 0; i < MAX_INPUT_BATCH && !events.isEmpty(); i++) {
                Input input = events.removeFirst();
                if (i != 0) json.append(',');
                json.append("{\"kind\":\"").append(input.kind()).append("\",\"x\":").append(input.x())
                    .append(",\"y\":").append(input.y()).append('}');
            }
            byte[] body = json.append("]}").toString().getBytes(StandardCharsets.UTF_8);
            byte[] packet = ByteBuffer.allocate(Integer.BYTES + body.length).putInt(body.length).put(body).array();
            return new InputBatch(view, fps, packet);
        }
    }

    private void receiveVideo(DataInputStream input) throws IOException {
        while (!closed) {
            int size = input.readInt();
            if (size < 44 || size > MAX_FRAME) throw new IOException();
            byte[] packet = new byte[size];
            input.readFully(packet);
            synchronized (frames) {
                if (closed) return;
                received++;
                receivedBytes += size;
                if (pendingFrame != null) skipped++;
                pendingFrame = packet;
                frames.notifyAll();
            }
        }
    }

    private void runDecoder(int width, int height) {
        long sampleStart = SystemClock.elapsedRealtime();
        int decoded = 0;
        double decodeMs = 0;
        Stats stats = Stats.EMPTY;
        try {
            while (!closed) {
                byte[] packet;
                synchronized (frames) {
                    while (!closed && pendingFrame == null) frames.wait();
                    if (closed) return;
                    packet = pendingFrame;
                    pendingFrame = null;
                }
                long decodeStart = SystemClock.elapsedRealtimeNanos();
                Frame frame = decodeFrame(packet, width, height);
                decodeMs += (SystemClock.elapsedRealtimeNanos() - decodeStart) / 1e6;
                decoded++;
                long now = SystemClock.elapsedRealtime();
                double seconds = (now - sampleStart) / 1000.0;
                if (seconds >= 1) {
                    synchronized (frames) {
                        stats = new Stats(decoded / seconds, received / seconds,
                            receivedBytes / (1048576.0 * seconds), decodeMs / decoded, skipped);
                        received = skipped = 0;
                        receivedBytes = 0;
                    }
                    sampleStart = now;
                    decoded = 0;
                    decodeMs = 0;
                }
                if (!closed) listener.onFrame(frame, stats);
            }
        } catch (IOException | InterruptedException e) {
            stop(R.string.video_closed);
        }
    }

    private static Frame decodeFrame(byte[] packet, int desktopWidth, int desktopHeight) throws IOException {
        ByteBuffer header = ByteBuffer.wrap(packet);
        int type = header.getInt();
        boolean carriesLimit = type == 0x524f4932;
        int offset = carriesLimit ? 24 : 20;
        if ((!carriesLimit && type != 0x524f4931) || packet.length < offset + 24
                || header.getInt() != desktopWidth || header.getInt() != desktopHeight) throw new IOException();
        int x = header.getInt(), y = header.getInt();
        int limit = carriesLimit ? header.getInt() : HOST_FPS;
        int width = header.getInt(offset + 16), height = header.getInt(offset + 20);
        if (x < 0 || y < 0 || x >= desktopWidth || y >= desktopHeight
                || width <= 0 || height <= 0 || width > desktopWidth - x || height > desktopHeight - y
                || (long) width * height > 16 * 1024 * 1024 || header.getLong() != 0x89504e470d0a1a0aL) {
            throw new IOException();
        }
        Bitmap bitmap = BitmapFactory.decodeByteArray(packet, offset, packet.length - offset);
        if (bitmap == null) throw new IOException();
        return new Frame(bitmap, x, y, limit);
    }
}
