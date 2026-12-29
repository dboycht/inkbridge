// Command appicon applies the Windows icon mask without changing the iPad asset.
package main

import (
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
)

func main() {
	f, err := os.Open("ipad/InkBridge/Assets.xcassets/AppIcon.appiconset/InkBridge.png")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		log.Fatal(err)
	}
	b := src.Bounds()
	mask := image.NewAlpha(b)
	radius := float64(min(b.Dx(), b.Dy())) * 0.22
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dx := max(0, radius-float64(min(x, b.Dx()-1-x))-0.5)
			dy := max(0, radius-float64(min(y, b.Dy()-1-y))-0.5)
			coverage := min(1, max(0, radius+0.5-math.Hypot(dx, dy)))
			mask.Pix[y*mask.Stride+x] = uint8(255*coverage + 0.5)
		}
	}
	dst := image.NewRGBA(b)
	draw.DrawMask(dst, b, src, b.Min, mask, b.Min, draw.Src)
	if err = os.MkdirAll("out", 0755); err != nil {
		log.Fatal(err)
	}
	out, err := os.Create("out/windows-icon.png")
	if err != nil {
		log.Fatal(err)
	}
	if err = png.Encode(out, dst); err != nil {
		log.Fatal(err)
	}
	if err = out.Close(); err != nil {
		log.Fatal(err)
	}
}
