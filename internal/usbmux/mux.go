package usbmux

import (
	"context"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"math/bits"
	"net"
	"strconv"
	"time"
)

const (
	muxAddress = "127.0.0.1:27015"
	muxHeader  = 16
	muxVersion = 1
	muxPlist   = 8
)

type plistValue struct {
	XMLName xml.Name
	Text    string       `xml:",chardata"`
	Values  []plistValue `xml:",any"`
}

func (v plistValue) field(name string) plistValue {
	if v.XMLName.Local == "dict" {
		for i := 0; i+1 < len(v.Values); i += 2 {
			if v.Values[i].XMLName.Local == "key" && v.Values[i].Text == name {
				return v.Values[i+1]
			}
		}
	}
	return plistValue{}
}

func (v plistValue) number() (uint32, bool) {
	if v.XMLName.Local != "integer" {
		return 0, false
	}
	n, err := strconv.ParseUint(v.Text, 10, 32)
	return uint32(n), err == nil
}

type muxDial func(context.Context) (net.Conn, error)

func DialService(ctx context.Context) (net.Conn, error) {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp4", muxAddress)
	if err != nil {
		return nil, fmt.Errorf("Apple Mobile Device Service at %s is unavailable: %w", muxAddress, err)
	}
	return conn, nil
}

func exchangeMux(conn net.Conn, message, fields string) (plistValue, error) {
	body := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<plist version="1.0"><dict><key>MessageType</key><string>` + message + `</string>` +
		`<key>ProgName</key><string>InkBridge</string>` +
		`<key>ClientVersionString</key><string>InkBridge</string>` + fields + `</dict></plist>`
	packet := make([]byte, muxHeader, muxHeader+len(body))
	binary.LittleEndian.PutUint32(packet[0:4], uint32(muxHeader+len(body)))
	binary.LittleEndian.PutUint32(packet[4:8], muxVersion)
	binary.LittleEndian.PutUint32(packet[8:12], muxPlist)
	binary.LittleEndian.PutUint32(packet[12:16], 1)
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return plistValue{}, err
	}
	if _, err := conn.Write(append(packet, body...)); err != nil {
		return plistValue{}, err
	}
	if _, err := io.ReadFull(conn, packet); err != nil {
		return plistValue{}, err
	}
	length := binary.LittleEndian.Uint32(packet[0:4])
	if length <= muxHeader || length > 1<<20 ||
		binary.LittleEndian.Uint32(packet[4:8]) != muxVersion ||
		binary.LittleEndian.Uint32(packet[8:12]) != muxPlist ||
		binary.LittleEndian.Uint32(packet[12:16]) != 1 {
		return plistValue{}, fmt.Errorf("invalid usbmux response header")
	}
	response := make([]byte, length-muxHeader)
	if _, err := io.ReadFull(conn, response); err != nil {
		return plistValue{}, err
	}
	var decoded plistValue
	if err := xml.Unmarshal(response, &decoded); err != nil {
		return plistValue{}, fmt.Errorf("decode usbmux response: %w", err)
	}
	if decoded.XMLName.Local != "plist" || len(decoded.Values) != 1 || decoded.Values[0].XMLName.Local != "dict" {
		return plistValue{}, fmt.Errorf("invalid usbmux response plist")
	}
	return decoded.Values[0], nil
}

func usbDevice(ctx context.Context, dial muxDial) (uint32, error) {
	conn, err := dial(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	response, err := exchangeMux(conn, "ListDevices", "")
	if err != nil {
		return 0, fmt.Errorf("list Apple devices: %w", err)
	}
	list := response.field("DeviceList")
	if list.XMLName.Local != "array" {
		return 0, fmt.Errorf("Apple service did not return a device list")
	}
	var deviceID uint32
	for _, device := range list.Values {
		if device.field("Properties").field("ConnectionType").Text != "USB" {
			continue
		}
		id, ok := device.field("DeviceID").number()
		if !ok || id == 0 {
			return 0, fmt.Errorf("Apple service returned an invalid USB device ID")
		}
		if deviceID != 0 {
			return 0, fmt.Errorf("connect only the iPad being tested over USB and retry")
		}
		deviceID = id
	}
	if deviceID == 0 {
		return 0, fmt.Errorf("no USB Apple device; unlock the iPad and check it in Apple Devices")
	}
	return deviceID, nil
}

func Connect(ctx context.Context, dial func(context.Context) (net.Conn, error), port uint16) (net.Conn, error) {
	id, err := usbDevice(ctx, dial)
	if err != nil {
		return nil, err
	}
	conn, err := dial(ctx)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	// usbmux expects the device TCP port in network byte order inside the plist.
	fields := fmt.Sprintf(`<key>DeviceID</key><integer>%d</integer><key>PortNumber</key><integer>%d</integer>`,
		id, bits.ReverseBytes16(port))
	response, err := exchangeMux(conn, "Connect", fields)
	if err == nil {
		number, ok := response.field("Number").number()
		if response.field("MessageType").Text != "Result" || !ok {
			err = fmt.Errorf("Apple service returned an invalid Connect reply")
		} else if number != 0 {
			err = fmt.Errorf("device rejected port %d (usbmux result %d); open the matching InkBridge app on the iPad", port, number)
		}
	}
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open USB connection: %w", err)
	}
	return conn, nil
}
