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
	"syscall"
	"time"
)

const (
	androidUSBHandshakeTimeout = 3 * time.Second
	androidUSBReverseInterval  = 2 * time.Second
	androidPanelPort           = 8765
	// The Android app always connects to this device-side port of the adb reverse tunnel.
	androidUSBDevicePort = 48769
	androidAppComponent  = "com.inkbridge.android/.MainActivity"
	// CREATE_NO_WINDOW. The panel has no console, so Windows would otherwise open a
	// visible one for every adb client it starts and take the foreground each time.
	createNoWindow = 0x08000000
)

// adbCommand runs one adb client without a console window.
func adbCommand(ctx context.Context, adb string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, adb, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	return cmd
}

type androidUSBReverse struct {
	adb, serial string
	local       string
	owned       bool
}

// Setup failures the panel can explain; anything else is unexpected.
var (
	errADBMissing      = errors.New("install Android SDK Platform-Tools and add adb to PATH")
	errNoAndroidDevice = errors.New("connect one Android device by USB, enable USB debugging, and accept its authorization prompt")
)

func runAndroidUSB(port, fps int) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// Process DPI is set here for the CLI only; the panel has set it before its window exists.
	if ok, _, err := setDPI.Call(^uintptr(3)); ok == 0 {
		return fmt.Errorf("set per-monitor DPI awareness: %w", err)
	}
	control := new(usbControl)
	control.limit.Store(int32(fps))
	return serveAndroidUSB(ctx, port, control)
}

// serveAndroidUSB shares the display until ctx ends. Setup failures return at
// once so the caller decides whether to retry. It must not touch process DPI:
// the panel already set it, and a second call is rejected.
func serveAndroidUSB(ctx context.Context, port int, control *usbControl) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	control.reset(projectionWaiting)
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		return fmt.Errorf("open Android USB loopback listener: %w", err)
	}
	defer listener.Close()
	stopListener := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stopListener()
	reverse, err := openAndroidUSBReverse(ctx, port)
	if err != nil {
		return err
	}
	defer reverse.close()
	fmt.Printf("InkBridge %s | Android USB | native pixels, lossless PNG | up to %d fps\n", strings.TrimSpace(version), control.limit.Load())
	fmt.Println("InkBridge on Android opens and connects by itself. Ctrl+C stops sharing.")
	launchAndroidApp(ctx, reverse)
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
						fmt.Println("Android USB route ready. Reopening InkBridge on Android.")
						launchAndroidApp(ctx, reverse)
					}
				}
				continue
			}
			return err
		}
		// The USB link is physically private, so no key is exchanged; the host greets first.
		control.reset(projectionConnecting)
		err = streamUSBWithGreeting(ctx, conn, control, writeAndroidUSBGreeting)
		if ctx.Err() == nil {
			control.reset(projectionWaiting)
		}
		_ = conn.Close()
		if ctx.Err() == nil && err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
			fmt.Printf("Android USB connection ended: %v\n", err)
		}
	}
}

// launchAndroidApp brings the app forward and asks it to connect, so starting
// the share on Windows needs nothing on the phone.
func launchAndroidApp(ctx context.Context, r *androidUSBReverse) {
	output, err := adbCommand(ctx, r.adb, "-s", r.serial, "shell", "am", "start", "-n", androidAppComponent, "--ez", "autoconnect", "true").CombinedOutput()
	if err != nil {
		fmt.Printf("Open InkBridge on Android and tap Connect. (%s)\n", strings.TrimSpace(string(output)))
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
			known := errors.Is(err, errADBMissing) || errors.Is(err, errNoAndroidDevice)
			control.change(func(s *usbStatus) {
				*s = usbStatus{state: projectionWaiting, missingADB: errors.Is(err, errADBMissing), setupFailed: !known}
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
		return nil, fmt.Errorf("%w: %w", errADBMissing, err)
	}
	setupCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	serialOutput, err := adbCommand(setupCtx, adb, "-d", "get-serialno").Output()
	serial := strings.TrimSpace(string(serialOutput))
	if err != nil || serial == "" || serial == "unknown" {
		return nil, errNoAndroidDevice
	}
	local := "tcp:" + strconv.Itoa(port)
	// A fixed device port keeps the app free of any address; rebind replaces a stale mapping.
	if err := adbCommand(setupCtx, adb, "-s", serial, "reverse", "tcp:"+strconv.Itoa(androidUSBDevicePort), local).Run(); err != nil {
		return nil, fmt.Errorf("configure ADB reverse on the USB device: %w", err)
	}
	return &androidUSBReverse{adb: adb, serial: serial, local: local, owned: true}, nil
}

func (r *androidUSBReverse) deviceEndpoint() string {
	return "tcp:" + strconv.Itoa(androidUSBDevicePort)
}

func (r *androidUSBReverse) target(ctx context.Context) (string, error) {
	output, err := adbCommand(ctx, r.adb, "-s", r.serial, "reverse", "--list").Output()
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
	if err := adbCommand(ctx, r.adb, "-s", r.serial, "reverse", r.deviceEndpoint(), r.local).Run(); err != nil {
		return fmt.Errorf("restore reverse mapping to device port %d: %w", androidUSBDevicePort, err)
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
		_ = adbCommand(ctx, r.adb, "-s", r.serial, "reverse", "--remove", r.deviceEndpoint()).Run()
	}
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
