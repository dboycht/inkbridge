package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"testing"
)

func TestUSBFrameAndPencilReply(t *testing.T) {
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
				frame := make([]byte, 7)
				if _, err := io.ReadFull(viewer, frame); err != nil {
					done <- err
					return
				}
				if binary.BigEndian.Uint32(frame[:4]) != 3 || string(frame[4:]) != "jpg" {
					done <- fmt.Errorf("bad frame: %q", frame)
					return
				}
				reply := binary.BigEndian.AppendUint32(nil, uint32(len(test.reply)))
				_, err := viewer.Write(append(reply, test.reply...))
				done <- err
			}()
			events, err := exchangeUSBFrame(host, []byte("jpg"))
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
