//go:build !lite

package main

import (
	"fmt"
	"net/http"
	"time"
)

// Owned by the Windows capture thread, just like the USB capture pipeline.
type lanRegionCapture struct {
	screen   *desktop
	source   regionCapture
	encoder  *bandEncoder
	packet   []byte
	id       uint64
	lastScan time.Time
}

func (c *lanRegionCapture) close() {
	c.source.close()
	if c.screen != nil {
		c.screen.close()
	}
}

func (c *lanRegionCapture) capture(view viewRequest, after uint64) (regionReply, error) {
	if c.screen == nil {
		screen, err := openDesktopCapture(0)
		if err != nil {
			return regionReply{}, err
		}
		c.screen = screen
		c.source.gpu, err = openGPU(screen.width, screen.height)
		if err != nil {
			fmt.Printf("Android DXGI unavailable: %v; using regional GDI\n", err)
		} else {
			fmt.Println("Android DXGI D3D11 region capture enabled")
		}
	}
	screen := c.screen
	r := view.region(screen.width, screen.height)
	moved := c.source.last != r
	if moved || time.Since(c.lastScan) >= time.Second/60 {
		c.lastScan = time.Now()
		if err := c.source.capture(screen, r); err != nil {
			return regionReply{}, err
		}
		if c.encoder == nil || c.encoder.width != r.Dx() || c.encoder.height != r.Dy() {
			c.encoder = newBandEncoder(r.Dx(), r.Dy())
		}
		var pixels []byte
		if c.source.fresh {
			pixels = screen.pixels
		}
		if changed := c.encoder.update(pixels, screen.width*4); moved || changed > 0 {
			// Strip the USB length prefix. HTTP supplies its own framing.
			c.packet = append([]byte(nil), c.encoder.videoPacket(screen.width, screen.height, r, true)[4:]...)
			c.id++
		}
	}
	if after >= c.id {
		return regionReply{status: http.StatusNoContent}, nil
	}
	return regionReply{packet: c.packet, id: c.id, status: http.StatusOK}, nil
}
