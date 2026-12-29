package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"syscall"
	"unsafe"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")

	setDPI       = user32.NewProc("SetProcessDpiAwarenessContext")
	metrics      = user32.NewProc("GetSystemMetrics")
	getDC        = user32.NewProc("GetDC")
	releaseDC    = user32.NewProc("ReleaseDC")
	setCursorPos = user32.NewProc("SetCursorPos")
	sendInput    = user32.NewProc("SendInput")
	cursorInfo   = user32.NewProc("GetCursorInfo")
	iconInfo     = user32.NewProc("GetIconInfo")
	drawIcon     = user32.NewProc("DrawIconEx")

	createDC       = gdi32.NewProc("CreateCompatibleDC")
	deleteDC       = gdi32.NewProc("DeleteDC")
	createBitmap   = gdi32.NewProc("CreateDIBSection")
	selectObject   = gdi32.NewProc("SelectObject")
	deleteObject   = gdi32.NewProc("DeleteObject")
	setStretchMode = gdi32.NewProc("SetStretchBltMode")
	stretchBlt     = gdi32.NewProc("StretchBlt")
	bitBlt         = gdi32.NewProc("BitBlt")
	flushGDI       = gdi32.NewProc("GdiFlush")
)

type bitmapHeader struct {
	Size, Width, Height      int32
	Planes, Bits             uint16
	Compression, ImageSize   uint32
	XPixelsPerM, YPixelsPerM int32
	ColorsUsed, ColorsNeeded uint32
}

type desktop struct {
	width, height          int
	screen, canvas, bitmap uintptr
	previousBitmap         uintptr
	pixels                 []byte
	frame                  *image.RGBA
}

func openDesktop() (*desktop, error) {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is the handle value -4.
	if ok, _, err := setDPI.Call(^uintptr(3)); ok == 0 {
		return nil, fmt.Errorf("set per-monitor DPI awareness: %w", err)
	}
	return openDesktopCapture(1280)
}

func openDesktopCapture(longEdge int) (*desktop, error) {
	width, _, _ := metrics.Call(0)
	height, _, _ := metrics.Call(1)
	if int32(width) <= 0 || int32(height) <= 0 {
		return nil, fmt.Errorf("primary display is unavailable")
	}
	d := &desktop{width: int(width), height: int(height)}
	if err := d.openCapture(longEdge); err != nil {
		d.close()
		return nil, err
	}
	return d, nil
}

func (d *desktop) openCapture(longEdge int) error {
	width, height := d.width, d.height
	longest := max(width, height)
	if longEdge > 0 && longest > longEdge {
		width = max(1, width*longEdge/longest)
		height = max(1, height*longEdge/longest)
	}
	// USB reads the native DIB directly. Only the LAN JPEG encoder needs RGBA.
	if longEdge > 0 {
		d.frame = image.NewRGBA(image.Rect(0, 0, width, height))
	}
	d.screen, _, _ = getDC.Call(0)
	if d.screen == 0 {
		return fmt.Errorf("could not open the interactive desktop")
	}
	d.canvas, _, _ = createDC.Call(d.screen)
	if d.canvas == 0 {
		return fmt.Errorf("could not create the capture context")
	}
	header := bitmapHeader{Size: 40, Width: int32(width), Height: -int32(height), Planes: 1, Bits: 32}
	var backing unsafe.Pointer
	d.bitmap, _, _ = createBitmap.Call(d.canvas, uintptr(unsafe.Pointer(&header)), 0,
		uintptr(unsafe.Pointer(&backing)), 0, 0)
	if d.bitmap == 0 || backing == nil {
		return fmt.Errorf("could not allocate the capture bitmap")
	}
	d.previousBitmap, _, _ = selectObject.Call(d.canvas, d.bitmap)
	if d.previousBitmap == 0 {
		return fmt.Errorf("could not select the capture bitmap")
	}
	d.pixels = unsafe.Slice((*byte)(backing), width*height*4)
	setStretchMode.Call(d.canvas, 3) // COLORONCOLOR
	return nil
}

func (d *desktop) close() {
	if d.previousBitmap != 0 {
		selectObject.Call(d.canvas, d.previousBitmap)
	}
	if d.bitmap != 0 {
		deleteObject.Call(d.bitmap)
	}
	if d.canvas != 0 {
		deleteDC.Call(d.canvas)
	}
	if d.screen != 0 {
		releaseDC.Call(0, d.screen)
	}
}

func (d *desktop) capture() ([]byte, error) {
	var output bytes.Buffer
	err := d.captureJPEG(&output, 72)
	return output.Bytes(), err
}

func (d *desktop) captureJPEG(output *bytes.Buffer, quality int) error {
	if err := d.capturePixels(); err != nil {
		return err
	}
	return jpeg.Encode(output, d.frame, &jpeg.Options{Quality: quality})
}

func (d *desktop) capturePixels() error {
	if err := d.captureDIB(); err != nil {
		return err
	}
	for i := 0; i < len(d.pixels); i += 4 {
		d.frame.Pix[i] = d.pixels[i+2]
		d.frame.Pix[i+1] = d.pixels[i+1]
		d.frame.Pix[i+2] = d.pixels[i]
		d.frame.Pix[i+3] = 255
	}
	return nil
}

func (d *desktop) captureDIB() error {
	width, _, _ := metrics.Call(0)
	height, _, _ := metrics.Call(1)
	if int(width) != d.width || int(height) != d.height {
		return fmt.Errorf("primary display resolution changed")
	}
	w, h := d.frame.Rect.Dx(), d.frame.Rect.Dy()
	// SRCCOPY | CAPTUREBLT includes normal layered desktop windows.
	ok, _, err := stretchBlt.Call(d.canvas, 0, 0, uintptr(w), uintptr(h),
		d.screen, 0, 0, uintptr(d.width), uintptr(d.height), 0x40cc0020)
	if ok == 0 {
		return fmt.Errorf("capture primary display: %w", err)
	}
	d.drawCursor(w, h)
	flushGDI.Call()
	return nil
}

func (d *desktop) drawCursor(w, h int) {
	d.drawCursorAt(w, h, image.Point{})
}

func (d *desktop) drawCursorAt(w, h int, offset image.Point) {
	var cursor struct {
		Size, Flags uint32
		Handle      uintptr
		X, Y        int32
	}
	cursor.Size = uint32(unsafe.Sizeof(cursor))
	if ok, _, _ := cursorInfo.Call(uintptr(unsafe.Pointer(&cursor))); ok == 0 || cursor.Flags&1 == 0 {
		return
	}
	var icon struct {
		IsIcon, HotX, HotY uint32
		Mask, Color        uintptr
	}
	if ok, _, _ := iconInfo.Call(cursor.Handle, uintptr(unsafe.Pointer(&icon))); ok == 0 {
		return
	}
	deleteObject.Call(icon.Mask)
	if icon.Color != 0 {
		deleteObject.Call(icon.Color)
	}
	cx, _, _ := metrics.Call(13) // SM_CXCURSOR
	cy, _, _ := metrics.Call(14) // SM_CYCURSOR
	x := (int(cursor.X) - int(icon.HotX)) * w / d.width
	y := (int(cursor.Y) - int(icon.HotY)) * h / d.height
	x -= offset.X
	y -= offset.Y
	drawIcon.Call(d.canvas, uintptr(x), uintptr(y), cursor.Handle,
		uintptr(max(1, int(cx)*w/d.width)), uintptr(max(1, int(cy)*h/d.height)), 0, 0, 3) // DI_NORMAL
}

func (d *desktop) move(x, y float64) error {
	// The primary display begins at (0, 0) in Windows desktop coordinates.
	ok, _, err := setCursorPos.Call(uintptr(pixel(x, d.width)), uintptr(pixel(y, d.height)))
	if ok == 0 {
		return fmt.Errorf("position cursor: %w", err)
	}
	return nil
}

type mouseInput struct {
	X, Y              int32
	Data, Flags, Time uint32
	Extra             uintptr
}

func injectMouse(flags, data uint32) error {
	return sendMouse(mouseInput{Flags: flags, Data: data})
}

func sendMouse(event mouseInput) error {
	input := struct {
		Kind  uint32
		Mouse mouseInput
	}{Mouse: event}
	count, _, err := sendInput.Call(1, uintptr(unsafe.Pointer(&input)), unsafe.Sizeof(input))
	if count != 1 {
		return fmt.Errorf("inject mouse input: %w", err)
	}
	return nil
}

func (d *desktop) left(down bool) error {
	if down {
		return injectMouse(0x0002, 0) // MOUSEEVENTF_LEFTDOWN
	}
	return injectMouse(0x0004, 0) // MOUSEEVENTF_LEFTUP
}

func (d *desktop) wheel(delta int32) error {
	return injectMouse(0x0800, uint32(delta)) // MOUSEEVENTF_WHEEL
}
