package main

import (
	"fmt"
	"strings"
)

const (
	panelWidth  = 480
	panelHeight = 466
	ink         = 0x151515
	muted       = 0x5c5c5c
	accent      = 0x0078d4
	paper       = 0xffffff
	line        = 0xe1e1e1
)

type box struct{ X, Y, W, H int }
type surface interface {
	solid(box, int)
	text(box, string, int, int, int, int)
	curve(int, int, ...int)
}

func buttonBox(id int) box {
	switch id {
	case 1:
		return box{296, 414, 160, 34}
	case 2:
		return box{24, 356, 260, 32}
	case 3:
		return box{336, 356, 120, 32}
	case 4:
		return box{384, 115, 72, 26}
	case 5:
		return box{300, 84, 156, 30}
	default:
		return box{24 + ((id-30)/15)*146, 279, 140, 36}
	}
}
func buttonLabel(id int, running bool, copy *panelStrings) string {
	if id == 3 {
		return copy.aboutButton
	}
	if id == 2 {
		return languageChoiceLabel(langSystem, copy)
	}
	if id == 4 {
		return copy.copyAddress
	}
	if id == 5 {
		return fmt.Sprintf(copy.deviceFmt, targetName(targetIPad))
	}
	if id != 1 {
		return fmt.Sprintf("%d fps", id)
	}
	if running {
		return copy.stop
	}
	return copy.start
}
func paintPanel(c surface, s usbStatus, target int, unsaved bool, copy *panelStrings) {
	c.solid(box{0, 0, panelWidth, panelHeight}, paper)
	c.curve(0, 4, 26, 46, 35, 45, 49, 10, 47, 27, 45, 46, 28, 56, 47, 43, 53, 39, 56, 37, 64, 37)
	c.text(box{78, 16, 220, 42}, "InkBridge", 25, 600, 0x101010, 0)
	dot := 0x808080
	if s.state == projectionActive {
		dot = 0x10893e
	} else if s.state != projectionIdle {
		dot = accent
	}
	c.solid(box{322, 34, 8, 8}, dot)
	state := copy.states[s.state]
	if target == targetAndroid && s.state == projectionWaiting {
		state = copy.waitingAndroid
	}
	c.text(box{338, 24, 118, 28}, state, 14, 400, ink, 0)
	c.solid(box{24, 73, 432, 1}, line)
	c.text(box{24, 87, 264, 30}, copy.title, 19, 500, ink, 0)
	android := target == targetAndroid
	sub, hint := copy.connect, copy.lowerLimit
	explanation, footer := copy.rateExplanation, copy.settingsHint
	if android {
		sub, hint = copy.connectAndroid, copy.lowerLimitAndroid
		explanation, footer = copy.rateExplanationAndroid, copy.settingsHintAndroid
	}
	if s.state == projectionActive {
		hint = fmt.Sprintf(copy.effectiveLimit, s.effectiveFPS)
	}
	switch {
	case s.missingService:
		sub = copy.install
	case android && s.missingADB:
		sub = copy.installADB
	case android && s.routeLost:
		sub = copy.routeLost
	case android && s.address != "":
		sub = s.address
	case s.state == projectionActive:
		sub = s.device
		if sub == "" {
			sub = copy.display
		}
	}
	// Leave room for the copy button beside an Android address.
	subWidth := 432
	if android && s.address != "" {
		subWidth = 348
	}
	c.text(box{24, 117, subWidth, 24}, sub, 14, 400, muted, 0)
	for i, t := range copy.metrics {
		x := 24 + i*150
		val := []string{s.backend, s.region, s.rate}[i]
		if val == "" {
			val = "—"
		}
		c.text(box{x, 158, 132, 22}, t, 13, 400, muted, 0)
		c.text(box{x, 182, 132, 28}, val, 17, 600, ink, 0)
	}
	c.solid(box{24, 226, 432, 1}, line)
	c.text(box{24, 241, 190, 28}, copy.rateLimit, 17, 500, ink, 0)
	col := muted
	if unsaved {
		hint, col = copy.saveError, 0xad342f
	}
	c.text(box{214, 241, 242, 28}, hint, 13, 400, col, 2)
	c.text(box{24, 326, 432, 24}, explanation, 13, 400, muted, 0)
	c.solid(box{0, 396, panelWidth, panelHeight - 396}, 0xf2f2f2)
	c.solid(box{0, 396, panelWidth, 1}, line)
	c.text(box{24, 418, 262, 26}, footer, 13, 400, muted, 0)
}
func paintChoice(c surface, id, limit int, running, pressed bool, copy *panelStrings) {
	paintButtonWithLabel(c, id, limit, running, pressed, false, buttonLabel(id, running, copy))
}
func paintButtonWithLabel(c surface, id, limit int, running, pressed, disabled bool, label string) {
	b := buttonBox(id)
	b.X, b.Y = 0, 0
	bg, fg := 0xe4e4e4, ink
	if id == limit {
		bg, fg = accent, paper
	}
	if pressed {
		bg = 0xbcbcbc
		if id == limit {
			bg = 0x005a9e
		}
	}
	if id < 30 {
		c.solid(b, 0xababab)
		if pressed {
			bg = 0xcfcfcf
		} else {
			bg = 0xe1e1e1
		}
		c.solid(box{1, 1, b.W - 2, b.H - 2}, bg)
	} else {
		c.solid(b, bg)
	}
	if disabled {
		fg = 0x9a9a9a
	}
	size := 15
	if id < 30 {
		size = 14
	}
	c.text(b, label, size, 400, fg, 1)
}
func panelFont(t string, weight int) string {
	if strings.IndexFunc(t, func(r rune) bool { return r >= 0x2e80 }) >= 0 {
		return "Microsoft YaHei UI"
	}
	if weight >= 600 {
		return "Segoe UI Semibold"
	}
	return "Segoe UI"
}
