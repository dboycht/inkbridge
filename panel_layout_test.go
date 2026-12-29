package main

import "testing"

type layoutCheck struct {
	t      *testing.T
	bounds box
}

func (c layoutCheck) check(b box) {
	if b.X < 0 || b.Y < 0 || b.W <= 0 || b.H <= 0 || b.X+b.W > c.bounds.W || b.Y+b.H > c.bounds.H {
		c.t.Fatalf("%+v outside %+v", b, c.bounds)
	}
}
func (c layoutCheck) round(b box, r, color int) {
	c.check(b)
	if r < 0 || 2*r > min(b.W, b.H) {
		c.t.Fatal("radius", r, b)
	}
}
func (c layoutCheck) text(b box, s string, size, weight, color, align int) {
	c.check(b)
	if size > b.H || s == "" {
		c.t.Fatal("label", s, b)
	}
}
func (c layoutCheck) curve(color, width int, coords ...int) {
	if len(coords) < 8 || (len(coords)-2)%6 != 0 {
		c.t.Fatal("invalid PolyBezier points")
	}
	for i := 0; i < len(coords); i += 2 {
		c.check(box{coords[i], coords[i+1], 1, 1})
	}
}
func TestPanelLayout(t *testing.T) {
	check := layoutCheck{t, box{0, 0, panelWidth, panelHeight}}
	for _, state := range []string{"未投影", "正在连接", "等待 iPad", "投影中"} {
		running := state != "未投影"
		paintPanel(check, usbStatus{state: state}, false)
		for _, id := range []int{1, 30, 45, 60} {
			b := buttonBox(id)
			check.check(b)
			for _, limit := range []int{30, 45, 60} {
				paintChoice(layoutCheck{t, b}, id, limit, running, false)
			}
		}
	}
	if panelFont("投影区域", 400) == panelFont("60 fps", 600) {
		t.Fatal("font selection")
	}
}
