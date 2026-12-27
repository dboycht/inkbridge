package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	requestMagic = "IBP1"
	replyMagic   = "IBP2"
	messageSize  = 12
	pingInterval = 250 * time.Millisecond
	pingTimeout  = 800 * time.Millisecond
	holdLimit    = 15 * time.Second
)

type leftButton interface {
	press() error
	release() error
}

type probeResult struct {
	roundTrips uint64
	held       bool
	released   bool
}

func ping(conn net.Conn, number uint64, timeout time.Duration) error {
	var packet [messageSize]byte
	copy(packet[:4], requestMagic)
	binary.BigEndian.PutUint64(packet[4:], number)
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	if _, err := conn.Write(packet[:]); err != nil {
		return err
	}
	if _, err := io.ReadFull(conn, packet[:]); err != nil {
		return err
	}
	if string(packet[:4]) != replyMagic || binary.BigEndian.Uint64(packet[4:]) != number {
		return errors.New("iPad reply did not match the probe request")
	}
	return nil
}

func runProbe(ctx context.Context, conn net.Conn, trigger <-chan struct{}, button leftButton, output io.Writer) (result probeResult, err error) {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	var releaseAt time.Time
	defer func() {
		if result.held && !result.released {
			if releaseErr := button.release(); releaseErr != nil {
				err = errors.Join(err, releaseErr)
			} else {
				result.released = true
				fmt.Fprintln(output, "LEFT UP confirmed after session stopped.")
			}
		}
	}()
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return result, nil
		}
		started := time.Now()
		if err := ping(conn, result.roundTrips+1, pingTimeout); err != nil {
			if ctx.Err() != nil {
				return result, nil
			}
			return result, fmt.Errorf("USB session ended: %w", err)
		}
		result.roundTrips++
		if result.roundTrips == 1 || result.roundTrips%4 == 0 {
			fmt.Fprintf(output, "Windows -> iPad -> Windows #%d  RTT %s\n", result.roundTrips, time.Since(started).Round(time.Microsecond))
		}
		if result.held && !result.released && !time.Now().Before(releaseAt) {
			if err := button.release(); err != nil {
				return result, err
			}
			result.released = true
			fmt.Fprintln(output, "LEFT UP confirmed by the 15-second hold limit. Repeat to test unplugging.")
		}
		select {
		case <-ctx.Done():
			return result, nil
		case <-trigger:
			trigger = nil
			if ctx.Err() != nil {
				return result, nil
			}
			if err := button.press(); err != nil {
				return result, err
			}
			result.held = true
			releaseAt = time.Now().Add(holdLimit)
			fmt.Fprintln(output, "LEFT DOWN confirmed. Unplug the iPad data cable now.")
		case <-ticker.C:
		}
	}
}
