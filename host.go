package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

const inputLease = 2 * time.Second

//go:embed web/*
var webFiles embed.FS

//go:generate go run ./internal/appicon
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --manifest none --icon out/windows-icon.png --out inkbridge_icon

//go:embed version.txt
var version string

type mouse interface {
	move(x, y float64) error
	left(down bool) error
	wheel(delta int32) error
}

type inputEvent struct {
	Kind string  `json:"kind"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Step int32   `json:"step"`
}

func (e inputEvent) valid() bool {
	switch e.Kind {
	case "down", "move", "up":
		return e.X >= 0 && e.X <= 1 && e.Y >= 0 && e.Y <= 1
	case "cancel":
		return true
	case "wheel":
		return e.Step != 0 && e.Step >= -10 && e.Step <= 10
	default:
		return false
	}
}

func pixel(position float64, size int) int {
	return int(math.Round(position * float64(size-1)))
}

type inputSession struct {
	mu       sync.Mutex
	mouse    mouse
	key      string
	deadline time.Time
	down     bool
	closed   bool
	regional bool
}

func equalKey(key, provided string) bool {
	return key != "" && subtle.ConstantTimeCompare([]byte(key), []byte(provided)) == 1
}

func newKey() (string, error) {
	var raw [16]byte
	_, err := rand.Read(raw[:])
	return hex.EncodeToString(raw[:]), err
}

// All changes to a session and its mouse state run under the same lock.
func (s *inputSession) release() error {
	if !s.down {
		return nil
	}
	if err := s.mouse.left(false); err != nil {
		return err
	}
	s.down = false
	return nil
}

func (s *inputSession) connect(key string) error {
	return s.connectVideo(key, false)
}

func (s *inputSession) connectVideo(key string, regional bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("input host is closed")
	}
	s.key = ""
	if err := s.release(); err != nil {
		return err
	}
	s.key = key
	s.regional = regional
	s.deadline = time.Now().Add(inputLease)
	return nil
}

func (s *inputSession) active(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return equalKey(s.key, key) && time.Now().Before(s.deadline)
}

func (s *inputSession) hasJPEGClient() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.regional && s.key != "" && time.Now().Before(s.deadline)
}

func (s *inputSession) hasRegionalClient(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.regional && equalKey(s.key, key) && time.Now().Before(s.deadline)
}

func (s *inputSession) expire(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.key == "" || !now.Before(s.deadline) {
		s.key = ""
		// Retry on the next tick if Windows rejected the release.
		_ = s.release()
	}
}

func (s *inputSession) disconnect(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if equalKey(s.key, key) {
		s.key = ""
		return s.release()
	}
	return nil
}

func (s *inputSession) close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.key = ""
	return s.release()
}

func (s *inputSession) apply(key string, events []inputEvent) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !equalKey(s.key, key) || !time.Now().Before(s.deadline) {
		return http.StatusUnauthorized
	}
	for _, event := range events {
		if err := s.applyEvent(event); err != nil {
			s.key = ""
			_ = s.release()
			return http.StatusServiceUnavailable
		}
	}
	s.deadline = time.Now().Add(inputLease)
	return http.StatusNoContent
}

func (s *inputSession) applyEvent(e inputEvent) error {
	switch e.Kind {
	case "cancel":
		return s.release()
	case "wheel":
		return s.mouse.wheel(e.Step * 120)
	case "down":
		if err := s.mouse.move(e.X, e.Y); err != nil {
			return err
		}
		if !s.down {
			if err := s.mouse.left(true); err != nil {
				return err
			}
			s.down = true
		}
	case "move", "up":
		if s.down {
			if err := s.mouse.move(e.X, e.Y); err != nil {
				return err
			}
			if e.Kind == "up" {
				return s.release()
			}
		}
	}
	return nil
}

type latestFrame struct {
	mu      sync.Mutex
	image   []byte
	id      uint64
	updated chan struct{}
}

func (f *latestFrame) publish(image []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.image = image
	f.id++
	close(f.updated)
	f.updated = make(chan struct{})
}

func (f *latestFrame) after(ctx context.Context, previous uint64) ([]byte, uint64) {
	for {
		f.mu.Lock()
		if f.id > previous {
			image, id := f.image, f.id
			f.mu.Unlock()
			return image, id
		}
		updated := f.updated
		f.mu.Unlock()
		select {
		case <-updated:
		case <-ctx.Done():
			return nil, 0
		}
	}
}

type host struct {
	linkKey       string
	input         inputSession
	frames        latestFrame
	regions       chan regionRequest
	width, height int
}

func newHost(driver mouse) (*host, error) {
	key, err := newKey()
	if err != nil {
		return nil, err
	}
	return &host{
		linkKey: key,
		input:   inputSession{mouse: driver},
		frames:  latestFrame{updated: make(chan struct{})},
	}, nil
}

func localIPv4(ip netip.Addr) bool {
	return ip.Is4() && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

func localHostPort(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && localIPv4(ip)
}

func (h *host) handler() http.Handler {
	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(assets))
	mux.HandleFunc("POST /connect", h.connect)
	mux.HandleFunc("POST /input", h.receiveInput)
	mux.HandleFunc("POST /disconnect", h.disconnect)
	mux.HandleFunc("GET /frame", h.frame)
	mux.HandleFunc("GET /region", h.region)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'")
		if !localHostPort(r.Host) || !localHostPort(r.RemoteAddr) ||
			(r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) {
			http.Error(w, "Local connections only", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func requestKey(r *http.Request) string {
	return r.Header.Get("X-InkBridge-Key")
}

func (h *host) connect(w http.ResponseWriter, r *http.Request) {
	if !equalKey(h.linkKey, requestKey(r)) {
		http.Error(w, "Invalid connection link", http.StatusUnauthorized)
		return
	}
	regional := r.Header.Get("X-InkBridge-Video") == "roi1"
	if regional && h.regions == nil {
		w.WriteHeader(http.StatusNotImplemented)
		return
	}
	key, err := newKey()
	if err != nil || h.input.connectVideo(key, regional) != nil {
		http.Error(w, "Could not open input session", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if regional {
		w.Header().Set("X-InkBridge-Desktop", strconv.Itoa(h.width)+","+strconv.Itoa(h.height))
	}
	_, _ = io.WriteString(w, key)
}

func (h *host) receiveInput(w http.ResponseWriter, r *http.Request) {
	key := requestKey(r)
	if !h.input.active(key) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	var events []inputEvent
	if decoder.Decode(&events) != nil || events == nil || len(events) > 64 ||
		!errors.Is(decoder.Decode(new(any)), io.EOF) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	for _, event := range events {
		if !event.valid() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	w.WriteHeader(h.input.apply(key, events))
}

func (h *host) disconnect(w http.ResponseWriter, r *http.Request) {
	if err := h.input.disconnect(requestKey(r)); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *host) frame(w http.ResponseWriter, r *http.Request) {
	key := requestKey(r)
	if !h.input.active(key) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	image, id := h.frames.after(ctx, after)
	if !h.input.active(key) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if image == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-InkBridge-Frame", strconv.FormatUint(id, 10))
	_, _ = w.Write(image)
}
