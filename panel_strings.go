package main

type projectionState uint8

const (
	projectionIdle projectionState = iota
	projectionConnecting
	projectionWaiting
	projectionActive
)

type panelStrings struct {
	states                                                                          [4]string
	start, stop, title, display, connect, install, createError                      string
	metrics                                                                         [3]string
	rateLimit, lowerLimit, effectiveLimit, saveError, rateExplanation, settingsHint string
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
