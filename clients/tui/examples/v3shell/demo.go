package main

import (
	"fmt"

	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// ------------------------------------------------------------------- demo

// demoLeftLines / demoRightLines are the 1.txt placeholder contents.
var demoLeftLines = []string{
	"",
	"  " + glyphGutter,
	"  " + glyphGutter + "  " + collapseHint,
	"",
	"  复刻：老 v3 的 card pane + bracket 动作组",
	"  chrome 逐字符对齐（120 列 golden）",
	"",
	"  Ctrl-P PANE 模式：",
	"    % / \" 分屏 · x 关闭 · t 重启 · q kill+close",
	"    h / l 焦点 · z 折叠提示行",
	"  Ctrl-T TAB · Ctrl-O FLOAT · Ctrl-F PICK",
	"  Ctrl-G SYSTEM · Ctrl-Q 退出",
	"",
}

var demoRightLines = []string{
	"",
	"  OpenCode / 任意终端内容区",
	"",
	"  content.self = terminal:<endpoint>:<id>",
	"  组件边框已关闭（chrome.inset=0），",
	"  pane 框由程序自绘：",
	"",
	"  \u250c\u2500 \u25a1  anytty-surface@hs \u2500\u2500\u2500 \u25cf  x1  owner \u2500\u2500 " + edgeL + " " + glyphZoom + "  " + glyphSplitV + "  " + glyphSplitH + "  " + glyphClose + " " + edgeRoundR + " \u2500\u2510",
	"",
}

// loadDemo preloads the 1.txt target state.
func (m *model) loadDemo() {
	m.ws().name = "main"
	m.tabSeq = 2
	m.paneSeq = 0
	left := m.newPane("anytty-surface@hs", demoLeftLines)
	right := m.newPane("opencode@hs", demoRightLines)
	tab1 := makeTab("tab-1", "auto-push", []*pane{left, right}, "row")
	tab1.focus = 0
	third := m.newPane("local@hs", []string{"", "  local \u00b7 T2"})
	tab2 := makeTab("tab-2", "local", []*pane{third}, "row")
	m.ws().tabs = []*tab{tab1, tab2}
	m.ws().active = 0
	var pool []*pb.Source
	for index := 0; index < 11; index++ {
		terminalID := fmt.Sprintf("term-%d", index)
		switch index {
		case 0:
			terminalID = "anytty-surface"
		case 1:
			terminalID = "opencode"
		case 2:
			terminalID = "local"
		}
		source := &pb.Source{
			Id:         "terminal:hs:" + terminalID,
			Kind:       "terminal",
			Title:      terminalID,
			Endpoint:   "hs",
			TerminalId: terminalID,
			Attached:   true,
		}
		if index == 0 {
			source.ResizeOwner = "view:demo"
		}
		pool = append(pool, source)
	}
	m.sources = pool
	m.sourcesReady = true
	m.terminalCount = len(pool)
	left.sourceID = pool[0].GetId()
	right.sourceID = pool[1].GetId()
	third.sourceID = pool[2].GetId()
}
