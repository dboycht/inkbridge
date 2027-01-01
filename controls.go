package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

type usbStatus struct {
	state                         projectionState
	device, backend, region, rate string
	address                       string
	effectiveFPS                  int
	missingService, missingADB    bool
	routeLost                     bool
}
type usbControl struct {
	limit   atomic.Int32
	mu      sync.Mutex
	current usbStatus
	notify  func()
}

const (
	targetIPad = iota
	targetAndroid
	targetCount
)

func nextTarget(t int) int { return (t + 1) % targetCount }

func targetName(t int) string {
	if t == targetAndroid {
		return "Android"
	}
	return "iPad"
}

func (c *usbControl) snapshot() usbStatus { c.mu.Lock(); defer c.mu.Unlock(); return c.current }
func (c *usbControl) change(f func(*usbStatus)) {
	c.mu.Lock()
	old := c.current
	f(&c.current)
	changed := old != c.current
	c.mu.Unlock()
	if changed && c.notify != nil {
		c.notify()
	}
}
func (c *usbControl) reset(state projectionState) {
	c.change(func(s *usbStatus) { *s = usbStatus{state: state} })
}
func (c *usbControl) effective(request int) int {
	limit := int(c.limit.Load())
	if request > 0 {
		return min(request, limit)
	}
	return limit
}
func validLimit(n int) bool { return n == 30 || n == 45 || n == 60 }
func readLimit(path string) int {
	b, err := os.ReadFile(path)
	if err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && validLimit(n) {
			return n
		}
	}
	return 60
}
func saveLimit(path string, n int) error {
	if path == "" || !validLimit(n) {
		return fmt.Errorf("invalid settings")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.Itoa(n)+"\n"), 0600)
}
