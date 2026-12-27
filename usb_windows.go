package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"inkbridge/internal/usbmux"
)

func runUSB() (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	conn, err := usbmux.Connect(ctx, usbmux.DialService, 48766)
	if err != nil {
		return err
	}
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	screen, err := openDesktop()
	if err != nil {
		return err
	}
	defer screen.close()
	session := inputSession{mouse: screen}
	const sessionKey = "usb"
	if err := session.connect(sessionKey); err != nil {
		return err
	}
	defer func() {
		if releaseErr := session.close(); releaseErr != nil {
			err = fmt.Errorf("release USB input: %w", releaseErr)
		}
	}()
	fmt.Printf("InkBridge %s | USB | primary display %d x %d\n", strings.TrimSpace(version), screen.width, screen.height)
	fmt.Println("Ctrl+C stops sharing.")

	ticker := time.NewTicker(time.Second / 20)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			frame, err := screen.capture()
			if err != nil {
				return err
			}
			events, err := exchangeUSBFrame(conn, frame)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return fmt.Errorf("USB session ended: %w", err)
			}
			if session.apply(sessionKey, events) != 204 {
				return fmt.Errorf("USB input session expired or Windows rejected input")
			}
		}
	}
}
