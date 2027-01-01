//go:build !lite

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"time"
)

func main() {
	panelFlag := flag.Bool("panel", false, "open the USB control panel")
	port := flag.Int("port", 8765, "LAN port for the iPad viewer")
	usb := flag.Bool("usb", false, "share the primary display over USB to the InkBridge iPad app")
	gpuCheck := flag.Bool("gpu-check", false, "test primary GPU region readback without saving pixels")
	usbFPS := flag.Int("usb-fps", 60, "maximum USB frames per second")
	versionFlag := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *versionFlag {
		fmt.Println("InkBridge", strings.TrimSpace(version))
		return
	}
	if *panelFlag {
		runPanel()
		return
	}
	if *port < 1 || *port > 65535 {
		fmt.Fprintln(os.Stderr, "Port must be between 1 and 65535.")
		os.Exit(2)
	}
	start := func() error { return run(*port) }
	if *usb {
		if *usbFPS < 10 || *usbFPS > 60 {
			fmt.Fprintln(os.Stderr, "USB fps must be between 10 and 60.")
			os.Exit(2)
		}
		start = func() error { return runUSB(*usbFPS) }
	}
	if *gpuCheck {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		start = func() error {
			if ok, _, err := setDPI.Call(^uintptr(3)); ok == 0 {
				return err
			}
			return checkGPU()
		}
	}
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, "InkBridge:", err)
		fmt.Fprintln(os.Stderr, "Press Enter to close.")
		_, _ = fmt.Scanln()
		os.Exit(1)
	}
}

func run(port int) error {
	// Screen DC acquisition, use and release must stay on one OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d, err := openDesktop()
	if err != nil {
		return err
	}
	defer d.close()
	h, err := newHost(d)
	if err != nil {
		return err
	}
	h.width, h.height = d.width, d.height
	h.regions = make(chan regionRequest)
	regional := new(lanRegionCapture)
	defer regional.close()
	listener, err := net.Listen("tcp4", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler: h.handler(), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second,
		WriteTimeout: 3 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192,
	}
	defer func() {
		if err := h.input.close(); err != nil {
			fmt.Fprintln(os.Stderr, "Could not release the mouse button:", err)
		}
		_ = server.Close()
	}()
	serving := make(chan error, 1)
	go func() { serving <- server.Serve(listener) }()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		timer := time.NewTicker(50 * time.Millisecond)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				h.input.expire(time.Now())
			}
		}
	}()

	fmt.Printf("InkBridge %s | primary display %d x %d\n", strings.TrimSpace(version), d.width, d.height)
	fmt.Println("Open a link below in InkBridge on Android or Safari on iPad. Ctrl+C stops sharing.")
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address.String())
		if err == nil && localIPv4(prefix.Addr()) && !prefix.Addr().IsLoopback() {
			fmt.Printf("  http://%s:%d/#%s\n", prefix.Addr(), port, h.linkKey)
		}
	}
	fmt.Printf("  http://127.0.0.1:%d/#%s (this PC only)\n", port, h.linkKey)

	ticker := time.NewTicker(time.Second / 20)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-serving:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case request := <-h.regions:
			if request.ctx.Err() != nil || !h.input.hasRegionalClient(request.key) {
				request.result <- regionReply{status: http.StatusUnauthorized}
				continue
			}
			reply, err := regional.capture(request.viewRequest, request.after)
			if err != nil {
				fmt.Fprintln(os.Stderr, "Android region capture:", err)
				reply = regionReply{status: http.StatusServiceUnavailable}
				regional.close()
				*regional = lanRegionCapture{}
			}
			request.result <- reply
		case <-ticker.C:
			if !h.input.hasJPEGClient() {
				continue
			}
			frame, err := d.capture()
			if err != nil {
				return err
			}
			h.frames.publish(frame)
		}
	}
}
