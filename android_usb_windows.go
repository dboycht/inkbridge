package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	androidUSBHandshakeTimeout = 3 * time.Second
	androidUSBReverseInterval  = 2 * time.Second
	androidPanelPort           = 8765
)

type androidUSBReverse struct {
	adb, serial string
	local       string
	port        int
	owned       bool
}

func runAndroidUSB(port, fps int) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	control := new(usbControl)
	control.limit.Store(int32(fps))
	return serveAndroidUSB(ctx, port, control)
}

// serveAndroidUSB shares the display until ctx ends. Setup failures return at
// once so the caller decides whether to retry.
func serveAndroidUSB(ctx context.Context, port int, control *usbControl) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, err := setDPI.Call(^uintptr(3)); ok == 0 {
		return fmt.Errorf("set per-monitor DPI awareness: %w", err)
	}
	control.reset(projectionWaiting)
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		return fmt.Errorf("open Android USB loopback listener: %w", err)
	}
	defer listener.Close()
	stopListener := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stopListener()
	key, err := newKey()
	if err != nil {
		return fmt.Errorf("create Android USB connection key: %w", err)
	}
	reverse, err := openAndroidUSBReverse(ctx, port)
	if err != nil {
		return err
	}
	defer reverse.close()
	address := fmt.Sprintf("inkbridge://127.0.0.1:%d/#%s", reverse.port, key)
	// The address survives every state change so the panel can offer it for copying.
	setAddress := func(state projectionState) {
		control.change(func(s *usbStatus) { *s = usbStatus{state: state, address: address} })
	}
	setAddress(projectionWaiting)
	fmt.Printf("InkBridge %s | Android USB | native pixels, lossless PNG | up to %d fps\n", strings.TrimSpace(version), control.limit.Load())
	fmt.Printf("Open this address in InkBridge on Android:\n  %s\n", address)
	fmt.Println("Ctrl+C stops sharing.")
	waitingForRoute := false
	for {
		if err := listener.SetDeadline(time.Now().Add(androidUSBReverseInterval)); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, os.ErrDeadlineExceeded) {
				checkCtx, cancel := context.WithTimeout(ctx, androidUSBReverseInterval)
				err := reverse.ensure(checkCtx)
				cancel()
				if ctx.Err() == nil && waitingForRoute != (err != nil) {
					waitingForRoute = err != nil
					control.change(func(s *usbStatus) { s.routeLost = waitingForRoute })
					if waitingForRoute {
						fmt.Printf("Waiting for Android USB route: %v\n", err)
					} else {
						fmt.Println("Android USB route ready. Reopen the same address on Android.")
					}
				}
				continue
			}
			return err
		}
		err = authenticateAndroidUSB(ctx, conn, key)
		if err == nil {
			setAddress(projectionConnecting)
			err = streamUSBWithGreeting(ctx, conn, control, writeAndroidUSBGreeting)
			if ctx.Err() == nil {
				setAddress(projectionWaiting)
			}
		}
		_ = conn.Close()
		if ctx.Err() == nil && err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
			fmt.Printf("Android USB connection ended: %v\n", err)
		}
	}
}

// serveAndroidUSBPanel keeps retrying the setup while adb or the device is
// unavailable, like the automatic retries of the iPad panel.
func serveAndroidUSBPanel(ctx context.Context, port int, control *usbControl) error {
	for ctx.Err() == nil {
		err := serveAndroidUSB(ctx, port, control)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			control.change(func(s *usbStatus) {
				*s = usbStatus{state: projectionWaiting, missingADB: strings.Contains(err.Error(), "Platform-Tools")}
			})
			fmt.Printf("Android USB unavailable: %v. Retrying automatically.\n", err)
		}
		timer := time.NewTimer(androidUSBReverseInterval)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
	return nil
}

func openAndroidUSBReverse(ctx context.Context, port int) (*androidUSBReverse, error) {
	adb, err := exec.LookPath("adb")
	if err != nil {
		return nil, fmt.Errorf("install Android SDK Platform-Tools and add adb to PATH: %w", err)
	}
	setupCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	serialOutput, err := exec.CommandContext(setupCtx, adb, "-d", "get-serialno").Output()
	serial := strings.TrimSpace(string(serialOutput))
	if err != nil || serial == "" || serial == "unknown" {
		return nil, fmt.Errorf("connect one Android device by USB, enable USB debugging, and accept its authorization prompt")
	}
	local := "tcp:" + strconv.Itoa(port)
	reverseOutput, err := exec.CommandContext(setupCtx, adb, "-s", serial, "reverse", "--no-rebind", "tcp:0", local).Output()
	if err != nil {
		return nil, fmt.Errorf("configure ADB reverse on the USB device: %w", err)
	}
	devicePort, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(string(reverseOutput)), "tcp:"))
	if err != nil || devicePort < 1 || devicePort > 65535 {
		return nil, fmt.Errorf("ADB reverse did not return a valid device port; update Android SDK Platform-Tools")
	}
	return &androidUSBReverse{adb: adb, serial: serial, local: local, port: devicePort, owned: true}, nil
}

func (r *androidUSBReverse) deviceEndpoint() string {
	return "tcp:" + strconv.Itoa(r.port)
}

func (r *androidUSBReverse) target(ctx context.Context) (string, error) {
	output, err := exec.CommandContext(ctx, r.adb, "-s", r.serial, "reverse", "--list").Output()
	if err != nil {
		return "", fmt.Errorf("previously selected USB device unavailable: %w", err)
	}
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if n := len(fields); n >= 2 && fields[n-2] == r.deviceEndpoint() {
			return fields[n-1], nil
		}
	}
	return "", nil
}

func (r *androidUSBReverse) ensure(ctx context.Context) error {
	target, err := r.target(ctx)
	if err != nil || target == r.local {
		return err
	}
	r.owned = false
	if target != "" {
		return fmt.Errorf("device port %d belongs to another ADB reverse mapping", r.port)
	}
	if err := exec.CommandContext(ctx, r.adb, "-s", r.serial, "reverse", "--no-rebind", r.deviceEndpoint(), r.local).Run(); err != nil {
		return fmt.Errorf("restore reverse mapping to device port %d: %w", r.port, err)
	}
	r.owned = true
	return nil
}

func (r *androidUSBReverse) close() {
	if !r.owned {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if target, err := r.target(ctx); err == nil && target == r.local {
		_ = exec.CommandContext(ctx, r.adb, "-s", r.serial, "reverse", "--remove", r.deviceEndpoint()).Run()
	}
}

func authenticateAndroidUSB(ctx context.Context, conn net.Conn, key string) error {
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	if err := conn.SetReadDeadline(time.Now().Add(androidUSBHandshakeTimeout)); err != nil {
		return err
	}
	var provided [32]byte
	if _, err := io.ReadFull(conn, provided[:]); err != nil {
		return err
	}
	if !equalKey(key, string(provided[:])) {
		return fmt.Errorf("invalid Android USB connection key")
	}
	return nil
}

func writeAndroidUSBGreeting(conn net.Conn, screen *desktop) error {
	if err := conn.SetWriteDeadline(time.Now().Add(androidUSBHandshakeTimeout)); err != nil {
		return err
	}
	var greeting [12]byte
	copy(greeting[:4], "IBU1")
	binary.BigEndian.PutUint32(greeting[4:8], uint32(screen.width))
	binary.BigEndian.PutUint32(greeting[8:12], uint32(screen.height))
	_, err := conn.Write(greeting[:])
	return err
}
