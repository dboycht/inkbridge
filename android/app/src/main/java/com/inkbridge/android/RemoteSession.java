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
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

final class RemoteSession {
    static final int HOST_FPS = 20;
    // The host replaces its current session on every connect. Finish older handshakes first.
    private static final ExecutorService CONNECTS = Executors.newSingleThreadExecutor();

    interface Listener {
        void onFrame(Bitmap frame, Stats stats);
        void onFailure(int message);
    }

    record Stats(double fps, double mib, double decodeMs) {
        static final Stats EMPTY = new Stats(0, 0, 0);
    }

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
            String key = connect();
            boolean connected;
            synchronized (events) {
                connected = !closed;
                if (connected) sessionKey = key;
            }
            if (!connected) {
                disconnect(key);
                return;
            }
            new Thread(() -> runVideo(key), "InkBridge video").start();
            new Thread(() -> runInput(key), "InkBridge input").start();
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

    private String connect() throws IOException {
        HttpURLConnection request = request("/connect", "POST", address.key, 2500);
        try {
            if (request.getResponseCode() != 200) throw new IOException();
            String key = new String(read(request, 64), StandardCharsets.US_ASCII);
            if (!key.matches("[0-9a-f]{32}")) throw new IOException();
            return key;
        } finally {
            request.disconnect();
        }
    }

    private void runVideo(String key) {
        String sequence = "0";
        long lastFrame = SystemClock.elapsedRealtime();
        long sampleStart = lastFrame;
        int count = 0;
        long bytes = 0;
        double decodeMs = 0;
        Stats stats = Stats.EMPTY;
        try {
            while (!closed) {
                long started = SystemClock.elapsedRealtime();
                HttpURLConnection request = request("/frame?after=" + sequence, "GET", key, 2500);
                byte[] jpeg;
                try {
                    int status = request.getResponseCode();
                    if (status == 204) {
                        if (SystemClock.elapsedRealtime() - lastFrame > 4000) throw new IOException();
                        continue;
                    }
                    if (status != 200) throw new IOException();
                    sequence = request.getHeaderField("X-InkBridge-Frame");
                    if (sequence == null || !sequence.matches("[0-9]{1,20}")) throw new IOException();
                    jpeg = read(request, 4 * 1024 * 1024);
                } finally {
                    request.disconnect();
                }
                if (closed) return;
                long decodeStart = SystemClock.elapsedRealtimeNanos();
                Bitmap frame = BitmapFactory.decodeByteArray(jpeg, 0, jpeg.length);
                if (frame == null) throw new IOException();
                decodeMs += (SystemClock.elapsedRealtimeNanos() - decodeStart) / 1e6;
                lastFrame = SystemClock.elapsedRealtime();
                count++;
                bytes += jpeg.length;
                double seconds = (lastFrame - sampleStart) / 1000.0;
                if (seconds >= 1) {
                    stats = new Stats(count / seconds, bytes / (1048576.0 * seconds), decodeMs / count);
                    sampleStart = lastFrame;
                    count = 0;
                    bytes = 0;
                    decodeMs = 0;
                }
                if (!closed) listener.onFrame(frame, stats);
                long delay = (1000 + fps - 1) / fps - (SystemClock.elapsedRealtime() - started);
                if (delay > 0) Thread.sleep(delay);
            }
        } catch (IOException | InterruptedException e) {
            stop(R.string.video_closed);
        }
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
