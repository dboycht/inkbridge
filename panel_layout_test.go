package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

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
	address := "inkbridge://127.0.0.1:43403/#" + strings.Repeat("a1b2", 8)
	statuses := []usbStatus{
		{state: projectionIdle, effectiveFPS: 60},
		{state: projectionConnecting},
		{state: projectionWaiting},
		{state: projectionActive, effectiveFPS: 60, device: "GPU"},
		{state: projectionWaiting, address: address},
		{state: projectionActive, effectiveFPS: 60, address: address},
		{state: projectionWaiting, missingADB: true},
		{state: projectionWaiting, missingService: true},
		{state: projectionWaiting, routeLost: true},
	}
	for _, copy := range []*panelStrings{&panelEnglish, &panelSimplifiedChinese, &panelTraditionalChinese} {
		for _, target := range []int{targetIPad, targetAndroid} {
			for _, s := range statuses {
				paintPanel(check, s, target, false, copy)
				paintPanel(check, s, target, true, copy)
			}
			ids := []int{1, 2, 3, 4, 5, 30, 45, 60}
			for i, id := range ids {
				b := buttonBox(id)
				check.check(b)
				for _, other := range ids[i+1:] {
					ob := buttonBox(other)
					if b.X < ob.X+ob.W && ob.X < b.X+b.W && b.Y < ob.Y+ob.H && ob.Y < b.Y+b.H {
						t.Fatalf("buttons overlap: %d %+v and %d %+v", id, b, other, ob)
					}
				}
				for _, limit := range []int{30, 45, 60} {
					for _, running := range []bool{false, true} {
						label := buttonLabel(id, running, copy)
						if id == 2 {
							label = languageChoiceLabel(langSystem, copy)
						}
						if id == 5 {
							label = fmt.Sprintf(copy.deviceFmt, targetName(target))
						}
						paintButtonWithLabel(layoutCheck{t, b}, id, limit, running, false, id == 5 && running, label)
					}
				}
			}
		}
	}
	if panelFont("投影区域", 400) == panelFont("60 fps", 600) {
		t.Fatal("font selection")
	}
}

func TestPanelTarget(t *testing.T) {
	if targetName(targetIPad) != "iPad" || targetName(targetAndroid) != "Android" {
		t.Fatal("target names")
	}
	seen := map[int]bool{}
	for cur := targetIPad; len(seen) < targetCount; cur = nextTarget(cur) {
		if seen[cur] || cur < 0 || cur >= targetCount {
			t.Fatal("target cycle", cur)
		}
		seen[cur] = true
	}
	for _, copy := range []*panelStrings{&panelEnglish, &panelSimplifiedChinese, &panelTraditionalChinese} {
		if label := fmt.Sprintf(copy.deviceFmt, "Android"); !strings.Contains(label, "Android") {
			t.Fatalf("device label missing product name: %q", label)
		}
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

func TestPanelLanguageChoiceAndPersistence(t *testing.T) {
	seen := map[int]bool{}
	c := langSystem
	for i := 0; i < langChoiceCount; i++ {
		c = nextLanguageChoice(c)
		if seen[c] {
			t.Fatal("cycle repeated early", c)
		}
		seen[c] = true
	}
	if c != langSystem || nextLanguageChoice(-1) != langSystem {
		t.Fatal("cycle wrap")
	}
	if panelStringsForChoice(langSimplified, 0x0409) != &panelSimplifiedChinese ||
		panelStringsForChoice(langTraditional, 0x0804) != &panelTraditionalChinese ||
		panelStringsForChoice(langEnglish, 0x0804) != &panelEnglish ||
		panelStringsForChoice(langSystem, 0x0404) != &panelTraditionalChinese {
		t.Fatal("choice mapping")
	}
	path := filepath.Join(t.TempDir(), "prefs", "language.txt")
	if readLanguageChoice(path) != langSystem {
		t.Fatal("default choice must follow system")
	}
	for choice := 0; choice < langChoiceCount; choice++ {
		if err := saveLanguageChoice(path, choice); err != nil {
			t.Fatal(err)
		}
		if got := readLanguageChoice(path); got != choice {
			t.Fatalf("saved %d, read %d", choice, got)
		}
	}
	if saveLanguageChoice(path, 99) == nil || saveLanguageChoice("", 1) == nil {
		t.Fatal("invalid choice accepted")
	}
}

func TestPanelAboutText(t *testing.T) {
	for _, copy := range []*panelStrings{&panelEnglish, &panelSimplifiedChinese, &panelTraditionalChinese} {
		txt := aboutText(copy)
		for _, want := range []string{"Mizuki", "MIT License", "https://github.com/dboycht/inkbridge", copy.aboutVersion, copy.aboutAuthor, copy.aboutLicense, copy.aboutRepo} {
			if !strings.Contains(txt, want) {
				t.Fatalf("about text missing %q: %s", want, txt)
			}
		}
		if v := strings.TrimSpace(version); v != "" && !strings.Contains(txt, v) {
			t.Fatalf("about text missing version %q: %s", v, txt)
		}
	}
}
