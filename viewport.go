package main

import (
	"encoding/binary"
	"image"
)

type viewRequest struct{ X, Y, W, H int }
type streamRequest struct {
	viewRequest
	Limit int
}

func (v viewRequest) valid() bool {
	return v.W > 0 && v.H > 0 && v.W <= 16384 && v.H <= 16384 && v.X >= 0 && v.Y >= 0 && v.X <= 65535 && v.Y <= 65535
}
func (v viewRequest) region(w, h int) image.Rectangle {
	if v == (viewRequest{}) {
		return image.Rect(0, 0, w, h)
	}
	dx, dy := min(w, v.W), min(h, v.H)
	x, y := min(v.X, w-dx), min(v.Y, h-dy)
	return image.Rect(x, y, x+dx, y+dy)
}

const regionHeader = 28

// Reserve both wire formats in the same buffer. Update the origin even
// when a pan across a solid background reuses the previous PNG.
func (e *bandEncoder) videoPacket(w, h int, r image.Rectangle, roi bool) []byte {
	return e.settingsPacket(w, h, r, roi, 0)
}
func (e *bandEncoder) settingsPacket(w, h int, r image.Rectangle, roi bool, limit int) []byte {
	if !roi {
		return e.packet[regionHeader-4:]
	}
	buf := e.packet
	if limit == 0 {
		buf = buf[4:]
		copy(buf[4:8], "ROI1")
	} else {
		copy(buf[4:8], "ROI2")
		binary.BigEndian.PutUint32(buf[24:], uint32(limit))
	}
	for i, v := range [...]int{w, h, r.Min.X, r.Min.Y} {
		binary.BigEndian.PutUint32(buf[8+i*4:], uint32(v))
	}
	return buf
}
