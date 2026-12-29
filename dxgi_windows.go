package main

import (
	"fmt"
	"image"
	"syscall"
	"unsafe"
)

// Windows x64 COM ABI. Method slots include the inherited IUnknown methods.
type comObject struct{ table *[64]uintptr }

func (o *comObject) release() {
	if o != nil {
		syscall.SyscallN(o.table[2], uintptr(unsafe.Pointer(o)))
	}
}

//go:uintptrescapes
func (o *comObject) call(slot int, args ...uintptr) uint32 {
	r, _, _ := syscall.SyscallN(o.table[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return uint32(r)
}

func (o *comObject) query(id syscall.GUID) (*comObject, error) {
	var out *comObject
	if hr := o.call(0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&out))); hr != 0 {
		return nil, fmt.Errorf("QueryInterface %#x", hr)
	}
	return out, nil
}

type duplication struct {
	device, ctx, dup, stage *comObject
	size                    image.Point
	adapter                 string
}

func (g *duplication) close() {
	g.stage.release()
	g.dup.release()
	g.ctx.release()
	g.device.release()
}

func openGPU(w, h int) (*duplication, error) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return nil, fmt.Errorf("requires 64-bit Windows")
	}
	factoryID := syscall.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var factory *comObject
	create := syscall.NewLazyDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	if err := create.Find(); err != nil {
		return nil, err
	}
	if hr, _, _ := create.Call(uintptr(unsafe.Pointer(&factoryID)), uintptr(unsafe.Pointer(&factory))); uint32(hr) != 0 {
		return nil, fmt.Errorf("CreateDXGIFactory1 %#x", hr)
	}
	defer factory.release()
	for i := uintptr(0); ; i++ {
		var adapter *comObject
		if factory.call(12, i, uintptr(unsafe.Pointer(&adapter))) != 0 {
			break
		}
		defer adapter.release()
		var desc struct {
			Name [128]uint16
			Rest [128]byte
		}
		if adapter.call(10, uintptr(unsafe.Pointer(&desc))) != 0 {
			continue
		}
		name := syscall.UTF16ToString(desc.Name[:])
		for j := uintptr(0); ; j++ {
			var output *comObject
			if adapter.call(7, j, uintptr(unsafe.Pointer(&output))) != 0 {
				break
			}
			defer output.release()
			var d struct {
				Name                                         [32]uint16
				Left, Top, Right, Bottom, Attached, Rotation int32
				Monitor                                      uintptr
			}
			if output.call(7, uintptr(unsafe.Pointer(&d))) != 0 || d.Attached == 0 || d.Left != 0 || d.Top != 0 || int(d.Right) != w || int(d.Bottom) != h {
				continue
			}
			fmt.Printf("Primary GPU: %s | %dx%d | rotation %d\n", name, w, h, d.Rotation)
			if d.Rotation != 1 {
				return nil, fmt.Errorf("rotated output")
			}
			out, err := output.query(syscall.GUID{Data1: 0x00cddea8, Data2: 0x939b, Data3: 0x4b83, Data4: [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}})
			if err != nil {
				return nil, err
			}
			defer out.release()
			g := &duplication{adapter: name}
			createDevice := syscall.NewLazyDLL("d3d11.dll").NewProc("D3D11CreateDevice")
			if err := createDevice.Find(); err != nil {
				return nil, err
			}
			hr, _, _ := createDevice.Call(uintptr(unsafe.Pointer(adapter)), 0, 0, 0, 0, 0, 7, uintptr(unsafe.Pointer(&g.device)), 0, uintptr(unsafe.Pointer(&g.ctx)))
			if uint32(hr) != 0 {
				g.close()
				return nil, fmt.Errorf("D3D11CreateDevice %#x", hr)
			}
			if hr := out.call(22, uintptr(unsafe.Pointer(g.device)), uintptr(unsafe.Pointer(&g.dup))); hr != 0 {
				g.close()
				return nil, fmt.Errorf("DuplicateOutput %#x", hr)
			}
			return g, nil
		}
	}
	return nil, fmt.Errorf("no matching primary output")
}

// A timeout leaves the previous pixels intact. Panning over an idle
// desktop falls back to a regional BitBlt until another GPU frame arrives.
func (g *duplication) read(r image.Rectangle, d *desktop, wait uint32) (bool, bool, error) {
	var info struct {
		Present, Mouse                                                 int64
		Accumulated, Coalesced, Masked, X, Y, Visible, Metadata, Shape uint32
	}
	var resource *comObject
	hr := g.dup.call(8, uintptr(wait), uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&resource)))
	if hr == 0x887a0027 {
		return false, false, nil
	}
	if hr != 0 {
		return false, false, fmt.Errorf("AcquireNextFrame %#x", hr)
	}
	defer g.dup.call(14)
	defer resource.release()
	tex, err := resource.query(syscall.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}})
	if err != nil {
		return false, false, err
	}
	defer tex.release()
	if r.Size() != g.size {
		g.stage.release()
		g.stage = nil
		// D3D11_TEXTURE2D_DESC: BGRA8, staging, CPU read.
		desc := [11]uint32{uint32(r.Dx()), uint32(r.Dy()), 1, 1, 87, 1, 0, 3, 0, 0x20000, 0}
		if hr := g.device.call(5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&g.stage))); hr != 0 {
			return false, false, fmt.Errorf("CreateTexture2D %#x", hr)
		}
		g.size = r.Size()
	}
	box := [6]uint32{uint32(r.Min.X), uint32(r.Min.Y), 0, uint32(r.Max.X), uint32(r.Max.Y), 1}
	g.ctx.call(46, uintptr(unsafe.Pointer(g.stage)), 0, 0, 0, 0, uintptr(unsafe.Pointer(tex)), 0, uintptr(unsafe.Pointer(&box)))
	var mapped struct {
		Data         *byte
		Pitch, Depth uint32
	}
	if hr := g.ctx.call(14, uintptr(unsafe.Pointer(g.stage)), 0, 1, 0, uintptr(unsafe.Pointer(&mapped))); hr != 0 {
		return false, false, fmt.Errorf("Map %#x", hr)
	}
	defer g.ctx.call(15, uintptr(unsafe.Pointer(g.stage)), 0)
	row := 4 * r.Dx()
	if mapped.Data == nil || int(mapped.Pitch) < row {
		return false, false, fmt.Errorf("invalid GPU row pitch")
	}
	for y := 0; y < r.Dy(); y++ {
		src := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(mapped.Data), y*int(mapped.Pitch))), row)
		copy(d.pixels[y*4*d.width:][:row], src)
	}
	return true, info.Visible != 0, nil
}
