package main

import (
	"bytes"
	"image"
	"image/png"
	"math/rand"
	"testing"
)

func TestBandFrames(t *testing.T) {
	for _, dim := range [][2]int{{1, 1}, {19, 32}, {1024, 99}, {2560, 1600}} {
		w, h := dim[0], dim[1]
		enc := newBandEncoder(w, h)
		src := make([]byte, w*h*4)
		if h < 100 {
			rand.New(rand.NewSource(7)).Read(src)
		}
		for i, want := range []int{len(enc.bands), 0, 1, 1, 0} {
			if i == 2 {
				src[len(src)-4]++
			}
			if i == 3 {
				src[2]++
			}
			packet, n := enc.encode(src)
			if n != want {
				t.Fatalf("changed %d want %d", n, want)
			}
			got, err := png.Decode(bytes.NewReader(packet[4:]))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds() != image.Rect(0, 0, w, h) {
				t.Fatal(got.Bounds())
			}
			pix := got.(*image.RGBA).Pix
			for j := 0; j < len(src); j += 4 {
				if pix[j] != src[j+2] || pix[j+1] != src[j+1] || pix[j+2] != src[j] || pix[j+3] != 255 {
					t.Fatalf("wrong pixel %d", j/4)
				}
			}
		}
	}
}

func BenchmarkUSB(b *testing.B) {
	const w, h = 2560, 1600
	frame := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(frame.Pix); i += 4 {
		v := byte((i/4/w/30+i/4%w/120)%2*100 + 100)
		frame.Pix[i], frame.Pix[i+1], frame.Pix[i+2], frame.Pix[i+3] = v, v, v, 255
	}
	b.Run("PNG", func(b *testing.B) {
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: new(benchPool)}
		for i := 0; i < b.N; i++ {
			frame.Pix[0]++
			buf.Reset()
			if err := enc.Encode(&buf, frame); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(buf.Len()), "bytes/frame")
	})
	for _, mode := range []string{"one-band", "all-bands"} {
		b.Run(mode, func(b *testing.B) {
			e := newBandEncoder(w, h)
			e.encode(frame.Pix)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				for j := 0; j < len(frame.Pix); j += w * 4 * bandRows {
					frame.Pix[j]++
					if mode == "one-band" {
						break
					}
				}
				e.encode(frame.Pix)
			}
			b.ReportMetric(float64(len(e.packet)-regionHeader+4), "bytes/frame")
		})
	}
}

type benchPool struct{ p *png.EncoderBuffer }

func (p *benchPool) Get() *png.EncoderBuffer  { return p.p }
func (p *benchPool) Put(v *png.EncoderBuffer) { p.p = v }
