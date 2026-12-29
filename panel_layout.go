package main

import (
	"fmt"
	"strings"
)

const (
	panelWidth  = 480
	panelHeight = 446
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
	if id == 1 {
		return box{322, 394, 134, 34}
	}
	return box{24 + ((id-30)/15)*146, 279, 140, 36}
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
	c.solid(box{0, 0, panelWidth, panelHeight}, paper)
	c.curve(0, 4, 26, 46, 35, 45, 49, 10, 47, 27, 45, 46, 28, 56, 47, 43, 53, 39, 56, 37, 64, 37)
	c.text(box{78, 16, 220, 42}, "InkBridge", 25, 600, 0x101010, 0)
	dot := 0x808080
	if s.state == "投影中" {
		dot = 0x10893e
	} else if s.state != "未投影" {
		dot = accent
	}
	dotX := 390
	if s.state == "等待 iPad" || s.state == "正在连接" {
		dotX = 374
	}
	c.solid(box{dotX, 34, 8, 8}, dot)
	c.text(box{370, 24, 86, 28}, s.state, 14, 400, ink, 2)
	c.solid(box{24, 73, 432, 1}, line)
	c.text(box{24, 87, 432, 30}, "USB 投影", 19, 500, ink, 0)
	sub := s.detail
	hint := "与 iPad 取较低值"
	if s.state == "投影中" {
		sub = s.device
		if sub == "" {
			sub = "Windows 主显示器"
		}
		hint = "当前" + strings.SplitN(s.detail, "   ·", 2)[0]
	} else if sub == "" {
		sub = "用数据线连接 iPad，打开 InkBridge。"
	}
	c.text(box{24, 117, 432, 24}, sub, 14, 400, muted, 0)
	for i, t := range []string{"采集方式", "投影区域", "实际发送"} {
		x := 24 + i*150
		val := []string{s.backend, s.region, s.rate}[i]
		if val == "" {
			val = "—"
		}
		c.text(box{x, 158, 132, 22}, t, 13, 400, muted, 0)
		c.text(box{x, 182, 132, 28}, val, 17, 600, ink, 0)
	}
	c.solid(box{24, 226, 432, 1}, line)
	c.text(box{24, 241, 190, 28}, "发送帧率上限", 17, 500, ink, 0)
	col := muted
	if unsaved {
		hint, col = "未能保存设置", 0xad342f
	}
	c.text(box{214, 241, 242, 28}, hint, 13, 400, col, 2)
	c.text(box{24, 328, 432, 24}, "以电脑和 iPad 中较低的上限为准。画面静止时自动降帧。", 13, 400, muted, 0)
	c.solid(box{0, 376, panelWidth, 70}, 0xf2f2f2)
	c.solid(box{0, 376, panelWidth, 1}, line)
	c.text(box{24, 398, 285, 26}, "单指双击 iPad 画布打开设置", 13, 400, muted, 0)
}
func paintChoice(c surface, id, limit int, running, pressed bool) {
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
	if id == 1 {
		c.solid(b, 0xababab)
		if !pressed {
			bg = 0xe1e1e1
		}
		c.solid(box{1, 1, b.W - 2, b.H - 2}, bg)
	} else {
		c.solid(b, bg)
	}
	size := 15
	if id == 1 {
		size = 14
	}
	c.text(b, buttonLabel(id, running), size, 400, fg, 1)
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
