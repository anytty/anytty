package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/anytty/anytty/clients/tui/sdk"
	"github.com/anytty/anytty/clients/tui/sdk/app"
	apipb "github.com/anytty/anytty/proto/access/apipb"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
	gproto "google.golang.org/protobuf/proto"
)

const clipboardStorageKey = "clipboard"

// -------------------------------------------------- picker endpoints popup

func (m *model) openPickerEndpoints() {
	m.pickerEndpointsOpen = true
	m.pickerEndpointQuery = ""
	m.pickerEndpointSel = clampInt(m.pickerTab, 0, maxInt(0, len(m.pickerTabs())-1))
}

func (m *model) filteredPickerEndpoints() []struct {
	tabIndex int
	tab      pickerTab
} {
	tabs := m.pickerTabs()
	q := strings.ToLower(strings.TrimSpace(m.pickerEndpointQuery))
	var out []struct {
		tabIndex int
		tab      pickerTab
	}
	for i, tab := range tabs {
		label := pickerTabLabel(tab)
		if q == "" || strings.Contains(strings.ToLower(label), q) || strings.Contains(strings.ToLower(tab.name), q) {
			out = append(out, struct {
				tabIndex int
				tab      pickerTab
			}{tabIndex: i, tab: tab})
		}
	}
	return out
}

func (m *model) pickerEndpointRows(innerW int) []overlayRow {
	rows := []overlayRow{{runs: []overlayRun{{text: "\u2315 Endpoints /" + m.pickerEndpointQuery, style: stAccent}}}}
	items := m.filteredPickerEndpoints()
	if len(items) == 0 {
		return append(rows, overlayRow{runs: []overlayRun{{text: "No matching endpoints", style: stMuted}}})
	}
	sel := clampInt(m.pickerEndpointSel, 0, len(items)-1)
	start, end := pickerWindow(sel, len(items), maxInt(1, pickerMaxContentRows-1))
	for i := start; i < end; i++ {
		item := items[i]
		selected := i == sel
		marker := "  "
		markerStyle := stMuted
		labelStyle := stContent
		if selected {
			marker = "\u25b8 "
			markerStyle = stAccent
			labelStyle = stAccent
		}
		glyph, glyphStyle := endpointGlyph(item.tab.status)
		label := pickerTabLabel(item.tab)
		count := 0
		for _, src := range m.terminals() {
			if endpointOf(src) == item.tab.name {
				count++
			}
		}
		rows = append(rows, overlayRow{
			runs: []overlayRun{
				run(marker, markerStyle),
				run(glyph, glyphStyle),
				run(padRightStr(label, maxInt(1, innerW-12)), labelStyle),
				run(fmt.Sprintf("%d terms", count), stMuted),
			},
			selectable: true,
			selected:   selected,
			node:       "picker-ep:" + strconv.Itoa(i),
		})
	}
	return rows
}

func (m *model) handlePickerEndpointsKey(key, char string) app.Cmd {
	items := m.filteredPickerEndpoints()
	switch key {
	case "ctrl-o", "esc":
		m.pickerEndpointsOpen = false
	case "up":
		m.pickerEndpointSel = clampInt(m.pickerEndpointSel-1, 0, maxInt(0, len(items)-1))
	case "down":
		m.pickerEndpointSel = clampInt(m.pickerEndpointSel+1, 0, maxInt(0, len(items)-1))
	case "enter":
		if len(items) > 0 {
			sel := clampInt(m.pickerEndpointSel, 0, len(items)-1)
			m.pickerTab = items[sel].tabIndex
			m.picker = 0
		}
		m.pickerEndpointsOpen = false
	case "backspace", "delete":
		if m.pickerEndpointQuery != "" {
			r := []rune(m.pickerEndpointQuery)
			m.pickerEndpointQuery = string(r[:len(r)-1])
			m.pickerEndpointSel = 0
		}
	case "/":
		m.pickerEndpointQuery = ""
		m.pickerEndpointSel = 0
	default:
		if char != "" && len([]rune(char)) == 1 && !strings.HasPrefix(key, "ctrl-") {
			m.pickerEndpointQuery += char
			m.pickerEndpointSel = 0
		}
	}
	return nil
}

// -------------------------------------------------- terminal pool / manager

func (m *model) openTerminalPool() {
	m.overlay = overlayTerminalPool
	m.mode = modeLive
	m.poolSel = 0
	m.poolQuery = ""
}

func (m *model) poolTerminals() []*pb.Source {
	q := strings.ToLower(strings.TrimSpace(m.poolQuery))
	var out []*pb.Source
	for _, src := range m.terminals() {
		if q == "" {
			out = append(out, src)
			continue
		}
		hay := strings.ToLower(src.GetTitle() + " " + src.GetTerminalId() + " " + src.GetEndpoint() + " " + src.GetEndpointLabel() + " " + strings.Join(publicTagLabels(src), " "))
		if strings.Contains(hay, q) || matchSearchValue(hay, q) != nil {
			out = append(out, src)
		}
	}
	return out
}

func (m *model) poolRows(innerW int) []overlayRow {
	rows := []overlayRow{{runs: []overlayRun{{text: "\u2315 /" + m.poolQuery, style: stAccent}}}}
	items := m.poolTerminals()
	if len(items) == 0 {
		rows = append(rows, overlayRow{
			runs:       []overlayRun{run("\u25b8 ", stAccent), run("+", stFooterInfo), run(" New terminal (Ctrl-N)", stContent)},
			selectable: true,
			selected:   true,
			node:       "pool:new",
		})
		return rows
	}
	sel := clampInt(m.poolSel, 0, len(items)-1)
	maxVis := maxInt(1, m.bodyRect().h-5)
	start, end := pickerWindow(sel, len(items), maxVis)
	for i := start; i < end; i++ {
		src := items[i]
		selected := i == sel
		marker := "  "
		markerStyle := stMuted
		titleStyle := stOverlay
		if selected {
			marker = "\u25b8 "
			markerStyle = stAccent
			titleStyle = stAccent
		}
		stateGlyph := glyphRunning
		stateStyle := stSuccess
		if src.GetExited() {
			stateGlyph = "\u00d7"
			stateStyle = stWarning
		}
		title := strings.TrimSpace(src.GetTitle())
		if title == "" {
			title = strings.TrimSpace(src.GetTerminalId())
		}
		ep := strings.TrimSpace(src.GetEndpointLabel())
		if ep == "" {
			ep = endpointOf(src)
		}
		label := title + "@" + ep
		rows = append(rows, overlayRow{
			runs: []overlayRun{
				run(marker, markerStyle),
				run(stateGlyph+" ", stateStyle),
				run(sdk.Truncate(label, maxInt(1, innerW-5)), titleStyle),
			},
			selectable: true,
			selected:   selected,
			node:       "pool:" + strconv.Itoa(i),
		})
	}
	return rows
}

func (m *model) poolDetailLines() []overlayRun {
	items := m.poolTerminals()
	if len(items) == 0 {
		return []overlayRun{
			run("Terminal Pool", stAccent),
			run("No matching terminals.", stMuted),
			run("", stMuted),
			run("Press Ctrl-N to create a new terminal.", stContent),
		}
	}
	src := items[clampInt(m.poolSel, 0, len(items)-1)]
	title := strings.TrimSpace(src.GetTitle())
	if title == "" {
		title = src.GetTerminalId()
	}
	status := "running"
	statusStyle := stSuccess
	if src.GetExited() {
		status = "exited"
		statusStyle = stWarning
	}
	ep := src.GetEndpointLabel()
	if ep == "" {
		ep = endpointOf(src)
	}
	attachCnt := int(src.GetAttachmentCount())
	if attachCnt <= 0 && src.GetAttached() {
		attachCnt = 1
	}
	size := "-"
	if src.GetCols() > 0 && src.GetRows() > 0 {
		size = fmt.Sprintf("%dx%d", src.GetCols(), src.GetRows())
	}
	activity := "-"
	if src.GetLastOutputMs() > 0 {
		activity = pickerActivityLabel(time.UnixMilli(src.GetLastOutputMs()))
	}
	tags := strings.Join(publicTagLabels(src), ", ")
	if tags == "" {
		tags = "-"
	}
	return []overlayRun{
		run("Terminal Detail", stAccent),
		run("Title:    "+title, stContent),
		run("ID:       "+src.GetTerminalId(), stMuted),
		run("Endpoint: "+ep, stFooterInfo),
		run("Status:   "+status, statusStyle),
		run("Size:     "+size, stContent),
		run("Views:    x"+strconv.Itoa(attachCnt), stContent),
		run("Activity: "+activity, stMuted),
		run("Tags:     "+tags, stMuted),
		run("", stMuted),
		run("Actions", stAccent),
		run("Enter   Attach in current pane", stMuted),
		run("Ctrl-T  Attach in new tab", stMuted),
		run("Ctrl-O  Attach in new float", stMuted),
		run("Ctrl-R  Restart terminal", stMuted),
		run("Ctrl-E  Rename terminal", stMuted),
		run("Ctrl-K  Kill terminal", stMuted),
		run("Ctrl-X  Remove terminal", stMuted),
		run("Ctrl-N  Create new terminal", stMuted),
	}
}

func (m *model) poolAttachSource(src *pb.Source) app.Cmd {
	if src == nil {
		return nil
	}
	m.overlay = ""
	m.mode = modeLive
	p := m.attachTarget()
	if p == nil {
		return nil
	}
	fit := true
	return m.emit("terminal.attach", &pb.MethodParams{
		Endpoint: endpointOf(src),
		Id:       terminalIDOf(src, src.GetId()),
		Fit:      &fit,
	}, opMsg{op: "bind", ref: p.id, source: src.GetId(), reqEndpoint: endpointOf(src), reqID: terminalIDOf(src, src.GetId())})
}

func (m *model) handleTerminalPoolKey(key, char string) app.Cmd {
	items := m.poolTerminals()
	switch key {
	case "esc":
		m.overlay = ""
		m.mode = modeLive
	case "up":
		m.poolSel = clampInt(m.poolSel-1, 0, maxInt(0, len(items)-1))
	case "down":
		m.poolSel = clampInt(m.poolSel+1, 0, maxInt(0, len(items)-1))
	case "ctrl-n":
		return m.attach(-1, false)
	case "enter":
		if len(items) == 0 {
			return m.attach(-1, false)
		}
		return m.poolAttachSource(items[clampInt(m.poolSel, 0, len(items)-1)])
	case "ctrl-t":
		if len(items) > 0 {
			src := items[clampInt(m.poolSel, 0, len(items)-1)]
			ws := m.ws()
			m.tabSeq++
			p := m.newPane("empty", nil)
			ws.tabs = append(ws.tabs, makeTab(fmt.Sprintf("tab-%d", m.tabSeq), src.GetTitle(), []*pane{p}, "row"))
			ws.active = len(ws.tabs) - 1
			m.syncActiveFloat()
			m.markWorkbenchDirty()
			return m.poolAttachSource(src)
		}
	case "ctrl-o":
		if len(items) > 0 {
			src := items[clampInt(m.poolSel, 0, len(items)-1)]
			m.floatSeq++
			tabID := ""
			if t := m.activeTab(); t != nil {
				tabID = t.id
			}
			w, h := m.defaultFloatingSize()
			x, y := m.placeFloating(w, h, tabID)
			p := m.newPane(src.GetTitle(), nil)
			f := &floating{id: fmt.Sprintf("float-%d", m.floatSeq), tabID: tabID, title: p.title, x: x, y: y, w: w, h: h, pane: p}
			m.floatings = append(m.floatings, f)
			m.activeFloat = f.id
			m.markWorkbenchDirty()
			return m.poolAttachSource(src)
		}
	case "ctrl-r":
		if len(items) > 0 {
			src := items[clampInt(m.poolSel, 0, len(items)-1)]
			return m.emit("terminal.restart", &pb.MethodParams{
				Endpoint: endpointOf(src), Id: src.GetTerminalId(),
			}, opMsg{op: "restart"})
		}
	case "ctrl-e":
		if len(items) > 0 {
			src := items[clampInt(m.poolSel, 0, len(items)-1)]
			m.openRename("terminal.rename", src.GetId(), src.GetTitle())
		}
	case "ctrl-k":
		if len(items) > 0 {
			return m.killSource(items[clampInt(m.poolSel, 0, len(items)-1)])
		}
	case "ctrl-x":
		if len(items) > 0 {
			return m.removeSource(items[clampInt(m.poolSel, 0, len(items)-1)])
		}
	case "backspace", "delete":
		if m.poolQuery != "" {
			r := []rune(m.poolQuery)
			m.poolQuery = string(r[:len(r)-1])
			m.poolSel = 0
		}
	case "/":
		m.poolQuery = ""
		m.poolSel = 0
	default:
		if char != "" && len([]rune(char)) == 1 && !strings.HasPrefix(key, "ctrl-") {
			m.poolQuery += char
			m.poolSel = 0
		}
	}
	return nil
}

// -------------------------------------------------- clipboard split + CRUD

func (m *model) clipboardFilteredIndices() []int {
	q := strings.ToLower(strings.TrimSpace(m.clipQuery))
	var out []int
	for i, item := range m.clipboard {
		if q == "" || strings.Contains(strings.ToLower(item), q) || matchSearchValue(item, q) != nil {
			out = append(out, i)
		}
	}
	return out
}

func (m *model) clipboardPreviewLines(width int) []overlayRun {
	indices := m.clipboardFilteredIndices()
	if len(indices) == 0 {
		return []overlayRun{
			run("Preview", stAccent),
			run("No clipboard entries.", stMuted),
			run("", stMuted),
			run("Press Ctrl-N to create a snippet.", stMuted),
		}
	}
	selPos := clampInt(m.clipSel, 0, len(indices)-1)
	rawIdx := indices[selPos]
	text := m.clipboard[rawIdx]
	rawLines := strings.Split(text, "\n")
	header := fmt.Sprintf("Entry #%d · %d lines · %d bytes", rawIdx+1, len(rawLines), len(text))
	out := []overlayRun{run(header, stAccent)}
	if rawIdx < len(m.clipboardIDs) && strings.HasPrefix(m.clipboardIDs[rawIdx], "custom:") {
		out = append(out, run("source: saved snippet", stFooterInfo))
	} else {
		out = append(out, run("source: clipboard history", stMuted))
	}
	out = append(out, run(strings.Repeat("\u2500", maxInt(1, width)), stPanelBorder))
	for _, line := range rawLines {
		if line == "" {
			out = append(out, run("", stContent))
			continue
		}
		for len(line) > 0 && width > 0 {
			chunk := sdk.Truncate(line, width)
			out = append(out, run(chunk, stContent))
			if len(chunk) >= len(line) {
				break
			}
			line = line[len(chunk):]
		}
	}
	return out
}

func (m *model) handleClipboardKey(key, char string) app.Cmd {
	indices := m.clipboardFilteredIndices()
	switch key {
	case "esc":
		if m.clipQuery != "" {
			m.clipQuery = ""
			m.clipSel = 0
			return nil
		}
		m.overlay = ""
		m.mode = modeLive
	case "up":
		m.clipSel = clampInt(m.clipSel-1, 0, maxInt(0, len(indices)-1))
	case "down":
		m.clipSel = clampInt(m.clipSel+1, 0, maxInt(0, len(indices)-1))
	case "enter":
		if len(indices) > 0 {
			rawIdx := indices[clampInt(m.clipSel, 0, len(indices)-1)]
			return m.pasteClipboardIndex(rawIdx)
		}
	case "ctrl-n":
		m.overlay = overlayPrompt
		m.promptKind = "clipboard.new"
		m.prompt = ""
		m.promptCursor = 0
		m.promptError = ""
	case "ctrl-e":
		if len(indices) > 0 {
			rawIdx := indices[clampInt(m.clipSel, 0, len(indices)-1)]
			m.overlay = overlayPrompt
			m.promptKind = "clipboard.edit"
			m.clipEditIndex = rawIdx
			m.prompt = m.clipboard[rawIdx]
			m.promptCursor = len([]rune(m.prompt))
			m.promptError = ""
		}
	case "ctrl-x":
		if len(indices) > 0 {
			rawIdx := indices[clampInt(m.clipSel, 0, len(indices)-1)]
			return m.deleteClipboardIndex(rawIdx)
		}
	case "backspace", "delete":
		if m.clipQuery != "" {
			r := []rune(m.clipQuery)
			m.clipQuery = string(r[:len(r)-1])
			m.clipSel = 0
		}
	case "/":
		m.clipQuery = ""
		m.clipSel = 0
	default:
		if char != "" && len([]rune(char)) == 1 && !strings.HasPrefix(key, "ctrl-") {
			m.clipQuery += char
			m.clipSel = 0
		}
	}
	return nil
}

func (m *model) pasteClipboardIndex(idx int) app.Cmd {
	if idx < 0 || idx >= len(m.clipboard) {
		return nil
	}
	m.overlay = ""
	m.mode = modeLive
	p := m.focusContentPane()
	if p == nil || p.sourceID == "" {
		m.notice("clipboard: no focused terminal")
		return nil
	}
	params := m.clipboardPasteParams(p)
	if idx < len(m.clipboardIDs) && m.clipboardIDs[idx] != "" && !strings.HasPrefix(m.clipboardIDs[idx], "custom:") {
		params.ClipboardId = m.clipboardIDs[idx]
	}
	return m.emit("clipboard.paste", params, opMsg{op: "paste"})
}

func (m *model) deleteClipboardIndex(idx int) app.Cmd {
	if idx < 0 || idx >= len(m.clipboard) {
		return nil
	}
	id := ""
	if idx < len(m.clipboardIDs) {
		id = m.clipboardIDs[idx]
	}
	text := m.clipboard[idx]
	m.clipboard = append(m.clipboard[:idx], m.clipboard[idx+1:]...)
	if idx < len(m.clipboardIDs) {
		m.clipboardIDs = append(m.clipboardIDs[:idx], m.clipboardIDs[idx+1:]...)
	}
	m.clipSel = clampInt(m.clipSel, 0, maxInt(0, len(m.clipboard)-1))
	if strings.HasPrefix(id, "custom:") {
		for i, c := range m.customClipboard {
			if c == text {
				m.customClipboard = append(m.customClipboard[:i], m.customClipboard[i+1:]...)
				break
			}
		}
		m.notice("deleted saved clipboard entry")
		return m.saveCustomClipboardCmd()
	}
	if id != "" {
		return m.emit("clipboard.history.delete", &pb.MethodParams{ClipboardId: id}, opMsg{op: "clipboard.delete"})
	}
	return nil
}

func (m *model) applyClipboardPrompt() app.Cmd {
	value := strings.TrimSpace(m.prompt)
	kind := m.promptKind
	m.prompt = ""
	m.promptCursor = 0
	m.promptKind = "command"
	m.overlay = overlayClipboard
	if value == "" {
		return nil
	}
	if kind == "clipboard.new" {
		m.customClipboard = append([]string{value}, m.customClipboard...)
		m.clipboard = append([]string{value}, m.clipboard...)
		m.clipboardIDs = append([]string{fmt.Sprintf("custom:%d", time.Now().UnixNano())}, m.clipboardIDs...)
		m.clipSel = 0
		m.notice("saved clipboard entry")
		return m.saveCustomClipboardCmd()
	}
	if kind == "clipboard.edit" && m.clipEditIndex >= 0 && m.clipEditIndex < len(m.clipboard) {
		old := m.clipboard[m.clipEditIndex]
		m.clipboard[m.clipEditIndex] = value
		updated := false
		for i, c := range m.customClipboard {
			if c == old {
				m.customClipboard[i] = value
				updated = true
				break
			}
		}
		if !updated {
			m.customClipboard = append([]string{value}, m.customClipboard...)
			if m.clipEditIndex < len(m.clipboardIDs) {
				m.clipboardIDs[m.clipEditIndex] = fmt.Sprintf("custom:%d", time.Now().UnixNano())
			}
		}
		m.notice("updated clipboard entry")
		return m.saveCustomClipboardCmd()
	}
	return nil
}

func clipboardStorageKeyObj() *apipb.StorageKey {
	return &apipb.StorageKey{AppId: v3shellAppID, Scope: apipb.StorageScope_STORAGE_SCOPE_PRIVATE, Key: clipboardStorageKey}
}

func (m *model) saveCustomClipboardCmd() app.Cmd {
	if m.demo || m.client == nil {
		return nil
	}
	data, err := json.Marshal(m.customClipboard)
	if err != nil {
		return nil
	}
	env := &apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_StoragePut{
			StoragePut: &apipb.StoragePutCommand{
				Key: clipboardStorageKeyObj(), Value: data,
			},
		},
	}
	raw, err := gproto.Marshal(env)
	if err != nil {
		return nil
	}
	return m.emit("access.call", &pb.MethodParams{Endpoint: "local", AccessCommand: raw}, opMsg{op: "clipboard.save"})
}

func (m *model) loadCustomClipboardCmd() app.Cmd {
	if m.demo || m.client == nil {
		return nil
	}
	env := &apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_StorageGet{
			StorageGet: &apipb.StorageGetCommand{
				Key: clipboardStorageKeyObj(),
			},
		},
	}
	raw, err := gproto.Marshal(env)
	if err != nil {
		return nil
	}
	return m.emit("access.call", &pb.MethodParams{Endpoint: "local", AccessCommand: raw}, opMsg{op: "clipboard.load"})
}

func (m *model) onCustomClipboardLoad(v opMsg) {
	if !v.ok || len(v.accessResult) == 0 {
		return
	}
	var env apipb.ResultEnvelope
	if err := gproto.Unmarshal(v.accessResult, &env); err != nil {
		return
	}
	value := env.GetStorageGet().GetEntry().GetValue()
	if len(value) == 0 {
		return
	}
	var items []string
	if json.Unmarshal(value, &items) != nil {
		return
	}
	m.customClipboard = items
	m.mergeCustomClipboard()
}

func (m *model) mergeCustomClipboard() {
	seen := map[string]bool{}
	for _, existing := range m.clipboard {
		seen[existing] = true
	}
	for i, item := range m.customClipboard {
		if seen[item] {
			continue
		}
		m.clipboard = append(m.clipboard, item)
		m.clipboardIDs = append(m.clipboardIDs, fmt.Sprintf("custom:%d", i))
		seen[item] = true
	}
}

// -------------------------------------------------- workbench tree CRUD

func (m *model) treeTabKey(wsIdx, tabIdx int) string {
	return strconv.Itoa(wsIdx) + ":" + strconv.Itoa(tabIdx)
}

func (m *model) treeDetailLines() []overlayRun {
	rows := m.treeRows()
	if len(rows) == 0 {
		return []overlayRun{run("Workbench", stAccent), run("No workspaces.", stMuted)}
	}
	row := rows[clampInt(m.treeSel, 0, len(rows)-1)]
	if row.space < 0 || row.space >= len(m.spaces) {
		return nil
	}
	ws := m.spaces[row.space]
	out := []overlayRun{
		run("Workbench Detail", stAccent),
		run("Workspace: "+ws.name, stContent),
	}
	if row.tab >= 0 && row.tab < len(ws.tabs) {
		t := ws.tabs[row.tab]
		out = append(out,
			run("Tab:       "+t.title+" ("+t.id+")", stFooterInfo),
			run("Panes:     "+strconv.Itoa(len(t.panes)), stContent),
		)
		for i, p := range t.panes {
			marker := "  "
			if row.paneID == p.id || (row.paneID == "" && i == t.focus) {
				marker = "\u25b8 "
			}
			out = append(out, run(marker+m.paneTitle(p), stMuted))
		}
		floatCnt := 0
		for _, f := range m.floatings {
			if f.tabID == t.id {
				floatCnt++
			}
		}
		out = append(out, run("Floats:    "+strconv.Itoa(floatCnt), stContent))
	}
	out = append(out,
		run("", stMuted),
		run("Actions", stAccent),
		run("\u2192/\u2190     Expand / collapse panes", stMuted),
		run("Enter   Jump to selection", stMuted),
		run("Ctrl-N  New tab", stMuted),
		run("Ctrl-R  Rename tab", stMuted),
		run("Ctrl-X  Close tab / pane", stMuted),
		run("Ctrl-D  Detach terminal", stMuted),
		run("Ctrl-Z  Toggle zoom", stMuted),
	)
	return out
}

func (m *model) handleWorkbenchTreeKey(key, char string) app.Cmd {
	rows := m.treeRows()
	switch key {
	case "esc":
		if m.treeQuery != "" {
			m.treeQuery = ""
			m.treeSel = 0
			return nil
		}
		m.overlay = ""
		m.mode = modeLive
	case "up":
		m.treeSel = clampInt(m.treeSel-1, 0, maxInt(0, len(rows)-1))
	case "down":
		m.treeSel = clampInt(m.treeSel+1, 0, maxInt(0, len(rows)-1))
	case "right":
		if len(rows) > 0 {
			row := rows[clampInt(m.treeSel, 0, len(rows)-1)]
			if m.treeExpanded == nil {
				m.treeExpanded = map[string]bool{}
			}
			m.treeExpanded[m.treeTabKey(row.space, row.tab)] = true
		}
	case "left":
		if len(rows) > 0 {
			row := rows[clampInt(m.treeSel, 0, len(rows)-1)]
			if m.treeExpanded != nil {
				delete(m.treeExpanded, m.treeTabKey(row.space, row.tab))
			}
			// Snap selection back to the parent tab row.
			updated := m.treeRows()
			for i, r := range updated {
				if r.space == row.space && r.tab == row.tab && r.paneID == "" && r.floatID == "" {
					m.treeSel = i
					break
				}
			}
		}
	case "enter":
		if len(rows) > 0 {
			m.selectTreeRow(rows[clampInt(m.treeSel, 0, len(rows)-1)])
		}
	case "ctrl-n":
		if len(rows) > 0 {
			row := rows[clampInt(m.treeSel, 0, len(rows)-1)]
			m.space = row.space
		}
		ws := m.ws()
		m.tabSeq++
		p := m.newPane("empty", nil)
		ws.tabs = append(ws.tabs, makeTab(fmt.Sprintf("tab-%d", m.tabSeq), fmt.Sprintf("tab-%d", m.tabSeq), []*pane{p}, "row"))
		ws.active = len(ws.tabs) - 1
		m.syncActiveFloat()
		m.markWorkbenchDirty()
	case "ctrl-r":
		if len(rows) > 0 {
			row := rows[clampInt(m.treeSel, 0, len(rows)-1)]
			if row.space >= 0 && row.space < len(m.spaces) {
				m.space = row.space
				ws := m.spaces[row.space]
				if row.tab >= 0 && row.tab < len(ws.tabs) {
					t := ws.tabs[row.tab]
					m.openRename("tab", t.id, t.title)
				}
			}
		}
	case "ctrl-x":
		if len(rows) > 0 {
			row := rows[clampInt(m.treeSel, 0, len(rows)-1)]
			if row.floatID != "" {
				if f := m.floatingByID(row.floatID); f != nil {
					cmd := m.closeFloating(f)
					m.treeSel = clampInt(m.treeSel, 0, maxInt(0, len(m.treeRows())-1))
					return cmd
				}
			}
			if row.space >= 0 && row.space < len(m.spaces) {
				m.space = row.space
				ws := m.spaces[row.space]
				if row.paneID != "" && row.tab >= 0 && row.tab < len(ws.tabs) {
					if p := m.paneByID(row.paneID); p != nil {
						m.closePane(ws.tabs[row.tab], p)
						m.treeSel = clampInt(m.treeSel, 0, maxInt(0, len(m.treeRows())-1))
						return nil
					}
				}
				if row.tab >= 0 && row.tab < len(ws.tabs) {
					cmd := m.closeTab(row.tab)
					m.treeSel = clampInt(m.treeSel, 0, maxInt(0, len(m.treeRows())-1))
					return cmd
				}
			}
		}
	case "ctrl-d":
		if len(rows) > 0 {
			row := rows[clampInt(m.treeSel, 0, len(rows)-1)]
			if row.paneID != "" {
				if p := m.paneByID(row.paneID); p != nil && p.sourceID != "" {
					return m.emit("terminal.detach", m.clipboardPasteParams(p), opMsg{op: "detach", ref: p.id})
				}
			}
		}
	case "ctrl-z":
		if len(rows) > 0 {
			row := rows[clampInt(m.treeSel, 0, len(rows)-1)]
			m.selectTreeRow(row)
			m.toggleZoom(m.focusPane())
		}
	case "backspace", "delete":
		if m.treeQuery != "" {
			r := []rune(m.treeQuery)
			m.treeQuery = string(r[:len(r)-1])
			m.treeSel = 0
		}
	case "/":
		m.treeQuery = ""
		m.treeSel = 0
	default:
		if char != "" && len([]rune(char)) == 1 && !strings.HasPrefix(key, "ctrl-") {
			m.treeQuery += char
			m.treeSel = 0
		}
	}
	return nil
}

// -------------------------------------------------- connections + cloud

func (m *model) mergeCloudDevicesIntoConnections() {
	seen := map[string]bool{}
	for i := range m.connections {
		seen[m.connections[i].name] = true
	}
	for _, src := range m.sources {
		if src.GetKind() != "device" {
			continue
		}
		name := strings.TrimSpace(src.GetEndpoint())
		if name == "" {
			name = strings.TrimSpace(src.GetId())
		}
		if name == "" || seen[name] {
			continue
		}
		tags := src.GetTags()
		needsPair := tags["device.needs_account_pair"] == "1" || tags["device.needs_account_pair"] == "true"
		health := strings.TrimSpace(tags["device.health"])
		if health == "" {
			if needsPair {
				health = "needs_pair"
			} else {
				health = "cloud"
			}
		}
		label := strings.TrimSpace(src.GetEndpointLabel())
		if label == "" {
			label = strings.TrimSpace(src.GetTitle())
		}
		if label == "" {
			label = name
		}
		m.connections = append(m.connections, connectionRow{
			name:      name,
			label:     label,
			kind:      "cloud-device",
			health:    health,
			needsPair: needsPair,
		})
		seen[name] = true
	}
}

func (m *model) connPairOrTest() app.Cmd {
	row := m.connSelected()
	if row == nil {
		m.notice("connections: nothing selected")
		return nil
	}
	if row.needsPair || row.kind == "cloud-device" {
		return m.emit("endpoint.pair", &pb.MethodParams{Endpoint: row.name},
			opMsg{op: "connections.pair", endpoint: row.name})
	}
	return m.connTest()
}

func (m *model) connSync() app.Cmd {
	return m.emit("endpoint.sync", nil, opMsg{op: "connections.sync"})
}

func (m *model) connDetailLines() []overlayRun {
	row := m.connSelected()
	if row == nil {
		return []overlayRun{
			run("Endpoint Detail", stAccent),
			run("No endpoint selected.", stMuted),
		}
	}
	label := row.label
	if label == "" {
		label = row.name
	}
	healthStyle := stMuted
	switch row.health {
	case "ok":
		healthStyle = stSuccess
	case "needs_pair":
		healthStyle = stWarning
	default:
		if row.health != "" && row.health != "unknown" {
			healthStyle = stWarning
		}
	}
	terms := 0
	for _, src := range m.terminals() {
		if endpointOf(src) == row.name {
			terms++
		}
	}
	out := []overlayRun{
		run("Endpoint Detail", stAccent),
		run("Label:     "+label, stContent),
		run("Name:      "+row.name, stMuted),
		run("Kind:      "+row.kind, stFooterInfo),
		run("Health:    "+row.health, healthStyle),
		run("Terminals: "+strconv.Itoa(terms), stContent),
	}
	if row.needsPair {
		out = append(out, run("Pairing:   requires account pair", stWarning))
	}
	out = append(out,
		run("", stMuted),
		run("Actions", stAccent),
		run("Enter / t  Test or pair endpoint", stMuted),
		run("r          Reconnect endpoint", stMuted),
		run("Space      Sync cloud endpoints", stMuted),
	)
	return out
}

func (m *model) cloudFooterRun() (footerRun, bool) {
	for _, src := range m.sources {
		if src.GetKind() != "cloud" {
			continue
		}
		tags := src.GetTags()
		if tags["cloud.logged_in"] == "1" || tags["cloud.status"] == "connected" || tags["cloud.status"] == "ok" {
			return footerRun{" \U000f015f", stFooterSuccess, "", 3}, true
		}
		return footerRun{" \U000f0163", stMuted, "", 3}, true
	}
	return footerRun{}, false
}

// -------------------------------------------------- split-pane overlay helper

func (m *model) isSplitPaneOverlay() bool {
	switch m.overlay {
	case overlayTerminalPool, overlayClipboard, overlayConnections, overlayWorkbenchTree:
		return true
	}
	return false
}

func (m *model) overlayDetailLines(width int) []overlayRun {
	switch m.overlay {
	case overlayTerminalPool:
		return m.poolDetailLines()
	case overlayClipboard:
		return m.clipboardPreviewLines(width)
	case overlayConnections:
		return m.connDetailLines()
	case overlayWorkbenchTree:
		return m.treeDetailLines()
	}
	return nil
}

func (m *model) overlaySplitLeftWidth(innerW int) int {
	if innerW < 48 {
		return innerW
	}
	ratio := 0.45
	if m.overlay == overlayClipboard && m.clipSplitRatio >= 0.2 && m.clipSplitRatio <= 0.8 {
		ratio = m.clipSplitRatio
	}
	leftW := int(float64(innerW) * ratio)
	return clampInt(leftW, 20, maxInt(20, innerW-22))
}
