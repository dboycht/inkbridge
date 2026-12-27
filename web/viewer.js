const screen = document.querySelector("#screen");
const context = screen.getContext("2d", { alpha: false });
const status = document.querySelector("#status");
const button = document.querySelector("#connect");
const hint = document.querySelector("#hint");
const linkKey = location.hash.slice(1);

let connection = null;
let frame = null;
let pen = null;
let finger = null;

function fittedFrame(width, height) {
  const scale = Math.min(width / frame.width, height / frame.height);
  const w = frame.width * scale;
  const h = frame.height * scale;
  return { x: (width - w) / 2, y: (height - h) / 2, w, h };
}

function draw() {
  const bounds = screen.getBoundingClientRect();
  const width = Math.round(bounds.width * devicePixelRatio);
  const height = Math.round(bounds.height * devicePixelRatio);
  if (screen.width !== width) screen.width = width;
  if (screen.height !== height) screen.height = height;
  context.clearRect(0, 0, width, height);
  if (frame && width && height) {
    const area = fittedFrame(width, height);
    context.drawImage(frame, area.x, area.y, area.w, area.h);
  }
}

function position(event, clampOutside) {
  if (!frame) return null;
  const bounds = screen.getBoundingClientRect();
  if (!bounds.width || !bounds.height) return null;
  const area = fittedFrame(bounds.width, bounds.height);
  const x = (event.clientX - bounds.left - area.x) / area.w;
  const y = (event.clientY - bounds.top - area.y) / area.h;
  if (!clampOutside && (x < 0 || x > 1 || y < 0 || y > 1)) return null;
  return { x: Math.max(0, Math.min(1, x)), y: Math.max(0, Math.min(1, y)) };
}

function request(path, key, options = {}) {
  return fetch(path, { ...options, headers: { "X-InkBridge-Key": key } });
}

function endConnection(message) {
  const stopped = connection;
  connection = null;
  stopped?.controller.abort();
  clearInterval(stopped?.heartbeat);
  if (stopped?.key) {
    request("/disconnect", stopped.key, { method: "POST", keepalive: true }).catch(() => {});
  }
  pen = null;
  finger = null;
  frame?.close();
  frame = null;
  draw();
  status.textContent = message;
  hint.textContent = "点按连接可重新打开 Windows 画面。";
  hint.hidden = false;
  button.textContent = "连接";
}

function signalFor(current, timeout) {
  return AbortSignal.any([current.controller.signal, AbortSignal.timeout(timeout)]);
}

async function receiveFrames(current) {
  let sequence = "0";
  let lastFrame = performance.now();
  while (connection === current) {
    const response = await request(`/frame?after=${sequence}`, current.key, {
      signal: signalFor(current, 2500),
    });
    if (response.status === 204) {
      if (performance.now() - lastFrame > 4000) throw new Error("Windows 画面超时");
      continue;
    }
    if (!response.ok) throw new Error("画面连接已断开");
    const next = await createImageBitmap(await response.blob());
    if (connection !== current) {
      next.close();
      return;
    }
    sequence = response.headers.get("X-InkBridge-Frame");
    lastFrame = performance.now();
    frame?.close();
    frame = next;
    draw();
    hint.hidden = true;
    status.textContent = "已连接";
  }
}

async function connect() {
  if (connection || document.hidden) return;
  if (!/^[0-9a-f]{32}$/.test(linkKey)) {
    status.textContent = "连接地址缺少凭据";
    return;
  }
  const current = { controller: new AbortController(), key: null, queue: [], sending: false };
  connection = current;
  button.textContent = "断开";
  status.textContent = "正在连接";
  hint.textContent = "正在等待 Windows 画面。";
  try {
    const response = await request("/connect", linkKey, { method: "POST", signal: signalFor(current, 2500) });
    if (response.status === 401) throw new Error("请打开 Windows 程序显示的新地址");
    if (!response.ok) throw new Error("Windows 当前无法接收输入");
    const key = await response.text();
    if (connection !== current) return;
    current.key = key;
    current.heartbeat = setInterval(() => flushInput(current), 350);
    await receiveFrames(current);
  } catch (error) {
    if (connection === current) {
      endConnection(error.name === "TimeoutError" ? "连接超时" : error.message);
    }
  }
}

async function flushInput(current) {
  if (!current.key || connection !== current || current.sending) return;
  current.sending = true;
  try {
    do {
      const response = await request("/input", current.key, {
        method: "POST",
        body: JSON.stringify(current.queue.splice(0, 64)),
        signal: signalFor(current, 1500),
      });
      if (!response.ok) {
        throw new Error(response.status === 503 ? "Windows 拒绝了鼠标输入" : "输入连接已断开");
      }
    } while (connection === current && current.queue.length);
  } catch (error) {
    if (connection === current) endConnection(error.name === "TimeoutError" ? "输入连接超时" : error.message);
  } finally {
    current.sending = false;
  }
}

function enqueue(event) {
  const current = connection;
  if (!current?.key) return;
  const queue = current.queue;
  if (event.kind === "move" && queue.at(-1)?.kind === "move") {
    queue[queue.length - 1] = event;
  } else {
    queue.push(event);
  }
  if (queue.length > 128) {
    endConnection("网络过慢，输入已断开");
    return;
  }
  void flushInput(current);
}

screen.addEventListener("pointerdown", (event) => {
  if (!connection?.key) return;
  const point = position(event, false);
  if (!point) return;
  if (event.pointerType === "pen" && pen === null && event.button === 0) {
    screen.setPointerCapture(event.pointerId);
    finger = null;
    pen = event.pointerId;
    enqueue({ kind: "down", ...point });
  } else if (event.pointerType === "touch" && pen === null && finger === null) {
    screen.setPointerCapture(event.pointerId);
    finger = { id: event.pointerId, y: event.clientY, travel: 0 };
  }
});

screen.addEventListener("pointermove", (event) => {
  if (event.pointerId === pen) {
    const point = position(event, true);
    if (point) enqueue({ kind: "move", ...point });
  } else if (event.pointerId === finger?.id) {
    finger.travel += event.clientY - finger.y;
    finger.y = event.clientY;
    const step = Math.max(-10, Math.min(10, Math.trunc(finger.travel / 28)));
    if (step) {
      finger.travel -= step * 28;
      enqueue({ kind: "wheel", step });
    }
  }
});

function finishPointer(event) {
  if (event.pointerId === pen) {
    pen = null;
    const point = event.type === "pointerup" ? position(event, true) : null;
    enqueue(point ? { kind: "up", ...point } : { kind: "cancel" });
  }
  if (event.pointerId === finger?.id) finger = null;
}

for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) {
  screen.addEventListener(type, finishPointer);
}
screen.addEventListener("contextmenu", (event) => event.preventDefault());
button.addEventListener("click", () => {
  if (connection) endConnection("已断开");
  else void connect();
});
document.addEventListener("visibilitychange", () => {
  if (document.hidden && connection) endConnection("已暂停");
});
window.addEventListener("pagehide", () => {
  if (connection) endConnection("已暂停");
});
new ResizeObserver(draw).observe(screen);
if (linkKey) void connect();
