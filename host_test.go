package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

type recordingMouse struct{ calls []string }

func (m *recordingMouse) move(x, y float64) error {
	m.calls = append(m.calls, fmt.Sprintf("move %d,%d", pixel(x, 1920), pixel(y, 1080)))
	return nil
}

func (m *recordingMouse) left(down bool) error {
	m.calls = append(m.calls, fmt.Sprintf("left %t", down))
	return nil
}

func (m *recordingMouse) wheel(delta int32) error {
	m.calls = append(m.calls, fmt.Sprintf("wheel %d", delta))
	return nil
}

func requestHost(handler http.Handler, method, path, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:58000"
	r.Header.Set("X-InkBridge-Key", key)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestViewerEndpoints(t *testing.T) {
	driver := &recordingMouse{}
	h, err := newHost(driver)
	if err != nil {
		t.Fatal(err)
	}
	api := h.handler()
	if w := requestHost(api, "GET", "/", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "<canvas") {
		t.Fatalf("viewer page: %d", w.Code)
	}
	if w := requestHost(api, "POST", "/connect", "invalid", ""); w.Code != 401 {
		t.Fatalf("invalid link: %d", w.Code)
	}
	w := requestHost(api, "POST", "/connect", h.linkKey, "")
	if w.Code != 200 {
		t.Fatalf("connect: %d", w.Code)
	}
	key := w.Body.String()
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 128, 72)), nil); err != nil {
		t.Fatal(err)
	}
	h.frames.publish(encoded.Bytes())
	if w := requestHost(api, "GET", "/frame", "", ""); w.Code != 401 {
		t.Fatalf("frame without key: %d", w.Code)
	}
	w = requestHost(api, "GET", "/frame?after=0", key, "")
	if w.Code != 200 || w.Header().Get("X-InkBridge-Frame") != "1" {
		t.Fatalf("frame: %d", w.Code)
	}
	decoded, err := jpeg.Decode(w.Body)
	if err != nil || decoded.Bounds().Size() != image.Pt(128, 72) {
		t.Fatalf("frame was not a 128x72 JPEG: %v", err)
	}
	body := `[{"kind":"down","x":0,"y":0},{"kind":"move","x":0.5,"y":0.5},{"kind":"up","x":1,"y":1},{"kind":"wheel","step":-2}]`
	if w := requestHost(api, "POST", "/input", key, body); w.Code != 204 {
		t.Fatalf("drag and scroll: %d", w.Code)
	}
	want := []string{"move 0,0", "left true", "move 960,540", "move 1919,1079", "left false", "wheel -240"}
	if !reflect.DeepEqual(driver.calls, want) {
		t.Fatalf("input order: got %v, want %v", driver.calls, want)
	}
	if w := requestHost(api, "POST", "/input", key, `[{"kind":"down","x":0,"y":0},{"kind":"wheel","step":999}]`); w.Code != 400 || len(driver.calls) != len(want) {
		t.Fatalf("invalid batch was not rejected atomically: %d, %v", w.Code, driver.calls)
	}
}

func TestAndroidRegionalViewport(t *testing.T) {
	h, err := newHost(&recordingMouse{})
	if err != nil {
		t.Fatal(err)
	}
	h.width, h.height = 2560, 1600
	h.regions = make(chan regionRequest, 1)
	api := h.handler()
	connect := httptest.NewRequest("POST", "http://127.0.0.1:8765/connect", nil)
	connect.RemoteAddr = "127.0.0.1:58000"
	connect.Header.Set("X-InkBridge-Key", h.linkKey)
	connect.Header.Set("X-InkBridge-Video", "roi1")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, connect)
	if w.Code != 200 || w.Header().Get("X-InkBridge-Desktop") != "2560,1600" || h.input.hasJPEGClient() {
		t.Fatalf("negotiation: %d %v", w.Code, w.Header())
	}
	key := w.Body.String()
	path := "/region?x=1200&y=550&w=2&h=2&after=4"
	if w = requestHost(api, "GET", path, "", ""); w.Code != 401 {
		t.Fatalf("unauthenticated region: %d", w.Code)
	}
	if w = requestHost(api, "GET", "/region?x=0&y=0&w=16384&h=16384&after=0", key, ""); w.Code != 400 {
		t.Fatalf("oversized region: %d", w.Code)
	}
	requests := make(chan regionRequest, 1)
	go func() {
		request := <-h.regions
		requests <- request
		encoder := newBandEncoder(2, 2)
		encoder.update(make([]byte, 16), 8)
		packet := encoder.videoPacket(h.width, h.height, request.viewRequest.region(h.width, h.height), true)[4:]
		request.result <- regionReply{packet: packet, id: 5, status: 200}
	}()
	w = requestHost(api, "GET", path, key, "")
	if w.Code != 200 || w.Header().Get("X-InkBridge-Frame") != "5" || w.Body.Len() < 20 {
		t.Fatalf("region response: %d %v", w.Code, w.Header())
	}
	request := <-requests
	if request.viewRequest != (viewRequest{X: 1200, Y: 550, W: 2, H: 2}) || request.after != 4 {
		t.Fatalf("region request: %v after %d", request.viewRequest, request.after)
	}
	if string(w.Body.Bytes()[:4]) != "ROI1" {
		t.Fatal("region packet is missing the ROI1 header")
	}
	decoded, err := png.Decode(bytes.NewReader(w.Body.Bytes()[20:]))
	if err != nil || decoded.Bounds().Size() != image.Pt(2, 2) {
		t.Fatalf("region did not contain a 2x2 PNG: %v", err)
	}
}

func TestDisconnectAndExpiredSessionReleaseLeftButton(t *testing.T) {
	for _, end := range []string{"disconnect", "timeout", "replace", "shutdown"} {
		t.Run(end, func(t *testing.T) {
			driver := &recordingMouse{}
			session := inputSession{mouse: driver}
			if err := session.connect("old-key"); err != nil {
				t.Fatal(err)
			}
			if code := session.apply("old-key", []inputEvent{{Kind: "down", X: 0.5, Y: 0.5}}); code != 204 {
				t.Fatalf("down: %d", code)
			}
			var err error
			switch end {
			case "disconnect":
				err = session.disconnect("old-key")
			case "timeout":
				session.expire(time.Now().Add(inputLease))
			case "replace":
				err = session.connect("new-key")
			case "shutdown":
				err = session.close()
			}
			if err != nil {
				t.Fatal(err)
			}
			if code := session.apply("old-key", []inputEvent{{Kind: "down"}}); code != 401 {
				t.Fatalf("stale input accepted: %d", code)
			}
			want := []string{"move 960,540", "left true", "left false"}
			if !reflect.DeepEqual(driver.calls, want) {
				t.Fatalf("release sequence: got %v, want %v", driver.calls, want)
			}
		})
	}
}
