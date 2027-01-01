package com.inkbridge.android;

import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.os.SystemClock;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.Proxy;
import java.net.URI;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

final class RemoteSession {
    static final int HOST_FPS = 60;
    private static final int FRAME_HEADER = 20;
    private static final int MAX_FRAME = 52 * 1024 * 1024;
    // The host replaces its current session on every connect. Finish older handshakes first.
    private static final ExecutorService CONNECTS = Executors.newSingleThreadExecutor();

    interface Listener {
        void onDesktop(int width, int height);
        void onFrame(Frame frame, Stats stats);
        void onFailure(int message);
    }

    record Stats(double fps, double mib, double decodeMs) {
        static final Stats EMPTY = new Stats(0, 0, 0);
    }

    record Viewport(int x, int y, int width, int height) {
        String query() {
            return "x=" + x + "&y=" + y + "&w=" + width + "&h=" + height;
        }
    }

    record Frame(Bitmap bitmap, int x, int y) {}

    private record Desktop(String key, int width, int height) {}

    private static final class IncompatibleHost extends IOException {}

    record Address(URI origin, String key) {
        static Address parse(String input) {
            URI uri = URI.create(input.trim());
            String host = uri.getHost();
            int port = uri.getPort();
            String key = uri.getRawFragment();
            if (!"http".equalsIgnoreCase(uri.getScheme()) || host == null ||
                uri.getRawUserInfo() != null || uri.getRawQuery() != null ||
                !uri.getRawPath().matches("/?") || key == null || !key.matches("[0-9a-f]{32}") ||
                port < 1 || port > 65535 || !isLocalIPv4(host)) {
                throw new IllegalArgumentException();
            }
            return new Address(URI.create("http://" + host + ":" + port), key);
        }

        private static boolean isLocalIPv4(String host) {
            if (!host.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}")) return false;
            String[] parts = host.split("\\.");
            for (String part : parts) {
                if (Integer.parseInt(part) > 255 || (part.length() > 1 && part.startsWith("0"))) {
                    return false;
                }
            }
            int a = Integer.parseInt(parts[0]);
            int b = Integer.parseInt(parts[1]);
            return a == 10 || a == 127 || (a == 172 && b >= 16 && b <= 31) ||
                (a == 192 && b == 168) || (a == 169 && b == 254);
        }
    }

    private record Input(String kind, float x, float y) {}

    private final Address address;
    private final Listener listener;
    private final ArrayDeque<Input> events = new ArrayDeque<>();
    private volatile int fps;
    private volatile boolean closed;
    private String sessionKey;
    private Viewport viewport;

    RemoteSession(Address address, int fps, Listener listener) {
        this.address = address;
        this.fps = fps;
        this.listener = listener;
    }

    void start() {
        CONNECTS.execute(this::open);
    }

    void setFps(int fps) {
        this.fps = fps;
    }

    void setViewport(Viewport value) {
        synchronized (events) {
            viewport = value;
            events.notifyAll();
        }
    }

    void input(String kind, float x, float y) {
        synchronized (events) {
            if (closed || sessionKey == null) return;
            if (kind.equals("move") && events.peekLast() != null && events.peekLast().kind.equals("move")) {
                events.removeLast();
            }
            if (events.size() < 128) {
                events.addLast(new Input(kind, x, y));
                events.notifyAll();
                return;
            }
        }
        stop(R.string.network_slow);
    }

    void close() {
        stop(0);
    }

    private void stop(int error) {
        String key;
        synchronized (events) {
            if (closed) return;
            closed = true;
            key = sessionKey;
            events.clear();
            events.notifyAll();
        }
        if (key != null) new Thread(() -> disconnect(key), "InkBridge disconnect").start();
        if (error != 0) listener.onFailure(error);
    }

    private void open() {
        if (closed) return;
        try {
            Desktop desktop = connect();
            String key = desktop.key();
            boolean connected;
            synchronized (events) {
                connected = !closed;
                if (connected) sessionKey = key;
            }
            if (!connected) {
                disconnect(key);
                return;
            }
            listener.onDesktop(desktop.width(), desktop.height());
            new Thread(() -> runInput(key), "InkBridge input").start();
            new Thread(() -> runVideo(desktop), "InkBridge video").start();
        } catch (IncompatibleHost e) {
            stop(R.string.update_host);
        } catch (IOException e) {
            stop(R.string.connection_failed);
        }
    }

    private void runInput(String key) {
        try {
            while (!closed) {
                String batch = nextBatch();
                if (closed) return;
                HttpURLConnection request = request("/input", "POST", key, 1500);
                try {
                    byte[] body = batch.getBytes(StandardCharsets.UTF_8);
                    request.setDoOutput(true);
                    request.setFixedLengthStreamingMode(body.length);
                    try (OutputStream output = request.getOutputStream()) {
                        output.write(body);
                    }
                    if (request.getResponseCode() != 204) throw new IOException();
                } finally {
                    request.disconnect();
                }
            }
        } catch (IOException | InterruptedException e) {
            stop(R.string.input_closed);
        }
    }

    private String nextBatch() throws InterruptedException {
        synchronized (events) {
            if (events.isEmpty() && !closed) events.wait(350);
            StringBuilder batch = new StringBuilder("[");
            for (int i = 0; i < 64 && !events.isEmpty(); i++) {
                Input input = events.removeFirst();
                if (i != 0) batch.append(',');
                batch.append("{\"kind\":\"").append(input.kind).append("\"")
                    .append(",\"x\":").append(input.x)
                    .append(",\"y\":").append(input.y).append('}');
            }
            return batch.append(']').toString();
        }
    }

    private Desktop connect() throws IOException {
        HttpURLConnection request = request("/connect", "POST", address.key, 2500);
        request.setRequestProperty("X-InkBridge-Video", "roi1");
        try {
            int status = request.getResponseCode();
            if (status == 501) throw new IncompatibleHost();
            if (status != 200) throw new IOException();
            String key = new String(read(request, 64), StandardCharsets.US_ASCII);
            if (!key.matches("[0-9a-f]{32}")) throw new IOException();
            String size = request.getHeaderField("X-InkBridge-Desktop");
            if (size == null || !size.matches("[1-9][0-9]{0,4},[1-9][0-9]{0,4}")) {
                disconnect(key);
                throw new IncompatibleHost();
            }
            String[] dimensions = size.split(",");
            return new Desktop(key, Integer.parseInt(dimensions[0]), Integer.parseInt(dimensions[1]));
        } finally {
            request.disconnect();
        }
    }

    private void runVideo(Desktop desktop) {
        String sequence = "0";
        long sampleStart = SystemClock.elapsedRealtime();
        int count = 0;
        long bytes = 0;
        double decodeMs = 0;
        Stats stats = Stats.EMPTY;
        try {
            while (!closed) {
                Viewport view;
                synchronized (events) {
                    while (viewport == null && !closed) events.wait();
                    if (closed) return;
                    view = viewport;
                }
                long started = SystemClock.elapsedRealtime();
                HttpURLConnection request = request("/region?" + view.query() + "&after=" + sequence,
                    "GET", desktop.key(), 2500);
                byte[] packet = null;
                boolean complete = false;
                try {
                    int status = request.getResponseCode();
                    if (status == 200) {
                        sequence = request.getHeaderField("X-InkBridge-Frame");
                        if (sequence == null || !sequence.matches("[0-9]{1,20}")) throw new IOException();
                        packet = read(request, MAX_FRAME);
                    } else if (status == 204) {
                        request.getInputStream().close();
                    } else {
                        throw new IOException();
                    }
                    complete = true;
                } finally {
                    if (!complete) request.disconnect();
                }
                if (closed) return;
                Frame frame = null;
                if (packet != null) {
                    long decodeStart = SystemClock.elapsedRealtimeNanos();
                    frame = decodeFrame(packet, desktop, view);
                    decodeMs += (SystemClock.elapsedRealtimeNanos() - decodeStart) / 1e6;
                    count++;
                    bytes += packet.length;
                }
                long now = SystemClock.elapsedRealtime();
                double seconds = (now - sampleStart) / 1000.0;
                boolean sampled = seconds >= 1;
                if (sampled) {
                    stats = new Stats(count / seconds, bytes / (1048576.0 * seconds), decodeMs / Math.max(1, count));
                    sampleStart = now;
                    count = 0;
                    bytes = 0;
                    decodeMs = 0;
                }
                if (!closed && (frame != null || sampled)) listener.onFrame(frame, stats);
                long delay = (1000 + fps - 1) / fps - (SystemClock.elapsedRealtime() - started);
                if (delay > 0) Thread.sleep(delay);
            }
        } catch (IOException | InterruptedException e) {
            stop(R.string.video_closed);
        }
    }

    private static Frame decodeFrame(byte[] packet, Desktop desktop, Viewport view) throws IOException {
        if (packet.length < FRAME_HEADER + 24) throw new IOException();
        ByteBuffer header = ByteBuffer.wrap(packet);
        if (header.getInt() != 0x524f4931 || header.getInt() != desktop.width()
                || header.getInt() != desktop.height()) throw new IOException();
        int x = header.getInt(), y = header.getInt();
        int w = Math.min(view.width(), desktop.width()), h = Math.min(view.height(), desktop.height());
        if (x != Math.min(view.x(), desktop.width() - w) || y != Math.min(view.y(), desktop.height() - h)
                || header.getLong() != 0x89504e470d0a1a0aL
                || header.getInt(FRAME_HEADER + 16) != w || header.getInt(FRAME_HEADER + 20) != h) {
            throw new IOException();
        }
        Bitmap bitmap = BitmapFactory.decodeByteArray(packet, FRAME_HEADER, packet.length - FRAME_HEADER);
        if (bitmap == null) throw new IOException();
        return new Frame(bitmap, x, y);
    }

    private HttpURLConnection request(String path, String method, String key, int timeout) throws IOException {
        HttpURLConnection request = (HttpURLConnection) address.origin.resolve(path).toURL().openConnection(Proxy.NO_PROXY);
        request.setInstanceFollowRedirects(false);
        request.setConnectTimeout(timeout);
        request.setReadTimeout(timeout);
        request.setRequestMethod(method);
        request.setRequestProperty("X-InkBridge-Key", key);
        return request;
    }

    private static byte[] read(HttpURLConnection request, int limit) throws IOException {
        int size = request.getContentLength();
        if (size > limit) throw new IOException();
        if (size >= 0) {
            byte[] data = new byte[size];
            try (InputStream input = request.getInputStream()) {
                for (int offset = 0; offset < size;) {
                    int count = input.read(data, offset, size - offset);
                    if (count < 0) throw new IOException();
                    offset += count;
                }
            }
            return data;
        }
        try (InputStream input = request.getInputStream();
             ByteArrayOutputStream output = new ByteArrayOutputStream()) {
            byte[] buffer = new byte[8192];
            int length;
            while ((length = input.read(buffer)) != -1) {
                if (output.size() + length > limit) throw new IOException();
                output.write(buffer, 0, length);
            }
            return output.toByteArray();
        }
    }

    private void disconnect(String key) {
        try {
            HttpURLConnection request = request("/disconnect", "POST", key, 1000);
            try {
                request.getResponseCode();
            } finally {
                request.disconnect();
            }
        } catch (IOException ignored) {
            // The host releases the button when its input lease expires.
        }
    }
}
