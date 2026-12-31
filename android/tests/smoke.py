import http.server
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import threading
import time
import xml.etree.ElementTree as ET

if not __debug__:
    sys.exit("Run without -O so test assertions are enabled.")
if len(sys.argv) != 3 or not re.fullmatch(r"emulator-\d+", sys.argv[1]):
    sys.exit("Usage: python3 smoke.py emulator-PORT app-debug.apk")
root = Path(__file__).resolve().parent
sdk = Path(os.environ["ANDROID_HOME"])
adb = [str(sdk / "platform-tools/adb"), "-s", sys.argv[1]]
frame = subprocess.check_output([
    "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=640x360",
    "-frames:v", "1", "-c:v", "mjpeg", "-f", "image2pipe", "-"
])
events = []
disconnected = threading.Event()
pressed = threading.Event()
outage = threading.Event()
link = "1" * 32
session = "2" * 32


class Host(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def response(self, code, body=b"", **headers):
        self.send_response(code)
        for name, value in headers.items():
            self.send_header(name, str(value))
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        key = self.headers.get("X-InkBridge-Key")
        if self.path == "/connect" and key == link:
            self.response(200, session.encode())
        elif self.path == "/input" and key == session:
            body = self.rfile.read(int(self.headers["Content-Length"]))
            for ev in json.loads(body):
                events.append(ev)
                if ev["kind"] == "down":
                    pressed.set()
                elif ev["kind"] in {"cancel", "up"}:
                    pressed.clear()
            self.response(204)
        elif self.path == "/disconnect" and key == session:
            pressed.clear()
            disconnected.set()
            self.response(204)
        else:
            self.response(401)

    def do_GET(self):
        if outage.is_set():
            self.response(503)
            return
        if self.headers.get("X-InkBridge-Key") != session or not self.path.startswith("/frame?after="):
            self.response(401)
            return
        seq = int(self.path.rsplit("=", 1)[1])
        self.response(200, frame, **{"X-InkBridge-Frame": seq + 1, "Content-Type": "image/jpeg"})


def command(*args):
    try:
        return subprocess.check_output(adb + list(args), text=True, stderr=subprocess.PIPE, timeout=30)
    except subprocess.SubprocessError:
        # A failing adb invocation can contain the full synthetic connection address.
        raise RuntimeError(f"adb {args[0]} failed on {sys.argv[1]}") from None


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
    for _ in range(3):
        for node in ui().iter("node"):
            if label == node.get("class") or label.casefold() == node.get("text", "").casefold():
                return node
    raise AssertionError("UI target not present: " + label)


def tap(label):
    left, top, right, bottom = bounds(find(label))
    command("shell", "input", "tap", str((left + right) // 2), str((top + bottom) // 2))


def connect():
    tap("Connect")
    find("Projecting")


def pan(draw):
    events.clear()
    report = command("shell", "am", "instrument", "-w", "-e", "x", str(x), "-e", "y", str(y),
                     "-e", "draw", draw, "com.inkbridge.gesturetest/.Gesture")
    assert "INSTRUMENTATION_CODE: -1" in report
    time.sleep(.4)


def swipe(end_x, end_y):
    events.clear()
    command("shell", "input", "swipe", str(x), str(y), str(end_x), str(end_y), "450")
    time.sleep(.4)
    kinds = [event["kind"] for event in events]
    assert kinds and kinds[0] == "down" and "move" in kinds and kinds[-1] == "up", kinds
    assert all(0 <= event[k] <= 1 for event in events for k in ("x", "y"))


with http.server.ThreadingHTTPServer(("127.0.0.1", 0), Host) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    assert command("shell", "getprop", "ro.kernel.qemu").strip() == "1"
    assert command("shell", "getprop", "sys.boot_completed").strip() == "1"
    assert "Success" in command("install", "-r", sys.argv[2])
    install_helper()
    command("shell", "am", "force-stop", "com.inkbridge.android")
    command("shell", "wm", "dismiss-keyguard")
    assert "Status: ok" in command("shell", "am", "start", "-W", "-n", "com.inkbridge.android/.MainActivity")
    tap("android.widget.EditText")
    command("shell", f"input text 'http://10.0.2.2:{server.server_port}/#{link}'")
    connect()

    canvas = next(n for n in ui().iter("node") if n.get("content-desc", "").startswith("Windows desktop."))
    left, top, right, bottom = bounds(canvas)
    width = right - left
    x, y = (left + right) // 2, (top + bottom) // 2
    command("shell", "input", "tap", str(x), str(y))
    time.sleep(.4)
    assert not events
    command("shell", f"input tap {x} {y}; input tap {x} {y}")
    find("Projection Settings")
    assert not events
    command("shell", "input", "keyevent", "4")
    find("Projecting")  # Wait for the dialog to release window focus before swiping.
    swipe(x + width // 5, y)
    assert abs(events[0]["x"] - .5) < .001 and abs(events[0]["y"] - .5) < .001
    assert abs(events[-1]["x"] - .6) < .001
    print("Install, HTTP projection, tap, double tap and single-finger drag passed.")

    pan("no")
    assert not events
    swipe(x, bottom - 80)
    # At 2x scale, dragging a quarter of the half-width shifts the source by 1/16.
    assert abs(events[0]["x"] - .4375) < .001
    assert events[-1]["y"] == 1
    pan("yes")
    kinds = [ev["kind"] for ev in events]
    assert kinds == ["down", "move", "cancel"], kinds
    print("Two-finger pan, bounds, cancellation and remaining-finger suppression passed.")

    tap("Disconnect")
    assert disconnected.wait(4)
    disconnected.clear()
    connect()
    swipe(x + 120, y)
    print("Manual disconnect, reconnect and drag passed.")

    outage.set()
    assert disconnected.wait(4)
    find("The Windows display connection closed.")
    disconnected.clear()
    outage.clear()
    connect()
    print("Video HTTP 503, disconnect and manual reconnect passed.")

    events.clear()
    command("shell", f"input motionevent DOWN {x} {y}; input motionevent MOVE {x+160} {y}")
    assert pressed.wait(2) and events[0]["kind"] == "down"
    command("shell", "input", "keyevent", "3")
    assert disconnected.wait(3)
    assert not pressed.is_set()
    command("shell", "rm", "/data/local/tmp/inkbridge-smoke.xml")
    print("Background disconnect during an active drag passed.")
