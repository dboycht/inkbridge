package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"inkbridge/internal/usbmux"
)

func runUSB(fps, longEdge, quality int) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, err := setDPI.Call(^uintptr(3)); ok == 0 {
		return fmt.Errorf("set per-monitor DPI awareness: %w", err)
	}
	fmt.Printf("InkBridge %s | USB stream | up to %d fps, %d px, JPEG %d\n", strings.TrimSpace(version), fps, longEdge, quality)
	fmt.Println("Open the updated InkBridge iPad app. Ctrl+C stops sharing.")
	lastMessage := ""
	for ctx.Err() == nil {
		conn, err := usbmux.Connect(ctx, usbmux.DialService, 48767)
		if err == nil {
			lastMessage = ""
			err = streamUSB(ctx, conn, fps, longEdge, quality)
		}
		if err != nil && ctx.Err() == nil && err.Error() != lastMessage {
			lastMessage = err.Error()
			fmt.Printf("USB unavailable: %s. Retrying automatically.\n", lastMessage)
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
	return nil
}

func streamUSB(ctx context.Context, conn net.Conn, fps, longEdge, quality int) error {
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	screen, err := openDesktopCapture(longEdge, true)
	if err != nil {
		return err
	}
	defer screen.close()
	session := inputSession{mouse: usbMouse{screen}}
	const key = "usb"
	if err := session.connect(key); err != nil {
		return err
	}
	inputDone := make(chan error, 1)
	go func() {
		err := receiveUSBInput(conn, &session, key)
		_ = conn.Close()
		inputDone <- err
	}()
	fmt.Printf("USB connected | primary %dx%d | streaming %dx%d\n",
		screen.width, screen.height, screen.frame.Rect.Dx(), screen.frame.Rect.Dy())
	frameErr := sendUSBVideo(ctx, conn, screen, fps, quality)
	_ = conn.Close()
	inputErr := <-inputDone
	if err := session.close(); err != nil {
		// Retry a failed button-up before opening another session.
		for tries := 0; tries < 3 && err != nil; tries++ {
			time.Sleep(25 * time.Millisecond)
			err = session.close()
		}
		if err != nil {
			return fmt.Errorf("could not release the USB mouse button: %w", err)
		}
	}
	if frameErr != nil {
		return frameErr
	}
	return inputErr
}

func sendUSBVideo(ctx context.Context, conn net.Conn, screen *desktop, fps, quality int) error {
	ticker := time.NewTicker(time.Second / time.Duration(fps))
	defer ticker.Stop()
	var packet bytes.Buffer
	var header [4]byte
	lastReport, frameCount := time.Now(), 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			packet.Reset()
			packet.Write(header[:])
			if err := screen.captureJPEG(&packet, quality); err != nil {
				return err
			}
			if err := writeUSBFrame(conn, packet.Bytes()); err != nil {
				return fmt.Errorf("send USB video: %w", err)
			}
			frameCount++
			now := time.Now()
			if elapsed := now.Sub(lastReport); elapsed >= 5*time.Second {
				fmt.Printf("USB send rate: %.1f fps\n", float64(frameCount)/elapsed.Seconds())
				lastReport, frameCount = now, 0
			}
		}
	}
}

type usbMouse struct{ *desktop }

func (m usbMouse) move(x, y float64) error {
	// Absolute input targets the primary monitor and preserves each move message.
	absolute := func(position float64, extent int) int32 {
		return int32(min(65535, (pixel(position, extent)*65536+32768)/extent))
	}
	return sendMouse(mouseInput{
		X: absolute(x, m.width), Y: absolute(y, m.height),
		Flags: 0x8000 | 0x2000 | 0x0001, // ABSOLUTE | MOVE_NOCOALESCE | MOVE
	})
}
