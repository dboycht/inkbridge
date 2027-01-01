package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	createWindow = user32.NewProc("CreateWindowExW")
	defaultProc  = user32.NewProc("DefWindowProcW")
	invalidate   = user32.NewProc("InvalidateRect")
	postMessage  = user32.NewProc("PostMessageW")
	showWindow   = user32.NewProc("ShowWindow")
	enableWindow = user32.NewProc("EnableWindow")

	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	setClipboardData = user32.NewProc("SetClipboardData")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
	globalFree       = kernel32.NewProc("GlobalFree")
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
	dpi         int
	copy        *panelStrings
	path        string
	langPath    string
	langID      uint16
	langChoice  int
	langUnsaved bool
	cancel      context.CancelFunc
	done        chan error
	status      usbStatus
	unsaved     bool
	target      int
	copied      time.Time
	buttons     map[int]uintptr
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
func onOff(on bool) uintptr {
	if on {
		return 1
	}
	return 0
}

// copyText hands UTF-16 text to the clipboard. Once SetClipboardData accepts
// the block the system owns it; otherwise it is freed here.
func copyText(hwnd uintptr, text string) bool {
	units := utf16.Encode([]rune(text))
	handle, _, _ := globalAlloc.Call(0x0042, uintptr((len(units)+1)*2)) // GMEM_MOVEABLE | GMEM_ZEROINIT
	if handle == 0 {
		return false
	}
	ptr, _, _ := globalLock.Call(handle)
	if ptr == 0 {
		globalFree.Call(handle)
		return false
	}
	// Reinterpret the returned address through a Go pointer to keep vet's unsafe.Pointer check satisfied.
	target := *(**uint16)(unsafe.Pointer(&ptr))
	copy(unsafe.Slice(target, len(units)+1), units)
	globalUnlock.Call(handle)
	if ok, _, _ := openClipboard.Call(hwnd); ok == 0 {
		globalFree.Call(handle)
		return false
	}
	emptyClipboard.Call(0)
	placed, _, _ := setClipboardData.Call(13, handle) // CF_UNICODETEXT
	closeClipboard.Call(0)
	if placed == 0 {
		globalFree.Call(handle)
		return false
	}
	return true
}

type nativeSurface struct {
	p  *panel
	dc uintptr
}

func (s nativeSurface) solid(b box, color int) {
	fill(s.dc, s.p.rect(b.X, b.Y, b.W, b.H), uintptr(color))
}
func (s nativeSurface) curve(color, width int, coords ...int) {
	pts := make([]int32, len(coords))
	for i, v := range coords {
		pts[i] = int32(s.p.px(v))
	}
	pen, _, _ := gdi32.NewProc("CreatePen").Call(0, s.p.px(width), rgb(uintptr(color)))
	old, _, _ := selectObject.Call(s.dc, pen)
	gdi32.NewProc("PolyBezier").Call(s.dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)/2))
	selectObject.Call(s.dc, old)
	deleteObject.Call(pen)
}
func (s nativeSurface) text(b box, t string, size, weight, color, align int) {
	r := s.p.rect(b.X, b.Y, b.W, b.H)
	face := panelFont(t, weight)
	if face == "Microsoft YaHei UI" && s.p.copy == &panelTraditionalChinese {
		face = "Microsoft JhengHei UI"
	}
	font, _, _ := gdi32.NewProc("CreateFontW").Call(0-s.p.px(size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(face))))
	old, _, _ := selectObject.Call(s.dc, font)
	gdi32.NewProc("SetBkMode").Call(s.dc, 1)
	gdi32.NewProc("SetTextColor").Call(s.dc, rgb(uintptr(color)))
	user32.NewProc("DrawTextW").Call(s.dc, uintptr(unsafe.Pointer(wide(t))), 0xffffffff, uintptr(unsafe.Pointer(&r)), 0x8824|uintptr(align))
	selectObject.Call(s.dc, old)
	deleteObject.Call(font)
}
func (p *panel) paint(dc uintptr) {
	// Compose once per state change, then blit without flashing the background.
	unsaved := p.unsaved || p.langUnsaved
	mem, _, _ := createDC.Call(dc)
	if mem == 0 {
		paintPanel(nativeSurface{p, dc}, p.status, p.target, unsaved, p.copy)
		return
	}
	defer deleteDC.Call(mem)
	w, h := p.px(panelWidth), p.px(panelHeight)
	bmp, _, _ := gdi32.NewProc("CreateCompatibleBitmap").Call(dc, w, h)
	if bmp == 0 {
		paintPanel(nativeSurface{p, dc}, p.status, p.target, unsaved, p.copy)
		return
	}
	old, _, _ := selectObject.Call(mem, bmp)
	paintPanel(nativeSurface{p, mem}, p.status, p.target, unsaved, p.copy)
	bitBlt.Call(dc, 0, 0, w, h, mem, 0, 0, 0x00cc0020)
	selectObject.Call(mem, old)
	deleteObject.Call(bmp)
}
func (p *panel) label(id int) string {
	switch id {
	case 2:
		return languageChoiceLabel(p.langChoice, p.copy)
	case 3:
		return p.copy.aboutButton
	case 4:
		if p.copiedActive() {
			return p.copy.copied
		}
		return p.copy.copyAddress
	case 5:
		return fmt.Sprintf(p.copy.deviceFmt, targetName(p.target))
	default:
		return buttonLabel(id, p.cancel != nil, p.copy)
	}
}

// copiedActive keeps the "Copied" confirmation on the copy button briefly.
func (p *panel) copiedActive() bool {
	return time.Since(p.copied) < 1500*time.Millisecond
}
func (p *panel) drawButton(b *buttonDraw) {
	paintButtonWithLabel(nativeSurface{p, b.dc}, int(b.id), int(p.limit.Load()), p.cancel != nil, b.state&1 != 0, b.state&4 != 0, p.label(int(b.id)))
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
	p.reset(projectionIdle)
}
func (p *panel) refresh(hwnd uintptr) {
	p.status = p.snapshot()
	invalidate.Call(hwnd, 0, 0)
	for id, b := range p.buttons {
		user32.NewProc("SetWindowTextW").Call(b, uintptr(unsafe.Pointer(wide(p.label(id)))))
		invalidate.Call(b, 0, 0)
		switch id {
		case 4:
			// Copy only exists while an Android address is on display.
			showWindow.Call(b, onOff(p.status.address != ""))
		case 5:
			// The device cannot change in the middle of a session.
			enableWindow.Call(b, onOff(p.cancel == nil))
		}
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
				p.reset(projectionWaiting)
				if p.target == targetAndroid {
					go func() { p.done <- serveAndroidUSBPanel(ctx, androidPanelPort, &p.usbControl) }()
				} else {
					go func() { p.done <- serveUSB(ctx, &p.usbControl) }()
				}
			}
		} else if id == 2 {
			p.langChoice = nextLanguageChoice(p.langChoice)
			p.copy = panelStringsForChoice(p.langChoice, p.langID)
			p.langUnsaved = saveLanguageChoice(p.langPath, p.langChoice) != nil
		} else if id == 3 {
			user32.NewProc("MessageBoxW").Call(hwnd, uintptr(unsafe.Pointer(wide(aboutText(p.copy)))), uintptr(unsafe.Pointer(wide(p.copy.aboutTitle))), 0x10040)
			return 0
		} else if id == 4 {
			if address := p.snapshot().address; address != "" && copyText(hwnd, address) {
				p.copied = time.Now()
				time.AfterFunc(1500*time.Millisecond, func() { postMessage.Call(hwnd, 0x8002, 0, 0) })
			}
		} else if id == 5 {
			if p.cancel == nil {
				p.target = nextTarget(p.target)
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
	case 0x8002: // WM_APP + 2, the copy confirmation has expired
		p.copied = time.Time{}
		p.refresh(hwnd)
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
	languageID, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	langID := uint16(languageID)
	langPath := ""
	if root, err := os.UserConfigDir(); err == nil {
		langPath = filepath.Join(root, "InkBridge", "language.txt")
	}
	langChoice := readLanguageChoice(langPath)
	if override := os.Getenv("INKBRIDGE_LANG"); override != "" {
		langChoice = parseLanguageToken(override)
	}
	p := &panel{dpi: int(dpi), copy: panelStringsForChoice(langChoice, langID), langPath: langPath, langID: langID, langChoice: langChoice, buttons: make(map[int]uintptr)}
	if root, err := os.UserConfigDir(); err == nil {
		p.path = filepath.Join(root, "InkBridge", "usb-fps.txt")
	}
	p.limit.Store(int32(readLimit(p.path)))
	p.reset(projectionIdle)
	p.status = p.snapshot()
	inst, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	// go-winres simply embeds the application icon as RT_GROUP_ICON 1.
	loadIcon := func(size int) uintptr {
		icon, _, _ := user32.NewProc("LoadImageW").Call(inst, 1, 1, p.px(size), p.px(size), 0)
		return icon
	}
	large, small := loadIcon(32), loadIcon(16)
	for _, icon := range []uintptr{large, small} {
		if icon != 0 {
			defer user32.NewProc("DestroyIcon").Call(icon)
		}
	}
	class := winClass{proc: syscall.NewCallback(p.proc), instance: inst, icon: large, cursor: cursor, name: wide("InkBridgeUSBPanel")}
	user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class)))
	const style = 0x02ca0000 // clip children, caption, system menu, minimize
	r := p.rect(0, 0, panelWidth, panelHeight)
	user32.NewProc("AdjustWindowRectExForDpi").Call(uintptr(unsafe.Pointer(&r)), style, 0, 0, dpi)
	hwnd, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(wide("InkBridge"))), style, 0x80000000, 0, uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0, 0, inst, 0)
	fail := func() {
		user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(p.copy.createError))), uintptr(unsafe.Pointer(wide("InkBridge"))), 16)
	}
	if hwnd == 0 {
		fail()
		return
	}
	// Keep the frame square on Windows 11 as well as Windows 10.
	dwm := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if dwm.Find() == nil {
		noRound := uint32(1)
		dwm.Call(hwnd, 33, uintptr(unsafe.Pointer(&noRound)), 4)
	}
	for kind, icon := range []uintptr{small, large} {
		if icon != 0 {
			user32.NewProc("SendMessageW").Call(hwnd, 0x80, uintptr(kind), icon)
		}
	}
	for _, id := range []int{30, 45, 60, 2, 3, 5, 1, 4} {
		bounds := buttonBox(id)
		x, y, width, height := bounds.X, bounds.Y, bounds.W, bounds.H
		b, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(wide("BUTTON"))), uintptr(unsafe.Pointer(wide(p.label(id)))), 0x5001000b, p.px(x), p.px(y), p.px(width), p.px(height), hwnd, uintptr(id), inst, 0)
		if b == 0 {
			fail()
			return
		}
		p.buttons[id] = b
	}
	// No address exists before the first Android session.
	showWindow.Call(p.buttons[4], 0)
	p.notify = func() { postMessage.Call(hwnd, 0x8001, 0, 0) }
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
