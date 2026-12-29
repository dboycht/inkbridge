package main

import "testing"

func BenchmarkStroke(b *testing.B) {
	const w, h, stride = 1180, 820, 2560 * 4
	src := make([]byte, h*stride)
	enc := newBandEncoder(w, h)
	packed := make([]byte, w*h*4)
	enc.encode(packed)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		src[400*stride+200]++
		enc.update(src, stride)
	}
}
