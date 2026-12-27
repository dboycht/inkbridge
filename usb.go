package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"
)

// Each USB round sends a length-prefixed JPEG and receives a length-prefixed
// JSON array of Pencil events. Lengths are unsigned big-endian integers.
func exchangeUSBFrame(conn net.Conn, frame []byte) ([]inputEvent, error) {
	if len(frame) == 0 || len(frame) > 2<<20 {
		return nil, fmt.Errorf("invalid USB frame size: %d", len(frame))
	}
	if err := conn.SetDeadline(time.Now().Add(inputLease)); err != nil {
		return nil, err
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(frame)))
	if _, err := conn.Write(header[:]); err != nil {
		return nil, err
	}
	if _, err := conn.Write(frame); err != nil {
		return nil, err
	}
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size < 2 || size > 8192 {
		return nil, fmt.Errorf("invalid USB input size: %d", size)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(conn, body); err != nil {
		return nil, err
	}
	var events []inputEvent
	if err := json.Unmarshal(body, &events); err != nil {
		return nil, err
	}
	if events == nil || len(events) > 64 {
		return nil, fmt.Errorf("invalid USB input batch")
	}
	for _, event := range events {
		if !event.valid() || event.Kind == "wheel" {
			return nil, fmt.Errorf("invalid USB Pencil event")
		}
	}
	return events, nil
}
