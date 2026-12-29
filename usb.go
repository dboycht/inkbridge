package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"
)

const usbMaxFrame = 32 << 20

// Video and input are independent streams on opposite halves of the connection.
// Each message starts with a four-byte big-endian payload length.
func writeUSBFrame(conn net.Conn, packet []byte) error {
	size := len(packet) - 4
	if size <= 0 || size > usbMaxFrame {
		return fmt.Errorf("invalid USB frame size: %d", size)
	}
	if err := conn.SetWriteDeadline(time.Now().Add(inputLease)); err != nil {
		return err
	}
	binary.BigEndian.PutUint32(packet[:4], uint32(size))
	_, err := conn.Write(packet)
	return err
}

func readUSBInput(conn net.Conn, deliver ...func(streamRequest)) ([]inputEvent, error) {
	if err := conn.SetReadDeadline(time.Now().Add(inputLease)); err != nil {
		return nil, err
	}
	var header [4]byte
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
	var view streamRequest
	if body[0] == '{' {
		var batch struct {
			View   streamRequest
			Events []inputEvent
		}
		if json.Unmarshal(body, &batch) != nil || !batch.View.valid() || (batch.View.Limit != 0 && !validLimit(batch.View.Limit)) {
			return nil, fmt.Errorf("invalid viewport")
		}
		events, view = batch.Events, batch.View
	} else if err := json.Unmarshal(body, &events); err != nil {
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
	if len(deliver) > 0 {
		deliver[0](view)
	}
	return events, nil
}

func receiveUSBInput(conn net.Conn, session *inputSession, key string, views chan streamRequest) error {
	var previous streamRequest
	first := true
	deliver := func(v streamRequest) {
		if first || previous != v {
			first = false
			previous = v
			select {
			case <-views:
			default:
			}
			views <- v
		}
	}
	for {
		events, err := readUSBInput(conn, deliver)
		if err != nil {
			return err
		}
		if session.apply(key, events) != 204 {
			return fmt.Errorf("USB input session expired or Windows rejected input")
		}
	}
}
