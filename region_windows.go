package main

import (
	"fmt"
	"image"
	"time"
)

type regionCapture struct {
	gpu    *duplication
	last   image.Rectangle
	packed []byte
}

func (c *regionCapture) close() {
	if c.gpu != nil {
		c.gpu.close()
		c.gpu = nil
	}
}

func (c *regionCapture) capture(d *desktop, r image.Rectangle) error {
	w, _, _ := metrics.Call(0)
	h, _, _ := metrics.Call(1)
	if int(w) != d.width || int(h) != d.height {
		return fmt.Errorf("primary resolution changed")
	}
	ready, cursor := false, true
	if c.gpu != nil {
		var err error
		ready, cursor, err = c.gpu.read(r, d, 0)
		if err != nil {
			fmt.Printf("GPU capture failed: %v; using regional GDI\n", err)
			c.close()
		} else if !ready && c.last == r {
			return nil
		}
	}
	if !ready {
		ok, _, err := bitBlt.Call(d.canvas, 0, 0, uintptr(r.Dx()), uintptr(r.Dy()), d.screen, uintptr(r.Min.X), uintptr(r.Min.Y), 0x40cc0020)
		if ok == 0 {
			return fmt.Errorf("regional capture: %w", err)
		}
		cursor = true
	}
	if cursor {
		d.drawCursorAt(d.width, d.height, r.Min)
	}
	flushGDI.Call()
	row := r.Dx() * 4
	length := row * r.Dy()
	if cap(c.packed) < length {
		c.packed = make([]byte, length)
	}
	c.packed = c.packed[:length]
	for y := 0; y < r.Dy(); y++ {
		copy(c.packed[y*row:][:row], d.pixels[y*d.width*4:][:row])
	}
	c.last = r
	return nil
}

// Diagnostic only: exercise GPU readback in memory without a USB device.
func checkGPU() error {
	d, err := openDesktopCapture(0)
	if err != nil {
		return err
	}
	defer d.close()
	g, err := openGPU(d.width, d.height)
	if err != nil {
		return err
	}
	defer g.close()
	r := image.Rect(0, 0, min(1180, d.width), min(820, d.height))
	r = r.Add(image.Pt(d.width-r.Dx(), d.height-r.Dy()))
	start := time.Now()
	ready, _, err := g.read(r, d, 1500)
	if err != nil {
		return err
	}
	if !ready {
		return fmt.Errorf("no frame within 1.5s; retry while moving a window")
	}
	fmt.Printf("DXGI GPU ROI readback OK: %v | first frame including wait %v | no screenshot saved\n", r, time.Since(start))
	return nil
}
