package main

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

type regionRequest struct {
	ctx context.Context
	key string
	viewRequest
	after  uint64
	result chan regionReply
}

type regionReply struct {
	packet []byte
	id     uint64
	status int
}

func (h *host) region(w http.ResponseWriter, r *http.Request) {
	key := requestKey(r)
	if !h.input.hasRegionalClient(key) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	query := r.URL.Query()
	var view viewRequest
	for i, dst := range []*int{&view.X, &view.Y, &view.W, &view.H} {
		value, err := strconv.Atoi(query.Get([...]string{"x", "y", "w", "h"}[i]))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		*dst = value
	}
	after, err := strconv.ParseUint(query.Get("after"), 10, 64)
	if err != nil || !view.valid() || view.W*view.H > 16*1024*1024 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	request := regionRequest{ctx: ctx, key: key, viewRequest: view, after: after, result: make(chan regionReply, 1)}
	select {
	case h.regions <- request:
	case <-ctx.Done():
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	select {
	case reply := <-request.result:
		if !h.input.hasRegionalClient(key) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if reply.status != http.StatusOK {
			w.WriteHeader(reply.status)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(reply.packet)))
		w.Header().Set("X-InkBridge-Frame", strconv.FormatUint(reply.id, 10))
		_, _ = w.Write(reply.packet)
	case <-ctx.Done():
		w.WriteHeader(http.StatusServiceUnavailable)
	}
}
