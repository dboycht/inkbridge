package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"inkbridge/internal/usbmux"
)

const muxHeader = 16

func muxMock(exchange func(string, int) (string, error)) (func(context.Context) (net.Conn, error), <-chan error) {
	results := make(chan error, 2)
	count := 0
	return func(context.Context) (net.Conn, error) {
		client, server := net.Pipe()
		count++
		go func(number int) {
			defer server.Close()
			_ = server.SetDeadline(time.Now().Add(time.Second))
			results <- serveMuxMock(server, number, exchange)
		}(count)
		return client, nil
	}, results
}

func serveMuxMock(conn net.Conn, number int, exchange func(string, int) (string, error)) error {
	var header [muxHeader]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return err
	}
	size := binary.LittleEndian.Uint32(header[:4])
	if size < muxHeader || size > 10000 {
		return fmt.Errorf("bad mock request size %d", size)
	}
	body := make([]byte, size-muxHeader)
	if _, err := io.ReadFull(conn, body); err != nil {
		return err
	}
	response, err := exchange(string(body), number)
	if err != nil {
		return err
	}
	response = "<plist><dict>" + response + "</dict></plist>"
	binary.LittleEndian.PutUint32(header[:4], uint32(muxHeader+len(response)))
	_, err = conn.Write(append(header[:], response...))
	return err
}

func TestConnectUSBSelectsWiredDeviceAndEncodesPort(t *testing.T) {
	dial, results := muxMock(func(body string, number int) (string, error) {
		switch number {
		case 1:
			if !strings.Contains(body, `<key>MessageType</key><string>ListDevices</string>`) {
				return "", fmt.Errorf("first message was not ListDevices")
			}
			return `<key>DeviceList</key><array>` +
				`<dict><key>DeviceID</key><integer>5</integer><key>Properties</key><dict><key>ConnectionType</key><string>Network</string></dict></dict>` +
				`<dict><key>DeviceID</key><integer>7</integer><key>Properties</key><dict><key>ConnectionType</key><string>USB</string></dict></dict></array>`, nil
		case 2:
			for _, field := range []string{
				`<key>MessageType</key><string>Connect</string>`,
				`<key>DeviceID</key><integer>7</integer>`,
				`<key>PortNumber</key><integer>32190</integer>`, // 48765 = 0xbe7d, sent as 0x7dbe.
			} {
				if !strings.Contains(body, field) {
					return "", fmt.Errorf("Connect request missing %s", field)
				}
			}
			return `<key>MessageType</key><string>Result</string><key>Number</key><integer>0</integer>`, nil
		default:
			return "", fmt.Errorf("unexpected third request")
		}
	})
	conn, err := usbmux.Connect(context.Background(), dial, 48765)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
}

func TestConnectUSBRefusesNetworkOnlyDevice(t *testing.T) {
	dial, results := muxMock(func(_ string, _ int) (string, error) {
		return `<key>DeviceList</key><array><dict><key>DeviceID</key><integer>5</integer>` +
			`<key>Properties</key><dict><key>ConnectionType</key><string>Network</string></dict></dict></array>`, nil
	})
	if _, err := usbmux.Connect(context.Background(), dial, 48765); err == nil || !strings.Contains(err.Error(), "no USB Apple device") {
		t.Fatalf("connect with no USB device: %v", err)
	}
	if err := <-results; err != nil {
		t.Fatal(err)
	}
}

type recordingButton struct {
	pressed  chan struct{}
	released int
}

func (b *recordingButton) press() error {
	close(b.pressed)
	return nil
}

func (b *recordingButton) release() error {
	b.released++
	return nil
}

func TestProbeReleasesLeftAfterUnplugOrSilence(t *testing.T) {
	for _, mode := range []string{"unplug", "unresponsive"} {
		t.Run(mode, func(t *testing.T) {
			client, device := net.Pipe()
			defer device.Close()
			button := &recordingButton{pressed: make(chan struct{})}
			trigger := make(chan struct{}, 1)
			trigger <- struct{}{}
			deviceError := make(chan error, 1)
			go func() {
				var packet [messageSize]byte
				if _, err := io.ReadFull(device, packet[:]); err != nil {
					deviceError <- err
					return
				}
				copy(packet[:4], replyMagic)
				_, err := device.Write(packet[:])
				deviceError <- err
				if err == nil && mode == "unplug" {
					<-button.pressed
					_ = device.Close()
				}
			}()
			var log bytes.Buffer
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			result, err := runProbe(ctx, client, trigger, button, &log)
			if err == nil || result != (probeResult{roundTrips: 1, held: true, released: true}) || button.released != 1 {
				t.Fatalf("result = %+v, release calls = %d, error = %v", result, button.released, err)
			}
			if err := <-deviceError; err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(log.String(), "LEFT UP confirmed after session stopped.") {
				t.Fatal("release confirmation missing")
			}
		})
	}
}
