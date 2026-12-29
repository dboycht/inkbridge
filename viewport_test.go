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
	events, err := readUSBInput(host, func(req viewRequest) { v = req })
	if err != nil || len(events) != 1 || events[0].X != 1 || v != (viewRequest{1380, 780, 1180, 820}) {
		t.Fatal(v, events, err)
	}
	enc := newBandEncoder(v.W, v.H)
	data, _ := enc.encode(make([]byte, v.W*v.H*4))
	msg := wrapRegion(nil, data, 2560, 1600, v.region(2560, 1600))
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
