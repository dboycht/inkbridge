package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/adler32"
	"hash/crc32"
	"runtime"
	"sync"
)

// Each band starts with an unfiltered scanline and a fresh DEFLATE
// dictionary. A sync flush ends it on a byte boundary, so cached bands
// can be joined in row order without referencing previous frame data.
const bandRows = 32

type pngBand struct {
	data bytes.Buffer
	sum  uint32
	size int
}
type bandWorker struct {
	writer *flate.Writer
	raw    []byte
}
type bandEncoder struct {
	width, height int
	previous      []byte
	bands         []pngBand
	workers       []bandWorker
	packet        []byte
}

func newBandEncoder(w, h int) *bandEncoder {
	n := (h + bandRows - 1) / bandRows
	e := &bandEncoder{width: w, height: h, previous: make([]byte, w*h*4), bands: make([]pngBand, n), workers: make([]bandWorker, min(n, 6, runtime.GOMAXPROCS(0)))}
	for i := range e.workers {
		e.workers[i].writer, _ = flate.NewWriter(nil, flate.BestSpeed)
		e.workers[i].raw = make([]byte, (3*w+1)*bandRows)
	}
	return e
}

func (w *bandWorker) compress(b *pngBand, pixels []byte, width int) {
	stride := 4 * width
	row := 3*width + 1
	raw := w.raw[:len(pixels)/stride*row]
	for y := 0; y < len(pixels)/stride; y++ {
		src := pixels[y*stride:][:stride]
		dst := raw[y*row:][:row]
		dst[0] = 0
		for x, j := 0, 1; x < stride; x, j = x+4, j+3 {
			dst[j], dst[j+1], dst[j+2] = src[x+2], src[x+1], src[x]
		}
	}
	// Apply PNG Up backwards so the preceding row is still unfiltered.
	for i := len(raw) - row; i >= row; i -= row {
		raw[i] = 2
		for j := i + 1; j < i+row; j++ {
			raw[j] -= raw[j-row]
		}
	}
	b.sum = adler32.Checksum(raw)
	b.size = len(raw)
	b.data.Reset()
	w.writer.Reset(&b.data)
	// bytes.Buffer writes cannot return an error.
	_, _ = w.writer.Write(raw)
	_ = w.writer.Flush()
}

// Join two Adler-32 checksums. The first sum's seed is already
// included in the second, so only its excess carries across rows.
func appendAdler(a, b uint32, n int) uint32 {
	const p = 65521
	low := (a & 65535) + (b & 65535) + p - 1
	high := uint64(a>>16) + uint64(b>>16) + uint64((a&65535)+p-1)*uint64(n)
	return uint32(high%p)<<16 | low%p
}

func pngChunk(out []byte, name string, body []byte) []byte {
	out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
	start := len(out)
	out = append(out, name...)
	out = append(out, body...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
}

// Input is the native top-down BGRX DIB. Output includes space for the
// USB length prefix and remains valid until the next encode.
func (e *bandEncoder) encode(pixels []byte) ([]byte, int) {
	n := e.update(pixels, e.width*4)
	return e.packet[regionHeader-4:], n
}

// Only compare the visible bytes of each desktop row. No intermediate
// packed frame is needed, even when the DIB is wider than the viewport.
func (e *bandEncoder) update(pixels []byte, stride int) int {
	if pixels == nil && len(e.packet) > 0 {
		return 0
	}
	jobs := make(chan int, len(e.bands))
	row := e.width * 4
	span := row * bandRows
	for i := range e.bands {
		dirty := e.bands[i].size == 0
		for y := i * bandRows; y < min((i+1)*bandRows, e.height); y++ {
			prev, src := e.previous[y*row:][:row], pixels[y*stride:][:row]
			if !bytes.Equal(prev, src) {
				copy(prev, src)
				dirty = true
			}
		}
		if dirty {
			jobs <- i
		}
	}
	close(jobs)
	changed := len(jobs)
	if changed == 0 {
		return 0
	}
	var wg sync.WaitGroup
	for k := 0; k < min(changed, len(e.workers)); k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				e.workers[k].compress(&e.bands[i], e.previous[i*span:min((i+1)*span, len(e.previous))], e.width)
			}
		}()
	}
	wg.Wait()
	out := append(e.packet[:0], make([]byte, regionHeader)...)
	out = append(out, "\x89PNG\r\n\x1a\n"...)
	var hdr [13]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(e.width))
	binary.BigEndian.PutUint32(hdr[4:], uint32(e.height))
	hdr[8], hdr[9] = 8, 2
	out = pngChunk(out, "IHDR", hdr[:])
	out = pngChunk(out, "IDAT", []byte{0x78, 0x01})
	sum := uint32(1)
	for i := range e.bands {
		b := &e.bands[i]
		out = pngChunk(out, "IDAT", b.data.Bytes())
		sum = appendAdler(sum, b.sum, b.size)
	}
	// Final empty, uncompressed DEFLATE block and zlib trailer.
	out = pngChunk(out, "IDAT", binary.BigEndian.AppendUint32([]byte{1, 0, 0, 255, 255}, sum))
	e.packet = pngChunk(out, "IEND", nil)
	return changed
}
