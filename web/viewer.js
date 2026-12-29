const translations = {
  "en": {
    connect: "Connect",
    disconnect: "Disconnect",
    screen: "Windows primary display",
    initialHint: "Open the full connection address shown in the Windows app.",
    reconnectHint: "Tap Connect to reopen the Windows display.",
    videoTimeout: "The Windows video stream timed out",
    videoDisconnected: "The video connection closed",
    connected: "Connected",
    missingKey: "The connection address is missing its key",
    connecting: "Connecting",
    waiting: "Waiting for the Windows display.",
    newAddress: "Open the new address shown in the Windows app",
    inputUnavailable: "Windows can't receive input right now",
    timeout: "Connection timed out",
    inputRejected: "Windows rejected mouse input",
    inputDisconnected: "The input connection closed",
    inputTimeout: "Input connection timed out",
    slowNetwork: "The network is too slow. Input was disconnected.",
    disconnected: "Disconnected",
    paused: "Paused",
    connectionFailed: "Could not connect to the Windows display",
  },
  "zh-Hans": {
    connect: "连接",
    disconnect: "断开",
    screen: "Windows 主显示器",
    initialHint: "请使用 Windows 程序显示的完整连接地址。",
    reconnectHint: "点按连接可重新打开 Windows 画面。",
    videoTimeout: "Windows 画面超时",
    videoDisconnected: "画面连接已断开",
    connected: "已连接",
    missingKey: "连接地址缺少凭据",
    connecting: "正在连接",
    waiting: "正在等待 Windows 画面。",
    newAddress: "请打开 Windows 程序显示的新地址",
    inputUnavailable: "Windows 当前无法接收输入",
    timeout: "连接超时",
    inputRejected: "Windows 拒绝了鼠标输入",
    inputDisconnected: "输入连接已断开",
    inputTimeout: "输入连接超时",
    slowNetwork: "网络过慢，输入已断开",
    disconnected: "已断开",
    paused: "已暂停",
    connectionFailed: "无法连接 Windows 画面",
  },
  "zh-Hant": {
    connect: "連線",
    disconnect: "中斷連線",
    screen: "Windows 主顯示器",
    initialHint: "請開啟 Windows 應用程式顯示的完整連線網址。",
    reconnectHint: "點一下「連線」重新開啟 Windows 畫面。",
    videoTimeout: "等待 Windows 畫面逾時",
    videoDisconnected: "畫面連線已中斷",
    connected: "已連線",
    missingKey: "連線網址缺少金鑰",
    connecting: "正在連線",
    waiting: "正在等待 Windows 畫面。",
    newAddress: "請開啟 Windows 應用程式顯示的新網址",
    inputUnavailable: "Windows 目前無法接收輸入",
    timeout: "連線逾時",
    inputRejected: "Windows 拒絕了滑鼠輸入",
    inputDisconnected: "輸入連線已中斷",
    inputTimeout: "輸入連線逾時",
    slowNetwork: "網路速度過慢，輸入連線已中斷。",
    disconnected: "已中斷連線",
    paused: "已暫停",
    connectionFailed: "無法連線至 Windows 畫面",
  },
};

function viewerLanguage(preferences) {
  for (const locale of preferences) {
    const parts = locale.toLowerCase().split("-");
    if (parts[0] === "en") return "en";
    if (parts[0] === "zh") {
      if (parts.includes("hant")) return "zh-Hant";
      if (parts.includes("hans")) return "zh-Hans";
      return ["tw", "hk", "mo"].includes(parts[1]) ? "zh-Hant" : "zh-Hans";
    }
  }
  return "en";
}

class ViewerError extends Error {}

function connectionMessage(error, timeout, fallback) {
  if (error.name === "TimeoutError") return timeout;
  return error instanceof ViewerError ? error.message : fallback;
}

const language = viewerLanguage(navigator.languages?.length ? navigator.languages : [navigator.language]);
const copy = translations[language];
document.documentElement.lang = language;

const screen = document.querySelector("#screen");
const context = screen.getContext("2d", { alpha: false });
const status = document.querySelector("#status");
const button = document.querySelector("#connect");
const hint = document.querySelector("#hint");
const linkKey = location.hash.slice(1);
screen.setAttribute("aria-label", copy.screen);
button.textContent = copy.connect;
hint.textContent = copy.initialHint;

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
  hint.textContent = copy.reconnectHint;
  hint.hidden = false;
  button.textContent = copy.connect;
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
      if (performance.now() - lastFrame > 4000) throw new ViewerError(copy.videoTimeout);
      continue;
    }
    if (!response.ok) throw new ViewerError(copy.videoDisconnected);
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
    status.textContent = copy.connected;
  }
}

async function connect() {
  if (connection || document.hidden) return;
  if (!/^[0-9a-f]{32}$/.test(linkKey)) {
    status.textContent = copy.missingKey;
    return;
  }
  const current = { controller: new AbortController(), key: null, queue: [], sending: false };
  connection = current;
  button.textContent = copy.disconnect;
  status.textContent = copy.connecting;
  hint.textContent = copy.waiting;
  try {
    const response = await request("/connect", linkKey, { method: "POST", signal: signalFor(current, 2500) });
    if (response.status === 401) throw new ViewerError(copy.newAddress);
    if (!response.ok) throw new ViewerError(copy.inputUnavailable);
    const key = await response.text();
    if (connection !== current) return;
    current.key = key;
    current.heartbeat = setInterval(() => flushInput(current), 350);
    await receiveFrames(current);
  } catch (error) {
    if (connection === current) {
      endConnection(connectionMessage(error, copy.timeout, copy.connectionFailed));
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
        throw new ViewerError(response.status === 503 ? copy.inputRejected : copy.inputDisconnected);
      }
    } while (connection === current && current.queue.length);
  } catch (error) {
    if (connection === current) endConnection(connectionMessage(error, copy.inputTimeout, copy.inputDisconnected));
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
    endConnection(copy.slowNetwork);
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
  if (connection) endConnection(copy.disconnected);
  else void connect();
});
document.addEventListener("visibilitychange", () => {
  if (document.hidden && connection) endConnection(copy.paused);
});
window.addEventListener("pagehide", () => {
  if (connection) endConnection(copy.paused);
});
new ResizeObserver(draw).observe(screen);
if (linkKey) void connect();
