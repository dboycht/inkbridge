package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
	"unsafe"

	"inkbridge/internal/usbmux"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	sendInput        = user32.NewProc("SendInput")
	getAsyncKeyState = user32.NewProc("GetAsyncKeyState")
)

type windowsLeftButton struct{}

func leftIsDown() bool {
	state, _, _ := getAsyncKeyState.Call(1) // VK_LBUTTON is the physical left button.
	return uint16(state)&0x8000 != 0
}

func sendLeft(flags uint32) error {
	// The nested structure supplies the native INPUT union alignment on Windows x64.
	input := struct {
		Kind  uint32
		Mouse struct {
			X, Y              int32
			Data, Flags, Time uint32
			Extra             uintptr
		}
	}{}
	input.Mouse.Flags = flags
	count, _, err := sendInput.Call(1, uintptr(unsafe.Pointer(&input)), unsafe.Sizeof(input))
	if count != 1 {
		return fmt.Errorf("Windows SendInput could not change the left button: %w", err)
	}
	return nil
}

func (b windowsLeftButton) press() error {
	if leftIsDown() {
		return fmt.Errorf("the left button is already down; release it and restart the probe")
	}
	if err := sendLeft(0x0002); err != nil { // MOUSEEVENTF_LEFTDOWN
		return err
	}
	deadline := time.Now().Add(150 * time.Millisecond)
	for !leftIsDown() {
		if !time.Now().Before(deadline) {
			return errors.Join(fmt.Errorf("Windows did not confirm that the left button is down"), b.release())
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func (windowsLeftButton) release() error {
	deadline := time.Now().Add(400 * time.Millisecond)
	for {
		err := sendLeft(0x0004) // MOUSEEVENTF_LEFTUP
		time.Sleep(25 * time.Millisecond)
		if err == nil && !leftIsDown() {
			return nil
		}
		if !time.Now().Before(deadline) {
			if err != nil {
				return err
			}
			return fmt.Errorf("Windows did not confirm that the left button is up")
		}
	}
}

func main() {
	holdTest := flag.Bool("hold-test", false, "press Enter to start the left-button unplug test")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Println("InkBridge USB Probe | Apple Mobile Device Service | USB devices only")
	conn, err := usbmux.Connect(ctx, usbmux.DialService, 48765)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprintln(os.Stderr, "Press Enter to close.")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
	var trigger <-chan struct{}
	if *holdTest {
		enter := make(chan struct{}, 1)
		trigger = enter
		fmt.Println("Place the mouse on an empty area. After a round trip appears, press Enter once to hold Left Down.")
		go func() {
			if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err == nil {
				enter <- struct{}{}
			}
		}()
	}
	result, err := runProbe(ctx, conn, trigger, windowsLeftButton{}, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	fmt.Printf("Round trips: %d | Left Down confirmed: %t | Left Up confirmed: %t\n", result.roundTrips, result.held, result.released)
	if !*holdTest && ctx.Err() == nil {
		fmt.Println("Press Enter to close.")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	if result.roundTrips == 0 || (result.held && !result.released) {
		os.Exit(1)
	}
}
