package main

import (
	"encoding/binary"
	"image"
)

type viewRequest struct{ X, Y, W, H int }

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
func wrapRegion(buf, packet []byte, w, h int, r image.Rectangle) []byte {
	buf = append(buf[:0], 0, 0, 0, 0, 'R', 'O', 'I', '1')
	for _, v := range []int{w, h, r.Min.X, r.Min.Y} {
		buf = binary.BigEndian.AppendUint32(buf, uint32(v))
	}
	return append(buf, packet[4:]...)
}
