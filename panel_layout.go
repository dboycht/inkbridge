package main

import (
	"fmt"
	"strings"
)

const (
	panelWidth  = 480
	panelHeight = 536
	ink         = 0x192138
	muted       = 0x58657c
	accent      = 0x304ed6
	paper       = 0xf9fafc
	line        = 0xe0e5ef
)

type box struct{ X, Y, W, H int }
type surface interface {
	round(box, int, int)
	text(box, string, int, int, int, int)
	curve(int, int, ...int)
}

func buttonBox(id int) box {
	if id == 1 {
		return box{24, 464, 432, 48}
	}
	return box{24 + ((id-30)/15)*146, 368, 140, 44}
}
func buttonLabel(id int, running bool) string {
	if id != 1 {
		return fmt.Sprintf("%d fps", id)
	}
	if running {
		return "停止投影"
	}
	return "开始 USB 投影"
}

func paintPanel(c surface, s usbStatus, unsaved bool) {
	c.round(box{0, 0, panelWidth, panelHeight}, 0, paper)
	// The same ink stroke crosses the desktop and tablet.
	c.round(box{24, 20, 32, 32}, 9, accent)
	c.curve(0xffffff, 2, 30, 41, 35, 40, 42, 22, 41, 31, 40, 41, 31, 46, 41, 39, 44, 37, 46, 36, 50, 36)
	c.text(box{66, 16, 220, 38}, "InkBridge", 23, 600, ink, 0)
	bg, fg := 0xe9edf4, 0x49556c
	if s.state == "投影中" {
		bg, fg = 0xdaf4ea, 0x11654e
	} else if s.state != "未投影" {
		bg, fg = 0xffefcf, 0x804e07
	}
	c.round(box{344, 22, 112, 28}, 14, bg)
	c.round(box{358, 32, 8, 8}, 4, fg)
	c.text(box{372, 22, 76, 28}, s.state, 13, 500, fg, 1)

	c.round(box{24, 72, 432, 158}, 16, 0xeef2ff)
	for _, x := range []int{49, 63, 77, 91, 105, 119, 357, 371, 385, 399, 413, 427} {
		for y := 95; y <= 152; y += 14 {
			c.round(box{x, y, 2, 2}, 1, 0xc7d1f5)
		}
	}
	c.round(box{181, 144, 18, 15}, 2, 0x8797c6)
	c.round(box{165, 157, 50, 3}, 1, 0x697cae)
	c.round(box{131, 89, 118, 63}, 7, 0x465785)
	c.round(box{134, 92, 112, 57}, 4, 0xffffff)
	c.round(box{263, 102, 87, 58}, 8, 0x283960)
	c.round(box{267, 106, 79, 50}, 5, 0xfafcff)
	c.curve(accent, 3, 145, 133, 169, 132, 210, 85, 202, 107, 190, 141, 158, 153, 206, 128, 229, 116, 237, 120, 252, 129, 275, 143, 295, 143, 319, 122)
	c.curve(ink, 5, 321, 120, 331, 111, 346, 98, 359, 87)
	c.round(box{316, 119, 6, 6}, 3, accent)
	detail, sub := s.detail, s.device
	if detail == "" {
		detail = "用数据线连接 iPad，打开 InkBridge"
	}
	if sub == "" {
		sub = "投影后，单指双击 iPad 画布打开设置"
	}
	c.text(box{34, 168, 412, 26}, detail, 15, 600, ink, 1)
	c.text(box{34, 195, 412, 22}, sub, 13, 400, muted, 1)
	for i, t := range []string{"采集方式", "投影区域", "实际发送"} {
		x := 24 + i*144
		if i > 0 {
			c.round(box{x, 254, 1, 38}, 0, line)
		}
		val := []string{s.backend, s.region, s.rate}[i]
		if val == "" {
			val = "—"
		}
		c.text(box{x, 246, 144, 22}, t, 13, 400, muted, 1)
		c.text(box{x, 269, 144, 28}, val, 18, 600, ink, 1)
	}
	c.round(box{24, 312, 432, 1}, 0, line)
	c.text(box{24, 327, 180, 28}, "发送帧率上限", 15, 600, ink, 0)
	hint, col := "与 iPad 取较低值", muted
	if unsaved {
		hint, col = "未能保存设置", 0xad342f
	}
	c.text(box{205, 327, 251, 28}, hint, 13, 400, col, 2)
	c.text(box{24, 420, 432, 24}, "静止时自动降帧。实际发送为最近 5 秒的平均值。", 13, 400, muted, 0)
}
func paintChoice(c surface, id, limit int, running, pressed bool) {
	b := buttonBox(id)
	b.X, b.Y = 0, 0
	c.round(b, 0, paper)
	border, bg, fg := line, 0xffffff, ink
	selected := id == limit
	if selected {
		border, bg, fg = accent, 0xeaf0ff, accent
	}
	if id == 1 {
		border, bg, fg = accent, accent, 0xffffff
		if running {
			border, bg, fg = 0xeac8ce, 0xfff4f5, 0x9c2940
		}
	}
	if pressed {
		border, bg, fg = ink, ink, 0xffffff
	}
	c.round(b, 10, border)
	pad := 1
	if selected {
		pad = 2
	}
	c.round(box{pad, pad, b.W - 2*pad, b.H - 2*pad}, 10-pad, bg)
	if selected {
		c.curve(fg, 2, 14, 22, 15, 23, 17, 25, 18, 26, 20, 24, 24, 20, 27, 17)
	}
	c.text(b, buttonLabel(id, running), 16, 600, fg, 1)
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
