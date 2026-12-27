package main

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
)

func TestUSBPencilBatches(t *testing.T) {
	for _, test := range []struct {
		name, reply string
		wantError   bool
	}{
		{"Pencil batch", `[{"kind":"down","x":0.2,"y":0.4},{"kind":"up","x":1,"y":1}]`, false},
		{"empty batch", `[]`, false},
		{"invalid position", `[{"kind":"down","x":1.2,"y":0}]`, true},
		{"unrecognized event", `[{"kind":"wheel","step":1}]`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			host, viewer := net.Pipe()
			defer host.Close()
			done := make(chan error, 1)
			go func() {
				defer viewer.Close()
				reply := binary.BigEndian.AppendUint32(nil, uint32(len(test.reply)))
				_, err := viewer.Write(append(reply, test.reply...))
				done <- err
			}()
			events, err := readUSBInput(host)
			if (err != nil) != test.wantError {
				t.Fatalf("unexpected exchange error: %v", err)
			}
			if test.name == "Pencil batch" && (len(events) != 2 || events[0].Kind != "down" || events[1].Kind != "up") {
				t.Fatalf("unexpected Pencil events: %+v", events)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUSBPencilDoesNotWaitForVideo(t *testing.T) {
	host, viewer := net.Pipe()
	defer host.Close()
	defer viewer.Close()
	videoDone := make(chan error, 1)
	go func() { videoDone <- writeUSBFrame(host, []byte{0, 0, 0, 0, 'j', 'p', 'g'}) }()

	// The viewer sends input before reading any bytes of the blocked video frame.
	replyDone := make(chan error, 1)
	go func() {
		const body = `[{"kind":"move","x":0.25,"y":0.5}]`
		header := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
		_, err := viewer.Write(append(header, body...))
		replyDone <- err
	}()
	events, err := readUSBInput(host)
	if err != nil || len(events) != 1 || events[0].X != 0.25 {
		t.Fatalf("input delayed or invalid: %v, %v", events, err)
	}
	if err := <-replyDone; err != nil {
		t.Fatal(err)
	}
	packet := make([]byte, 7)
	if _, err := io.ReadFull(viewer, packet); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(packet[:4]) != 3 || string(packet[4:]) != "jpg" {
		t.Fatalf("invalid frame: %v", packet)
	}
	if err := <-videoDone; err != nil {
		t.Fatal(err)
	}
}
