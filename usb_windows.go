package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"time"

	"inkbridge/internal/usbmux"
)

func runUSB(fps int) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, err := setDPI.Call(^uintptr(3)); ok == 0 {
		return fmt.Errorf("set per-monitor DPI awareness: %w", err)
	}
	fmt.Printf("InkBridge %s | USB 2x pixel viewport | native pixels, lossless PNG | up to %d fps\n", strings.TrimSpace(version), fps)
	fmt.Println("Open the updated InkBridge iPad app. Ctrl+C stops sharing.")
	lastMessage := ""
	for ctx.Err() == nil {
		conn, err := usbmux.Connect(ctx, usbmux.DialService, 48768)
		if err == nil {
			lastMessage = ""
			err = streamUSB(ctx, conn, fps)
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

func streamUSB(ctx context.Context, conn net.Conn, fps int) error {
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	screen, err := openDesktopCapture(0)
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
	views := make(chan viewRequest, 1)
	go func() {
		defer close(views)
		err := receiveUSBInput(conn, &session, key, views)
		_ = conn.Close()
		inputDone <- err
	}()
	fmt.Printf("USB connected | primary %dx%d\n", screen.width, screen.height)
	frameErr := sendUSBVideo(ctx, conn, screen, fps, views)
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

func sendUSBVideo(ctx context.Context, conn net.Conn, screen *desktop, fps int, views <-chan viewRequest) error {
	view, ok := <-views
	if !ok {
		return nil
	}
	gpu, err := openGPU(screen.width, screen.height)
	if err != nil {
		fmt.Printf("DXGI unavailable: %v; using regional GDI\n", err)
	} else {
		fmt.Println("DXGI D3D11 region capture enabled")
	}
	source := regionCapture{gpu: gpu}
	defer source.close()
	ticker := time.NewTicker(time.Second / time.Duration(fps))
	defer ticker.Stop()
	var encoder *bandEncoder
	lastReport := time.Now()
	var lastSend time.Time
	var captures, frames, changed, size int
	var capture, encode, write time.Duration
	activeTimes := make([]time.Duration, 0, 6*fps)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			select {
			case view, ok = <-views:
				if !ok {
					return nil
				}
			default:
			}
			r := view.region(screen.width, screen.height)
			moved := source.last != r
			if encoder == nil || encoder.width != r.Dx() || encoder.height != r.Dy() {
				encoder = newBandEncoder(r.Dx(), r.Dy())
				fmt.Printf("Capture and encode %dx%d | %.1f%% of desktop\n", r.Dx(), r.Dy(), 100*float64(r.Dx()*r.Dy())/float64(screen.width*screen.height))
			}
			start := time.Now()
			if err := source.capture(screen, r); err != nil {
				return err
			}
			captured := time.Now()
			var pixels []byte
			if source.fresh {
				pixels = screen.pixels
			}
			n := encoder.update(pixels, screen.width*4)
			ready := time.Now()
			captures++
			capture += captured.Sub(start)
			encode += ready.Sub(captured)
			// Keep the viewer's three-second watchdog alive on static desktops.
			if moved || n > 0 || ready.Sub(lastSend) >= 500*time.Millisecond {
				packet := encoder.videoPacket(screen.width, screen.height, r, view.W > 0)
				if err := writeUSBFrame(conn, packet); err != nil {
					return fmt.Errorf("send USB video: %w", err)
				}
				lastSend = time.Now()
				if moved || n > 0 {
					activeTimes = append(activeTimes, lastSend.Sub(start))
				}
				write += lastSend.Sub(ready)
				frames++
				changed += n
				size += len(packet)
			}
			now := time.Now()
			if elapsed := now.Sub(lastReport).Seconds(); elapsed >= 5 {
				ms := func(d time.Duration, count int) float64 {
					return float64(d) / float64(time.Millisecond) / float64(max(1, count))
				}
				fmt.Printf("USB send rate: %.1f fps | scan %.1f fps | capture %.2f ms | encode %.2f ms | write %.2f ms | %.0f KiB/frame | changed %.1f/%d bands\n", float64(frames)/elapsed, float64(captures)/elapsed, ms(capture, captures), ms(encode, captures), ms(write, frames), float64(size)/1024/float64(max(1, frames)), float64(changed)/float64(max(1, frames)), len(encoder.bands))
				if len(activeTimes) > 0 {
					slices.Sort(activeTimes)
					p95 := activeTimes[(len(activeTimes)*95-1)/100]
					fmt.Printf("Active host capture-to-write: p95 %.2f ms | max %.2f ms | %d frames\n", ms(p95, 1), ms(activeTimes[len(activeTimes)-1], 1), len(activeTimes))
					activeTimes = activeTimes[:0]
				}
				lastReport = now
				captures, frames, changed, size = 0, 0, 0, 0
				capture, encode, write = 0, 0, 0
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
