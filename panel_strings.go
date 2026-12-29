package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type projectionState uint8

const (
	projectionIdle projectionState = iota
	projectionConnecting
	projectionWaiting
	projectionActive
)

const (
	langSystem = iota
	langSimplified
	langTraditional
	langEnglish
	langChoiceCount
)

type panelStrings struct {
	states                                                                          [4]string
	start, stop, title, display, connect, install, createError                      string
	metrics                                                                         [3]string
	rateLimit, lowerLimit, effectiveLimit, saveError, rateExplanation, settingsHint string
	languageFmt, systemLanguage, aboutButton, aboutTitle                            string
	aboutVersion, aboutAuthor, aboutLicense, aboutRepo, aboutRuntime                string
}

var panelEnglish = panelStrings{
	states: [4]string{"Idle", "Connecting", "Waiting for iPad", "Projecting"},
	start:  "Start USB projection", stop: "Stop projection", title: "USB Projection",
	display: "Windows primary display", connect: "Connect iPad by USB and open InkBridge.",
	install:     "Install Apple Devices and check that its service is running.",
	createError: "Could not open the projection panel. Use the command-line version.",
	metrics:     [3]string{"Capture method", "Projection area", "Sending rate"},
	rateLimit:   "Send rate limit", lowerLimit: "Uses the lower limit",
	effectiveLimit: "Effective limit: %d fps", saveError: "Could not save settings",
	rateExplanation: "Uses the lower PC/iPad limit. Static screens use fewer frames.",
	settingsHint:    "Double-tap the iPad canvas for settings",
	languageFmt:     "Language: %s", systemLanguage: "System",
	aboutButton: "About", aboutTitle: "About InkBridge",
	aboutVersion: "Version", aboutAuthor: "Author", aboutLicense: "License",
	aboutRepo: "Repository", aboutRuntime: "Third-party: Go runtime (BSD 3-Clause)",
}

var panelSimplifiedChinese = panelStrings{
	states: [4]string{"未投影", "正在连接", "等待 iPad", "投影中"},
	start:  "开始 USB 投影", stop: "停止投影", title: "USB 投影",
	display: "Windows 主显示器", connect: "用数据线连接 iPad，打开 InkBridge。",
	install:     "请安装 Apple Devices 并检查设备服务。",
	createError: "无法创建投影面板。请使用命令行版。",
	metrics:     [3]string{"采集方式", "投影区域", "实际发送"},
	rateLimit:   "发送帧率上限", lowerLimit: "与 iPad 取较低值",
	effectiveLimit: "当前生效上限 %d fps", saveError: "未能保存设置",
	rateExplanation: "以电脑和 iPad 中较低的上限为准。画面静止时自动降帧。",
	settingsHint:    "单指双击 iPad 画布打开设置",
	languageFmt:     "语言：%s", systemLanguage: "跟随系统",
	aboutButton: "关于", aboutTitle: "关于 InkBridge",
	aboutVersion: "版本", aboutAuthor: "作者", aboutLicense: "许可证",
	aboutRepo: "仓库地址", aboutRuntime: "第三方组件：Go 运行时（BSD 3-Clause）",
}

var panelTraditionalChinese = panelStrings{
	states: [4]string{"未投影", "正在連線", "等待 iPad", "投影中"},
	start:  "開始 USB 投影", stop: "停止投影", title: "USB 投影",
	display: "Windows 主顯示器", connect: "使用傳輸線連接 iPad，開啟 InkBridge。",
	install:     "請安裝 Apple Devices 並檢查裝置服務。",
	createError: "無法開啟投影面板。請使用命令列版本。",
	metrics:     [3]string{"擷取方式", "投影區域", "實際傳送"},
	rateLimit:   "傳送影格率上限", lowerLimit: "與 iPad 取較低值",
	effectiveLimit: "目前生效上限 %d fps", saveError: "無法儲存設定",
	rateExplanation: "以電腦和 iPad 中較低的上限為準。畫面靜止時自動降低影格率。",
	settingsHint:    "以單指點兩下 iPad 畫布開啟設定",
	languageFmt:     "語言：%s", systemLanguage: "跟隨系統",
	aboutButton: "關於", aboutTitle: "關於 InkBridge",
	aboutVersion: "版本", aboutAuthor: "作者", aboutLicense: "授權條款",
	aboutRepo: "儲存庫位址", aboutRuntime: "第三方元件：Go 執行環境（BSD 3-Clause）",
}

func panelStringsForLanguage(languageID uint16) *panelStrings {
	switch languageID {
	case 0x7c04, 0x0404, 0x0c04, 0x1404: // Traditional, Taiwan, Hong Kong, Macao.
		return &panelTraditionalChinese
	}
	if languageID&0x03ff == 0x04 {
		return &panelSimplifiedChinese
	}
	return &panelEnglish
}

func validLanguageChoice(c int) bool { return c >= 0 && c < langChoiceCount }

func nextLanguageChoice(c int) int {
	if !validLanguageChoice(c) {
		return langSystem
	}
	return (c + 1) % langChoiceCount
}

func languageChoiceToken(c int) string {
	switch c {
	case langSimplified:
		return "zh-Hans"
	case langTraditional:
		return "zh-Hant"
	case langEnglish:
		return "en"
	default:
		return "system"
	}
}

func parseLanguageToken(s string) int {
	switch strings.TrimSpace(s) {
	case "zh-Hans":
		return langSimplified
	case "zh-Hant":
		return langTraditional
	case "en":
		return langEnglish
	default:
		return langSystem
	}
}

func panelStringsForChoice(choice int, languageID uint16) *panelStrings {
	switch choice {
	case langSimplified:
		return &panelSimplifiedChinese
	case langTraditional:
		return &panelTraditionalChinese
	case langEnglish:
		return &panelEnglish
	default:
		return panelStringsForLanguage(languageID)
	}
}

func languageChoiceLabel(choice int, copy *panelStrings) string {
	if !validLanguageChoice(choice) {
		choice = langSystem
	}
	name := copy.systemLanguage
	switch choice {
	case langSimplified:
		name = "简体中文"
	case langTraditional:
		name = "繁體中文"
	case langEnglish:
		name = "English"
	}
	return fmt.Sprintf(copy.languageFmt, name)
}

func readLanguageChoice(path string) int {
	if path == "" {
		return langSystem
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return langSystem
	}
	return parseLanguageToken(string(b))
}

func saveLanguageChoice(path string, choice int) error {
	if path == "" || !validLanguageChoice(choice) {
		return fmt.Errorf("invalid language setting")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(languageChoiceToken(choice)+"\n"), 0600)
}

func aboutText(copy *panelStrings) string {
	v := strings.TrimSpace(version)
	return strings.Join([]string{
		"InkBridge " + v,
		"",
		copy.aboutVersion + ": " + v,
		copy.aboutAuthor + ": Mizuki",
		copy.aboutLicense + ": MIT License",
		copy.aboutRepo + ": https://github.com/dboycht/inkbridge",
		"",
		"Copyright (c) 2026 Mizuki",
		copy.aboutRuntime,
	}, "\r\n")
}
