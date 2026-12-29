package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"net"
	"testing"
)

func TestViewerRegion(t *testing.T) {
	for _, tc := range []struct {
		v    viewRequest
		want image.Rectangle
	}{
		{viewRequest{}, image.Rect(0, 0, 2560, 1600)},
		{viewRequest{1380, 780, 1180, 820}, image.Rect(1380, 780, 2560, 1600)},
		{viewRequest{3000, 2000, 1180, 820}, image.Rect(1380, 780, 2560, 1600)},
		{viewRequest{25, 35, 820, 1180}, image.Rect(25, 35, 845, 1215)},
		{viewRequest{10, 20, 3000, 2000}, image.Rect(0, 0, 2560, 1600)},
	} {
		if got := tc.v.region(2560, 1600); got != tc.want {
			t.Fatalf("%v != %v", got, tc.want)
		}
	}
}
func TestRegionWire(t *testing.T) {
	host, client := net.Pipe()
	defer host.Close()
	defer client.Close()
	body := []byte(`{"events":[{"kind":"down","x":1,"y":1}],"view":{"x":1380,"y":780,"w":1180,"h":820}}`)
	go client.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...))
	var v viewRequest
	events, err := readUSBInput(host, func(req streamRequest) { v = req.viewRequest })
	if err != nil || len(events) != 1 || events[0].X != 1 || v != (viewRequest{1380, 780, 1180, 820}) {
		t.Fatal(v, events, err)
	}
	enc := newBandEncoder(v.W, v.H)
	enc.update(make([]byte, v.W*v.H*4), v.W*4)
	msg := enc.videoPacket(2560, 1600, v.region(2560, 1600), true)
	if string(msg[4:8]) != "ROI1" {
		t.Fatal("missing header")
	}
	for i, n := range []int{2560, 1600, 1380, 780} {
		if int(binary.BigEndian.Uint32(msg[8+4*i:])) != n {
			t.Fatal(i)
		}
	}
	frame, err := png.Decode(bytes.NewReader(msg[24:]))
	if err != nil || frame.Bounds() != image.Rect(0, 0, v.W, v.H) {
		t.Fatal(err)
	}
}
func TestInvalidRegion(t *testing.T) {
	for _, v := range []viewRequest{{0, 0, 0, 1}, {-1, 0, 1, 2}, {1, 0, 1, 65536}, {0, -1, 1, 1}} {
		if v.valid() {
			t.Fatal(v)
		}
	}
}

func TestStridedViewportAndIdlePan(t *testing.T) {
	const w, h, stride = 19, 35, 128
	src := make([]byte, stride*h)
	e := newBandEncoder(w, h)
	if e.update(src, stride) != 2 {
		t.Fatal("initial frame")
	}
	src[w*4] = 255
	if e.update(src, stride) != 0 {
		t.Fatal("encoded offscreen pixel")
	}
	src[(h-1)*stride+(w-1)*4+2] = 201
	if e.update(src, stride) != 1 {
		t.Fatal("missed last row")
	}
	region := image.Rect(0, 0, w, h)
	first := e.videoPacket(32, 64, region, true)
	if allocs := testing.AllocsPerRun(50, func() { e.update(nil, stride) }); allocs != 0 {
		t.Fatal("idle allocations", allocs)
	}
	next := e.videoPacket(32, 64, region.Add(image.Pt(7, 8)), true)
	if &first[0] != &next[0] || binary.BigEndian.Uint32(next[16:]) != 7 || binary.BigEndian.Uint32(next[20:]) != 8 {
		t.Fatal("stale region header")
	}
	for _, payload := range [][]byte{next[24:], e.videoPacket(w, h, region, false)[4:]} {
		frame, err := png.Decode(bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		red, _, _, _ := frame.At(w-1, h-1).RGBA()
		if red>>8 != 201 {
			t.Fatal("wrong edge pixel")
		}
	}
}
