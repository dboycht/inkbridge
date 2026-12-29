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
func (c layoutCheck) solid(b box, color int) { c.check(b) }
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
	for _, copy := range []*panelStrings{&panelEnglish, &panelSimplifiedChinese, &panelTraditionalChinese} {
		for _, state := range []projectionState{projectionIdle, projectionConnecting, projectionWaiting, projectionActive} {
			paintPanel(check, usbStatus{state: state, effectiveFPS: 60}, false, copy)
			for _, id := range []int{1, 30, 45, 60} {
				b := buttonBox(id)
				check.check(b)
				for _, limit := range []int{30, 45, 60} {
					paintChoice(layoutCheck{t, b}, id, limit, state != projectionIdle, false, copy)
				}
			}
		}
	}
	if panelFont("投影区域", 400) == panelFont("60 fps", 600) {
		t.Fatal("font selection")
	}
}

func TestPanelLanguage(t *testing.T) {
	for id, want := range map[uint16]*panelStrings{
		0x0804: &panelSimplifiedChinese,
		0x1004: &panelSimplifiedChinese,
		0x0404: &panelTraditionalChinese,
		0x0c04: &panelTraditionalChinese,
		0x1404: &panelTraditionalChinese,
		0x0409: &panelEnglish,
		0x0411: &panelEnglish,
	} {
		if got := panelStringsForLanguage(id); got != want {
			t.Errorf("language %#04x: got %q, want %q", id, got.title, want.title)
		}
	}
}
