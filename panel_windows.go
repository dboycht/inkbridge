package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	createWindow = user32.NewProc("CreateWindowExW")
	defaultProc  = user32.NewProc("DefWindowProcW")
	invalidate   = user32.NewProc("InvalidateRect")
)

type winRect struct{ left, top, right, bottom int32 }
type winClass struct {
	style                              uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type windowMsg struct {
	window  uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}
type buttonDraw struct {
	kind, id, item, action, state uint32
	window, dc                    uintptr
	rect                          winRect
	data                          uintptr
}

func wide(s string) *uint16 { v, _ := syscall.UTF16PtrFromString(s); return v }
func rgb(v uintptr) uintptr { return v>>16 | (v & 0xff00) | (v&255)<<16 }

type panel struct {
	usbControl
	dpi     int
	path    string
	cancel  context.CancelFunc
	done    chan error
	status  usbStatus
	unsaved bool
	buttons map[int]uintptr
}

func (p *panel) px(n int) uintptr { return uintptr((n*p.dpi + 48) / 96) }
func (p *panel) rect(x, y, w, h int) winRect {
	return winRect{int32(p.px(x)), int32(p.px(y)), int32(p.px(x + w)), int32(p.px(y + h))}
}
func fill(dc uintptr, r winRect, color uintptr) {
	brush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(rgb(color))
	user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	deleteObject.Call(brush)
}
func (p *panel) text(dc uintptr, r winRect, s string, size, weight int, color, align uintptr) {
	font, _, _ := gdi32.NewProc("CreateFontW").Call(0-p.px(size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI"))))
	old, _, _ := selectObject.Call(dc, font)
	gdi32.NewProc("SetBkMode").Call(dc, 1)
	gdi32.NewProc("SetTextColor").Call(dc, rgb(color))
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(s))), 0xffffffff, uintptr(unsafe.Pointer(&r)), 0x8824|align)
	selectObject.Call(dc, old)
	deleteObject.Call(font)
}

const (
	ink    = 0x14253b
	muted  = 0x54677d
	accent = 0x096859
	paper  = 0xf4f7fa
)

func (p *panel) paint(dc uintptr) {
	s := p.status
	fill(dc, p.rect(0, 0, 496, 504), paper)
	title := func(x, y, w, h int, t string, size, weight int, color uintptr) {
		p.text(dc, p.rect(x, y, w, h), t, size, weight, color, 0)
	}
	fill(dc, p.rect(24, 24, 5, 26), accent)
	title(40, 18, 270, 38, "InkBridge", 26, 700, ink)
	p.text(dc, p.rect(318, 22, 154, 30), "USB  /  iPad", 14, 600, muted, 2)
	fill(dc, p.rect(24, 76, 448, 122), ink)
	title(44, 91, 390, 38, s.state, 23, 700, 0xffffff)
	detail := s.detail
	if detail == "" {
		detail = "请用数据线连接 iPad，并打开 InkBridge"
	}
	title(44, 132, 412, 28, detail, 14, 400, 0xc7d7e9)
	title(44, 160, 408, 24, s.device, 12, 400, 0x8ae0cd)
	labels := []string{"采集方式", "投影区域", "实际发送"}
	values := []string{s.backend, s.region, s.rate}
	for i, label := range labels {
		x := 24 + i*152
		title(x, 215, 145, 22, label, 13, 400, muted)
		val := values[i]
		if val == "" {
			val = "—"
		}
		title(x, 241, 150, 28, val, 16, 600, ink)
	}
	fill(dc, p.rect(24, 288, 448, 1), 0xdde4ec)
	title(24, 302, 200, 28, "发送帧率上限", 16, 600, ink)
	hint := "与 iPad 取较低值"
	if p.unsaved {
		hint = "设置未保存"
	}
	p.text(dc, p.rect(240, 302, 232, 28), hint, 13, 400, muted, 2)
	title(24, 393, 448, 24, "静止时自动降帧，实际发送为最近 5 秒的平均值。", 13, 400, muted)
}
func (p *panel) label(id int) string {
	if id != 1 {
		return fmt.Sprintf("%d fps", id)
	}
	if p.cancel != nil {
		return "停止投影"
	}
	return "开始 USB 投影"
}
func (p *panel) drawButton(b *buttonDraw) {
	bg, fg := uintptr(0xe2e9ef), uintptr(ink)
	id := int(b.id)
	if int32(id) == p.limit.Load() {
		bg, fg = 0xc4eee3, accent
	}
	if id == 1 {
		bg, fg = accent, 0xffffff
		if p.cancel != nil {
			bg = 0x993747
		}
	}
	if b.state&1 != 0 {
		bg, fg = ink, 0xffffff
	}
	fill(b.dc, b.rect, bg)
	p.text(b.dc, b.rect, p.label(id), 16, 600, fg, 1)
	if b.state&16 != 0 {
		r := b.rect
		r.left += 4
		r.top += 4
		r.right -= 4
		r.bottom -= 4
		user32.NewProc("DrawFocusRect").Call(b.dc, uintptr(unsafe.Pointer(&r)))
	}
}
func (p *panel) stop() {
	if p.cancel == nil {
		return
	}
	p.cancel()
	<-p.done
	p.cancel = nil
	p.reset("未投影")
}
func (p *panel) refresh(hwnd uintptr) {
	p.status = p.snapshot()
	invalidate.Call(hwnd, 0, 0)
	for id, b := range p.buttons {
		if id == 1 {
			user32.NewProc("SetWindowTextW").Call(b, uintptr(unsafe.Pointer(wide(p.label(id)))))
		}
		invalidate.Call(b, 0, 0)
	}
}
func (p *panel) proc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case 0x111: // WM_COMMAND
		id := int(w & 65535)
		if w>>16 != 0 || p.buttons[id] == 0 {
			return 0
		}
		if id == 1 {
			if p.cancel != nil {
				p.stop()
			} else {
				ctx, cancel := context.WithCancel(context.Background())
				p.cancel = cancel
				p.done = make(chan error, 1)
				p.reset("等待 iPad")
				go func() { p.done <- serveUSB(ctx, &p.usbControl) }()
			}
		} else if validLimit(id) {
			p.limit.Store(int32(id))
			p.unsaved = saveLimit(p.path, id) != nil
		}
		p.refresh(hwnd)
		return 0
	case 0x8001: // WM_APP + 1, only when the displayed state changes
		if p.snapshot() != p.status {
			p.refresh(hwnd)
		}
		return 0
	case 0x2b: // WM_DRAWITEM
		// WM_DRAWITEM supplies a borrowed DRAWITEMSTRUCT for this callback only.
		p.drawButton(*(**buttonDraw)(unsafe.Pointer(&l)))
		return 1
	case 15:
		var ps struct {
			dc                   uintptr
			erase                int32
			rect                 winRect
			restore, incremental int32
			reserved             [32]byte
		}
		dc, _, _ := user32.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		p.paint(dc)
		user32.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 2:
		p.stop()
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	r, _, _ := defaultProc.Call(hwnd, uintptr(msg), w, l)
	return r
}
func runPanel() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	setDPI.Call(^uintptr(3))
	dpi, _, _ := user32.NewProc("GetDpiForSystem").Call()
	p := &panel{dpi: int(dpi), buttons: make(map[int]uintptr)}
	if root, err := os.UserConfigDir(); err == nil {
		p.path = filepath.Join(root, "InkBridge", "usb-fps.txt")
	}
	p.limit.Store(int32(readLimit(p.path)))
	p.reset("未投影")
	p.status = p.snapshot()
	inst, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	class := winClass{proc: syscall.NewCallback(p.proc), instance: inst, cursor: cursor, name: wide("InkBridgeUSBPanel")}
	user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class)))
	const style = 0x02ca0000 // clip children, caption, system menu, minimize
	r := p.rect(0, 0, 496, 504)
	user32.NewProc("AdjustWindowRectExForDpi").Call(uintptr(unsafe.Pointer(&r)), style, 0, 0, dpi)
	hwnd, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(wide("InkBridge  ·  USB"))), style, 0x80000000, 0, uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0, 0, inst, 0)
	fail := func() {
		user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide("无法创建投影面板。请使用命令行版。"))), uintptr(unsafe.Pointer(wide("InkBridge"))), 16)
	}
	if hwnd == 0 {
		fail()
		return
	}
	for i, id := range []int{30, 45, 60, 1} {
		x, y, width, height := 24+i*152, 342, 144, 42
		if id == 1 {
			x, y, width, height = 24, 434, 448, 48
		}
		b, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(wide("BUTTON"))), uintptr(unsafe.Pointer(wide(p.label(id)))), 0x5001000b, p.px(x), p.px(y), p.px(width), p.px(height), hwnd, uintptr(id), inst, 0)
		if b == 0 {
			fail()
			return
		}
		p.buttons[id] = b
	}
	post := user32.NewProc("PostMessageW")
	p.notify = func() { post.Call(hwnd, 0x8001, 0, 0) }
	user32.NewProc("ShowWindow").Call(hwnd, 5)
	var m windowMsg
	for {
		ptr := unsafe.Pointer(&m)
		result, _, _ := user32.NewProc("GetMessageW").Call(uintptr(ptr), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		if handled, _, _ := user32.NewProc("IsDialogMessageW").Call(hwnd, uintptr(ptr)); handled != 0 {
			continue
		}
		user32.NewProc("TranslateMessage").Call(uintptr(ptr))
		user32.NewProc("DispatchMessageW").Call(uintptr(ptr))
	}
}
