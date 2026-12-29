package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"net"
	"path/filepath"
	"testing"
)

func TestPanelSettings(t *testing.T) {
	c := new(usbControl)
	updates := 0
	c.notify = func() { updates++ }
	c.reset(projectionWaiting)
	c.reset(projectionWaiting)
	if updates != 1 {
		t.Fatal(updates)
	}
	path := filepath.Join(t.TempDir(), "prefs", "fps.txt")
	if readLimit(path) != 60 {
		t.Fatal("default")
	}
	for _, host := range []int{30, 45, 60} {
		if err := saveLimit(path, host); err != nil {
			t.Fatal(err)
		}
		c.limit.Store(int32(readLimit(path)))
		for _, ipad := range []int{0, 30, 45, 60} {
			want := host
			if ipad != 0 && ipad < host {
				want = ipad
			}
			if c.effective(ipad) != want {
				t.Fatal(host, ipad)
			}
		}
	}
	if saveLimit(path, 120) == nil {
		t.Fatal("invalid fps")
	}
}
func TestSettingsPacket(t *testing.T) {
	for _, tc := range []struct {
		input string
		ok    bool
	}{
		{`{"view":{"x":10,"y":11,"w":20,"h":33,"limit":45},"events":[]}`, true},
		{`{"view":{"x":0,"y":0,"w":20,"h":33,"limit":-1},"events":[]}`, false},
	} {
		host, viewer := net.Pipe()
		body := []byte(tc.input)
		go viewer.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...))
		var req streamRequest
		_, err := readUSBInput(host, func(v streamRequest) { req = v })
		host.Close()
		viewer.Close()
		if (err == nil) != tc.ok {
			t.Fatal(err)
		}
		if !tc.ok {
			continue
		}
		if req.Limit != 45 || req.X != 10 || req.H != 33 {
			t.Fatal(req)
		}
		e := newBandEncoder(20, 33)
		e.update(make([]byte, 20*33*4), 80)
		for _, limit := range []int{45, 30, 60} {
			packet := e.settingsPacket(100, 100, req.region(100, 100), true, limit)
			if string(packet[4:8]) != "ROI2" || int(binary.BigEndian.Uint32(packet[24:])) != limit {
				t.Fatal(limit)
			}
			frame, err := png.Decode(bytes.NewReader(packet[28:]))
			if err != nil || frame.Bounds() != image.Rect(0, 0, 20, 33) {
				t.Fatal(err)
			}
		}
	}
}
