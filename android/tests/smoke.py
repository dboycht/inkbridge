from contextlib import contextmanager
import json
import os
from pathlib import Path
import re
import socket
import socketserver
import struct
import subprocess
import sys
import tempfile
import threading
import time
import xml.etree.ElementTree as ET
import zlib

if not __debug__:
    sys.exit("Run without -O so test assertions are enabled.")
if len(sys.argv) != 3 or not re.fullmatch(r"emulator-\d+", sys.argv[1]):
    sys.exit("Usage: python3 smoke.py emulator-PORT app-debug.apk")
root = Path(__file__).resolve().parent
sdk = Path(os.environ["ANDROID_HOME"])
adb = [str(sdk / "platform-tools/adb"), "-s", sys.argv[1]]
desktop_width, desktop_height = 2560, 1600
device_port = 48769  # InkBridge on Android always connects here through adb reverse.
component = "com.inkbridge.android/.MainActivity"
views = []
events = []
disconnected = threading.Event()
pressed = threading.Event()
canvas_label = "Windows desktop. Activate to open projection settings."


def region_packet(x, y, w, h, limit):
    def chunk(kind, content):
        return struct.pack(">I", len(content)) + kind + content + struct.pack(">I", zlib.crc32(kind + content))

    # Native one-pixel stripes expose any bitmap filtering or fractional zoom.
    colors = (b"\x00\x00\x00", b"\xff\xff\xff")
    row = b"\x00" + b"".join(colors[(x + n) % 2] for n in range(w))
    png = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
           + chunk(b"IDAT", zlib.compress(row * h)) + chunk(b"IEND", b""))
    return b"ROI2" + struct.pack(">IIIII", desktop_width, desktop_height, x, y, limit) + png


class Host(socketserver.StreamRequestHandler):
    timeout = 3
    disable_nagle_algorithm = True

    def handle(self):
        self.server.active = self.request
        views.clear()
        # USB is physically private, so the host greets first without a key.
        self.wfile.write(b"IBU1" + struct.pack(">II", desktop_width, desktop_height))
        previous = None
        last_frame = 0
        try:
            while header := self.rfile.read(4):
                size, = struct.unpack(">I", header)
                assert 2 <= size <= 8192, size
                batch = json.loads(self.rfile.read(size))
                for ev in batch["events"]:
                    events.append(ev)
                    if ev["kind"] == "down":
                        pressed.set()
                    elif ev["kind"] in {"cancel", "up"}:
                        pressed.clear()
                view = batch["view"]
                x, y, w, h, limit = (view[key] for key in ("x", "y", "w", "h", "limit"))
                assert limit in (30, 45, 60), limit
                w, h = min(w, desktop_width), min(h, desktop_height)
                x, y = min(x, desktop_width - w), min(y, desktop_height - h)
                now = time.monotonic()
                if previous != (x, y, w, h, limit):
                    previous = (x, y, w, h, limit)
                    views.append((x, y, w, h))
                    packet = region_packet(x, y, w, h, limit)
                elif now - last_frame < .5:
                    continue
                self.wfile.write(struct.pack(">I", len(packet)) + packet)
                last_frame = now
        except (BrokenPipeError, ConnectionResetError):
            pass
        finally:
            pressed.clear()
            self.server.active = None
            disconnected.set()


def command(*args):
    try:
        return subprocess.check_output(adb + list(args), text=True, stderr=subprocess.PIPE, timeout=30)
    except subprocess.SubprocessError:
        # A failing adb invocation can contain the full synthetic connection address.
        raise RuntimeError(f"adb {args[0]} failed on {sys.argv[1]}") from None


@contextmanager
def usb_test_host():
    with socketserver.ThreadingTCPServer(("127.0.0.1", 0), Host) as server:
        command("reverse", f"tcp:{device_port}", f"tcp:{server.server_address[1]}")
        server.active = None
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            yield server
        finally:
            active = server.active
            if active is not None:
                try:
                    active.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass
            server.shutdown()
            thread.join()
            command("reverse", "--remove", f"tcp:{device_port}")


def install_helper():
    # Standalone instrumentation lets the target APK run without any test hooks.
    tmp = root.parents[1] / ".tmp"
    tmp.mkdir(exist_ok=True)
    jar = sdk / "platforms/android-36/android.jar"
    tools = sdk / "build-tools/36.0.0"
    with tempfile.TemporaryDirectory(dir=tmp) as folder:
        def run(*args):
            if args[0] == tools / "apksigner":
                result = subprocess.run(args, cwd=folder, capture_output=True)
                if result.returncode:
                    sys.exit("Could not sign the gesture helper. Check the default Android debug keystore.")
            else:
                subprocess.run(args, cwd=folder, check=True, stdout=subprocess.DEVNULL)

        run("javac", "--release", "17", "-cp", jar, "-d", ".", root / "Gesture.java")
        run(tools / "d8", "--lib", jar, "--min-api", "26", "com/inkbridge/gesturetest/Gesture.class")
        run(tools / "aapt", "package", "-M", root / "AndroidManifest.xml", "-I", jar, "-F", "unsigned.apk")
        run(tools / "aapt", "add", "unsigned.apk", "classes.dex")
        run(tools / "zipalign", "4", "unsigned.apk", "aligned.apk")
        run(tools / "apksigner", "sign", "--ks", Path.home() / ".android/debug.keystore",
            "--ks-pass", "pass:android", "--out", "gesture.apk", "aligned.apk")
        assert "Success" in command("install", "-r", str(Path(folder) / "gesture.apk"))


def ui():
    command("shell", "uiautomator", "dump", "/data/local/tmp/inkbridge-smoke.xml")
    return ET.fromstring(command("shell", "cat", "/data/local/tmp/inkbridge-smoke.xml"))


def bounds(node):
    return tuple(map(int, re.findall(r"\d+", node.get("bounds"))))


def find(label):
    for _ in range(5):
        for node in ui().iter("node"):
            if (label == node.get("class") or label.casefold() == node.get("text", "").casefold()
                    or label == node.get("content-desc")):
                return node
    raise AssertionError("UI target not present: " + label)


def tap(label):
    left, top, right, bottom = bounds(find(label))
    command("shell", "input", "tap", str((left + right) // 2), str((top + bottom) // 2))


def wait_canvas():
    for _ in range(5):
        nodes = list(ui().iter("node"))
        if any(node.get("content-desc") == canvas_label for node in nodes):
            return
        for node in nodes:
            if node.get("package") == "com.android.systemui" and node.get("text") == "Got it":
                left, top, right, bottom = bounds(node)
                command("shell", "input", "tap", str((left + right) // 2), str((top + bottom) // 2))
                break
    raise AssertionError("The projected desktop did not appear")


def connect():
    tap("Connect")
    wait_canvas()


# Windows sends this launch once adb reverse is ready, so nothing needs tapping on the phone.
def launch_from_windows():
    assert "Status: ok" in command("shell", "am", "start", "-W", "-n", component, "--ez", "autoconnect", "true")
    wait_canvas()


def pan(draw):
    events.clear()
    report = command("shell", "am", "instrument", "-w", "-e", "x", str(x), "-e", "y", str(y),
                     "-e", "draw", draw, "com.inkbridge.gesturetest/.Gesture")
    assert "INSTRUMENTATION_CODE: -1" in report
    time.sleep(.4)


def swipe(end_x, end_y):
    events.clear()
    command("shell", "input", "swipe", str(x), str(y), str(end_x), str(end_y), "450")
    until = time.monotonic() + 2
    while (not events or events[-1]["kind"] != "up") and time.monotonic() < until:
        time.sleep(.05)
    kinds = [event["kind"] for event in events]
    assert kinds and kinds[0] == "down" and "move" in kinds and kinds[-1] == "up", kinds
    assert all(0 <= event[k] <= 1 for event in events for k in ("x", "y"))


assert command("shell", "getprop", "ro.kernel.qemu").strip() == "1"
assert command("shell", "getprop", "sys.boot_completed").strip() == "1"
assert "Success" in command("install", "-r", sys.argv[2])
command("shell", "am", "force-stop", "com.inkbridge.android")
command("shell", "wm", "dismiss-keyguard")
assert "Status: ok" in command("shell", "am", "start", "-W", "-n", component)
# Without adb reverse the reverse port refuses, and the emulator has no USB computer.
tap("Connect")
find("No computer detected")
print("Connect without a computer explains the next step.")
with usb_test_host() as server:
    install_helper()
    connect()

    canvas = next(n for n in ui().iter("node") if n.get("content-desc", "").startswith("Windows desktop."))
    left, top, right, bottom = bounds(canvas)
    width, height = right - left, bottom - top
    screen = command("shell", "wm", "size").splitlines()[-1].rsplit(" ", 1)[-1]
    assert (left, top) == (0, 0) and f"{width}x{height}" == screen, (left, top, right, bottom, screen)
    assert not any(node.get("text") in ("InkBridge", "DISCONNECT") for node in ui().iter("node"))
    x, y = (left + right) // 2, (top + bottom) // 2
    vx, vy, vw, vh = views[-1]
    assert (vw, vh) == ((width + 1) // 2, (height + 1) // 2)
    screenshot = subprocess.check_output(adb + ["exec-out", "screencap", "-p"])
    pixels = subprocess.check_output([
        "ffmpeg", "-v", "error", "-i", "pipe:0", "-vf", "format=rgb24,crop=4:1:20:20",
        "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1"
    ], input=screenshot)
    black, white = b"\x00\x00\x00", b"\xff\xff\xff"
    assert pixels in (black * 2 + white * 2, white * 2 + black * 2), list(pixels)
    print("Lossless region, immersive canvas and unfiltered 2x physical pixels passed.")
    command("shell", "input", "tap", str(x), str(y))
    time.sleep(.4)
    assert not events
    command("shell", f"input tap {x} {y}; input tap {x} {y}")
    find("Projection Settings")
    assert not events
    command("shell", "input", "keyevent", "4")
    find(canvas_label)
    swipe(x + width // 5, y)
    assert abs(events[0]["x"] - (vx + x // 2) / (desktop_width - 1)) < .001
    assert abs(events[0]["y"] - (vy + y // 2) / (desktop_height - 1)) < .001
    assert abs(events[-1]["x"] - (vx + (x + width // 5) // 2) / (desktop_width - 1)) < .001
    print("Tap, double tap, single-finger drag and native desktop coordinates passed.")

    pan("curve")
    kinds = [ev["kind"] for ev in events]
    assert kinds and kinds[0] == "down" and kinds[-1] == "up" and set(kinds[1:-1]) == {"move"}, kinds
    curved_y = [(vy + (y + offset) // 2) / (desktop_height - 1) for offset in (20, 46, 20)]
    samples = iter(events[1:-1])
    assert all(any(abs(event["y"] - expected) < .001 for event in samples) for expected in curved_y)
    print("A batched curved stroke retained all intermediate movement samples in order.")

    pan("no")
    assert not events
    swipe(x, bottom - 80)
    px, py, _, _ = views[-1]
    assert px < vx and abs(px - (vx - x / 8)) < 2
    assert abs(events[0]["x"] - (px + x // 2) / (desktop_width - 1)) < .001
    assert abs(events[-1]["y"] - (py + (bottom - 80) // 2) / (desktop_height - 1)) < .001
    pan("yes")
    kinds = [ev["kind"] for ev in events]
    assert kinds == ["down", "move", "cancel"], kinds
    print("Two-finger pan, bounds, cancellation and remaining-finger suppression passed.")

    command("shell", f"input tap {x} {y}; input tap {x} {y}")
    find("Projection Settings")
    tap("Disconnect")
    assert disconnected.wait(4)
    disconnected.clear()
    connect()
    swipe(x + 120, y)
    print("Manual disconnect, reconnect and drag passed.")

    server.active.shutdown(socket.SHUT_RDWR)
    assert disconnected.wait(4)
    disconnected.clear()
    connect()
    print("Transport disconnect and manual reconnect passed.")

    events.clear()
    command("shell", f"input motionevent DOWN {x} {y}; input motionevent MOVE {x+160} {y}")
    assert pressed.wait(2) and events[0]["kind"] == "down"
    command("shell", "input", "keyevent", "3")
    assert disconnected.wait(3)
    assert not pressed.is_set()
    print("Background disconnect during an active drag passed.")

    launch_from_windows()
    print("Launch from Windows auto-connects an app in the background.")
    command("shell", "am", "force-stop", "com.inkbridge.android")
    launch_from_windows()
    print("Launch from Windows auto-connects a cold app.")
    command("shell", "rm", "/data/local/tmp/inkbridge-smoke.xml")
