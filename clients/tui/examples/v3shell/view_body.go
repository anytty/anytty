package main

import (
	"strconv"
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// --------------------------------------------------------------- pane chrome

func (m *model) paneSource(p *pane) *pb.Source {
	if p == nil || p.sourceID == "" {
		return nil
	}
	return m.sourceByID(p.sourceID)
}

func (m *model) paneTitle(p *pane) string {
	if p == nil {
		return ""
	}
	src := m.paneSource(p)
	if src == nil {
		if p.title != "" {
			return p.title
		}
		return p.id
	}
	terminal := strings.TrimSpace(src.GetTitle())
	if terminal == "" {
		terminal = strings.TrimSpace(src.GetTerminalId())
	}
	if terminal == "" {
		terminal = "terminal"
	}
	// The @suffix shows the endpoint's display label (machine name), falling
	// back to the raw endpoint id, like the picker tabs.
	endpoint := strings.TrimSpace(src.GetEndpointLabel())
	if endpoint == "" {
		endpoint = strings.TrimSpace(src.GetEndpoint())
	}
	if endpoint == "" {
		endpoint = "local"
	}
	return sdk.Truncate(terminal, 18) + "@" + endpoint
}

// sourceOwnerPane is the single pane that owns one terminal source's size.
// The daemon terminal has exactly ONE extent (its PTY cols/rows) and therefore
// exactly one owning pane; additional panes bound to the same source are
// followers that mirror that extent (legacy resize-ownership model). Ownership
// is a manual designation (ownerPaneBySource, the legacy panel.take_owner), so
// focus never decides it. The lookup covers every workspace tab AND every
// floating window, and it is a pure read: rendering must never create, move or
// delete a designation. A recorded owner that no longer binds the source falls
// back to the first pane (in tab order, then floatings) still bound to it.
func (m *model) sourceOwnerPane(sourceID string) *pane {
	if sourceID == "" {
		return nil
	}
	if id := m.ownerPaneBySource[sourceID]; id != "" {
		if p := m.paneByID(id); p != nil && p.sourceID == sourceID {
			return p
		}
	}
	for _, ws := range m.spaces {
		for _, t := range ws.tabs {
			for _, p := range t.panes {
				if p.sourceID == sourceID {
					return p
				}
			}
		}
	}
	for _, f := range m.floatings {
		if f.pane.sourceID == sourceID {
			return f.pane
		}
	}
	return nil
}

// sourceExtent is a source's authoritative terminal extent in cells. A live
// source reports its PTY cols/rows; a source that has not reported a size yet
// (0/0) falls back to the pane content rect, which is exactly the owner path's
// full-bleed behavior. The extent is (cols, rows) in the pane content rect
// because card content is inset by one cell on each side (see cardNodes).
func (m *model) sourceExtent(src *pb.Source, content rect) (int, int) {
	cols, rows := int(src.GetCols()), int(src.GetRows())
	if cols <= 0 || rows <= 0 {
		return maxInt(0, content.w), maxInt(0, content.h)
	}
	return cols, rows
}

// paneOwnsSource reports whether p is the single owning pane of its terminal
// source. A source-bound pane is a follower whenever another pane (or, when p
// lives in a floating window, no active-tab pane) owns the extent.
func (m *model) paneOwnsSource(p *pane) bool {
	if p == nil || p.sourceID == "" {
		return false
	}
	return m.sourceOwnerPane(p.sourceID) == p
}

func (m *model) paneState(p *pane, active bool) (string, string) {
	src := m.paneSource(p)
	if src != nil && src.GetExited() {
		return "\u00d7", stDanger
	}
	if p.pending != "" {
		return "\u25cc", stWarning
	}
	if src != nil {
		if active {
			return glyphRunning, stSuccess
		}
		return glyphRunning, stMuted
	}
	if p.sourceID == "" && len(p.lines) == 0 {
		return "empty", stMuted
	}
	if active {
		return "active", stSuccess
	}
	return "idle", stMuted
}

func (m *model) paneOwner(p *pane) (string, string, string) {
	src := m.paneSource(p)
	if src == nil {
		return "", stMuted, ""
	}
	if p.pending == "owner" {
		return "owner?", stWarning, ""
	}
	// Ownership is per SOURCE and manually designated (paneOwnsSource is the
	// ownerPaneBySource record, never focus): two panes can bind the same
	// terminal, but only the designated pane in the active tab owns its size
	// (the daemon PTY has one extent). The projected owner is the pair (this
	// pane is the source's owner pane) AND (this view holds the resize lease).
	// Everything else follows: a different pane on the same source is muted
	// with the take-owner action, exactly the old terminalChromeVM projection.
	// The demo exporter (view:demo) keeps its single lease-holding pane green.
	if m.paneOwnsSource(p) && m.paneHoldsResizeLease(p) {
		// Legacy terminalChromeVMFromBinding colors the projected owner
		// (this view owns resize) with StyleSuccess, not the accent; only
		// the pending/acquire state stays warning and the follower muted.
		return "owner", stSuccess, ""
	}
	return "follow", stMuted, "pane:" + p.id + ":take-owner"
}

// paneRun is one run of a pane's top border row.
type paneRun struct {
	text  string
	style string
	node  string
	mouse bool
}

func actionGroupWidth(n int) int {
	if n == 0 {
		return 0
	}
	return 2 + 3*n
}

// paneRuns builds one pane top-border row (paneChromeTopSlots port).
func (m *model) paneRuns(p *pane, active bool, width int) []paneRun {
	return m.paneRunsRect(p, active, width, 0)
}

func (m *model) paneRunsRect(p *pane, active bool, width, height int) []paneRun {
	frame := stPanelBorder
	if active {
		frame = stAccent
	}
	// Legacy panel_chrome.paneChromeStyle checks the copy-history content kind
	// BEFORE Active: a pane with an open copy/scrollback session draws its whole
	// frame in the yellow history-border color, focused or not. The title text
	// and action glyphs below keep their own accent styling, exactly as the old
	// renderer separated the border style from paneChromeTitleStyle/actionStyle.
	if m.copyFor(p) != nil {
		frame = stHistoryBorder
	}
	runs := []paneRun{{"\u250c", frame, "", false}, {"\u2500", frame, "", false}}
	// The legacy renderer overlays the top clipping marker on the second
	// border cell (render/content_overflow_marker.go), ahead of the lock/title
	// slot, so it never merges with the corner or the left marker. A live
	// follower only clips at the right/bottom (its extent box is top-aligned),
	// but the shared paneOverflow keeps the frozen copy path's top marker.
	if width >= 3 {
		if _, _, top, _ := m.paneOverflow(p, width-2, maxInt(0, height-2)); top {
			runs[1] = paneRun{glyphOverflowTop, stOverflowStyle, "", false}
		}
	}
	if width < 4 {
		return runs
	}
	innerRight := width - 1
	terminal := m.paneSource(p) != nil
	type glyphAction struct {
		name  string
		glyph string
	}
	var actions []glyphAction
	if m.zoomPane == p.id {
		// Legacy zoomed pane reduces top-right actions to [unzoom, close].
		full := []glyphAction{{"zoom", m.zoomGlyph(p)}, {"close", glyphClose}}
		if actionGroupWidth(len(full)) <= width-6 {
			actions = full
		} else if actionGroupWidth(1) <= width-5 {
			actions = full[len(full)-1:]
		}
	} else if terminal {
		full := []glyphAction{{"zoom", m.zoomGlyph(p)}, {"split-v", glyphSplitV}, {"split-h", glyphSplitH}, {"close", glyphClose}}
		if actionGroupWidth(len(full)) <= width-6 {
			actions = full
		} else if actionGroupWidth(1) <= width-5 {
			actions = full[len(full)-1:]
		}
	} else {
		// Empty panels still have the structural split/close actions. main keeps
		// these available before a terminal is attached; attachment is an
		// independent content action below the panel chrome.
		full := []glyphAction{{"split-v", glyphSplitV}, {"split-h", glyphSplitH}, {"close", glyphClose}}
		if actionGroupWidth(len(full)) <= width-6 {
			actions = full
		} else if actionGroupWidth(1) <= width-5 {
			actions = full[len(full)-1:]
		}
	}
	actionWidth := actionGroupWidth(len(actions))
	actionX := innerRight
	rightLimit := innerRight
	if len(actions) > 0 {
		actionX = innerRight - actionWidth - 1
		rightLimit = actionX - 1
	}

	type rightSlot struct {
		text  string
		style string
		node  string
		mouse bool
	}
	var right []rightSlot
	if terminal {
		ownerText, ownerStyle, ownerNode := m.paneOwner(p)
		stateText, stateStyle := m.paneState(p, active)
		if m.paneSizeMismatch(p, width, height) {
			stateText, stateStyle = "size?", stWarning
		}
		right = []rightSlot{
			{centerPad(stateText, 3), stateStyle, "", false},
			{centerPad("x"+strconv.Itoa(m.attachCount(p)), 4), frame, "", false},
			{centerPad(ownerText, maxInt(8, sdk.DisplayWidth(ownerText))), ownerStyle, ownerNode, ownerNode != ""},
		}
	} else {
		stateText, stateStyle := m.paneState(p, active)
		right = []rightSlot{{centerPad(" "+stateText+" ", 12), stateStyle, "", false}}
	}

	if st := m.copyFor(p); st != nil && st.offset > 0 {
		right = append([]rightSlot{{centerPad("+"+strconv.Itoa(st.offset)+"L", 6), stWarning, "", false}}, right...)
	}
	rightWidth := 0
	for _, slot := range right {
		rightWidth += sdk.DisplayWidth(slot.text)
	}
	leftWidth := maxInt(0, rightLimit-2)
	prefix := " " + glyphUnlock + " "
	if p.locked {
		prefix = " " + glyphLocked + " "
	}
	lockNode := "pane:" + p.id + ":lock"
	title := m.paneTitle(p)
	// Legacy paneChromeTerminalTitlePrefix: a non-default view-local content
	// layout marks the pane title with a "◇ " prefix, so a panned/centered/
	// fitted terminal is visible even when the shift is subtle.
	if !p.layout.isDefault() {
		title = glyphLayoutAdjusted + " " + title
	}
	minTitle := 0
	if title != "" {
		minTitle = 3
	}
	if sdk.DisplayWidth(prefix)+minTitle+rightWidth > leftWidth {
		prefix = ""
	}
	if sdk.DisplayWidth(prefix)+minTitle+rightWidth > leftWidth {
		right = nil
		rightWidth = 0
	}
	titleWidth := maxInt(0, leftWidth-sdk.DisplayWidth(prefix)-rightWidth)
	titleText := ""
	if title != "" {
		if titleWidth > 2 {
			titleText = " " + sdk.Truncate(title, titleWidth-2) + " "
		} else if titleWidth > 0 {
			titleText = sdk.Truncate(title, titleWidth)
		}
	}

	// v3 order: prefix -> title (advance eats the gap) -> right slots -> one
	// rule cell (rightLimit) -> action group -> trailing rule/corner.
	x := 2
	if prefix != "" {
		node := ""
		if terminal {
			node = lockNode
		}
		runs = append(runs, paneRun{prefix, frame, node, node != ""})
		x += sdk.DisplayWidth(prefix)
	}
	gap := titleWidth - sdk.DisplayWidth(titleText)
	if titleText != "" {
		titleStyle := stMuted
		if active {
			titleStyle = stAccent
		}
		runs = append(runs, paneRun{titleText, titleStyle, "", false})
		x += sdk.DisplayWidth(titleText)
	}
	if gap > 0 {
		runs = append(runs, paneRun{strings.Repeat("\u2500", gap), frame, "", false})
		x += gap
	}
	for _, slot := range right {
		runs = append(runs, paneRun{slot.text, slot.style, slot.node, slot.mouse})
		x += sdk.DisplayWidth(slot.text)
	}
	if len(actions) > 0 {
		if x < actionX {
			runs = append(runs, paneRun{strings.Repeat("\u2500", actionX-x), frame, "", false})
		}
		for index, action := range actions {
			if index == 0 {
				runs = append(runs, paneRun{edgeL, frame, "", false})
			}
			itemStyle := stInactiveGroup
			if active {
				itemStyle = stAccentGroup
			}
			runs = append(runs, paneRun{" " + action.glyph + " ", itemStyle, "pane:" + p.id + ":" + action.name, true})
		}
		runs = append(runs, paneRun{edgeRoundR, frame, "", false})
		x = actionX + actionWidth
	}
	tail := width - x
	if tail > 1 {
		runs = append(runs, paneRun{strings.Repeat("\u2500", tail-1), frame, "", false})
	}
	runs = append(runs, paneRun{"\u2510", frame, "", false})
	return runs
}

func (m *model) paneSizeMismatch(p *pane, width, height int) bool {
	src := m.paneSource(p)
	if src == nil || width <= 0 || height <= 0 || src.GetCols() <= 0 || src.GetRows() <= 0 {
		return false
	}
	// Only the source's owner pane can be "mismatched": the host resizes the
	// PTY to the owner, so a correctly-sized owner matches the terminal extent.
	// A follower's pane rect is unrelated to the terminal size by design (it
	// shows the extent at the owner's size), so it must never expose `size?`.
	if !m.paneOwnsSource(p) {
		return false
	}
	if m.zoomPane == p.id {
		return int(src.GetCols()) != maxInt(1, width) || int(src.GetRows()) != maxInt(1, height)
	}
	// card content is inset by one cell on each side/top/bottom.
	return int(src.GetCols()) != maxInt(1, width-2) || int(src.GetRows()) != maxInt(1, height-2)
}

// zoomGlyph is the zoom action's glyph: "↙" (unzoom) while this pane is the
// zoomed one, exactly the old pane.zoom toggle display rule.
func (m *model) zoomGlyph(p *pane) string {
	if m.zoomPane == p.id {
		return "\u2199"
	}
	return glyphZoom
}

// --------------------------------------------------------------- header

func paneRunsWidth(runs []paneRun) int {
	w := 0
	for _, r := range runs {
		w += sdk.DisplayWidth(r.text)
	}
	return w
}

func (m *model) headerTabRuns(ws *workspace, index int) []paneRun {
	t := ws.tabs[index]
	active := index == ws.active
	edgeLeft, body, edgeRight := stITabL, stITabBody, stITabR
	space, closeStyle := stITabSpace, stITabClose
	if active {
		edgeLeft, body, edgeRight = stTabL, stTabBody, stTabR
		space, closeStyle = stTabSpace, stTabClose
	}
	selectNode := "hdr:tab:" + strconv.Itoa(index)
	closeNode := "hdr:tabclose:" + strconv.Itoa(index)
	label := " " + tabIcon + " " + sdk.Truncate(t.title, 14) + " \u00b7 T" + strconv.Itoa(index+1) + " "
	return []paneRun{
		{edgeR, edgeLeft, selectNode, true},
		{label, body, selectNode, true},
		{edgeR, edgeRight, selectNode, true},
		{" ", space, selectNode, true},
		{tabClose, closeStyle, closeNode, true},
		{" ", space, selectNode, true},
	}
}

func (m *model) headerRuns() []paneRun {
	ws := m.ws()
	wsLabel := sdk.Truncate(ws.name, 18)
	wsRuns := []paneRun{
		{edgeL, stWSL, "", false},
		{" " + wsIcon + " " + wsLabel + " ", stWSBody, "hdr:workspace", true},
		{edgeR, stWSR, "hdr:workspace", true},
	}
	createRuns := []paneRun{
		{edgeR, stCreateL, "hdr:create", true},
		{" " + tabCreate + " ", stCreateBody, "hdr:create", true},
		{edgeRoundR, stCreateR, "hdr:create", true},
	}
	tabChunks := make([][]paneRun, len(ws.tabs))
	tabWidths := make([]int, len(ws.tabs))
	totalTabsW := 0
	for index := range ws.tabs {
		tabChunks[index] = m.headerTabRuns(ws, index)
		tabWidths[index] = paneRunsWidth(tabChunks[index])
		totalTabsW += tabWidths[index]
	}
	wsW := paneRunsWidth(wsRuns)
	createW := paneRunsWidth(createRuns)

	runs := append([]paneRun(nil), wsRuns...)
	if m.cols <= 0 || wsW+totalTabsW+createW <= m.cols || len(ws.tabs) == 0 {
		for _, chunk := range tabChunks {
			runs = append(runs, chunk...)
		}
		return append(runs, createRuns...)
	}
	// Overflow: keep the active tab visible and reserve room for the trailing +
	// create button so creating a new tab stays reachable on narrow widths.
	avail := maxInt(0, m.cols-wsW-createW)
	active := clampInt(ws.active, 0, len(ws.tabs)-1)
	start, end := active, active+1
	used := tabWidths[active]
	for {
		progressed := false
		if end < len(ws.tabs) && used+tabWidths[end] <= avail {
			used += tabWidths[end]
			end++
			progressed = true
		}
		if start > 0 && used+tabWidths[start-1] <= avail {
			used += tabWidths[start-1]
			start--
			progressed = true
		}
		if !progressed {
			break
		}
	}
	for i := start; i < end; i++ {
		runs = append(runs, tabChunks[i]...)
	}
	return append(runs, createRuns...)
}

// --------------------------------------------------------------- footer

func (m *model) scene() string {
	switch m.overlay {
	case overlayPicker:
		if m.pickerEndpointsOpen {
			return "terminal-picker-endpoints"
		}
		if m.pickerTagsOpen {
			return "terminal-picker-tags"
		}
		return "terminal-picker"
	case overlayTerminalPool:
		return "terminal-pool"
	case overlayHelp:
		return "help"
	case overlayPrompt:
		return "prompt"
	case overlayClipboard:
		// Dedicated scene: the history overlay only binds ↑/↓/enter/esc, so it
		// must not show the copy scene's PGUP/PGDN/Y/G footer.
		return "clipboard"
	case overlayConnections:
		return "connections"
	case overlayWorkbenchTree:
		return "workbench-tree"
	case overlayLog:
		return "log"
	case overlayFloatOverview:
		return "float-overview"
	}
	switch m.mode {
	case modePane, modeResize, modeTab, modeWorkspace, modeSystem, modeFloating:
		return m.mode
	}
	if m.copyActive() {
		return "copy"
	}
	return "live"
}

type footerRun struct {
	text     string
	style    string
	node     string
	priority int
}

func (m *model) footerRightRuns() []footerRun {
	var runs []footerRun
	if m.shortcutLocked {
		runs = append(runs, footerRun{" " + glyphKeyLock + " KEYLOCK", stWarning, "", 0})
	}
	tabFloats := m.tabFloatings()
	hidden := 0
	for _, f := range tabFloats {
		if f.collapsed {
			hidden++
		}
	}
	runs = append(runs,
		footerRun{" " + wsIcon + " " + sdk.Truncate(m.ws().name, 18), stFooter, "", 2},
		footerRun{" " + glyphFloat + " " + strconv.Itoa(len(tabFloats)), stFooterAccent, "fs:float:show", 1},
	)
	if hidden > 0 {
		runs = append(runs, footerRun{" " + glyphFloatHidden + " " + strconv.Itoa(hidden), stWarning, "fs:float:show", 3})
	}
	if cloudRun, ok := m.cloudFooterRun(); ok {
		runs = append(runs, cloudRun)
	}
	runs = append(runs,
		footerRun{" " + glyphTerm + " " + strconv.Itoa(m.terminalCount), stFooter, "", 4},
		footerRun{" ", stFooter, "", 4},
	)
	return runs
}

// selectActions ports selectFooterActionTokens: greedy fill, then tail.
func selectActions(actions []footerAction, limit int) []footerAction {
	var selected []footerAction
	used := 0
	truncated := false
	for _, action := range actions {
		tokenWidth := 1 + sdk.DisplayWidth(action.label)
		if len(selected) > 0 {
			tokenWidth += 3
		}
		if len(selected) > 0 && used+tokenWidth > limit {
			truncated = true
			break
		}
		if len(selected) == 0 && tokenWidth > limit {
			truncated = true
			break
		}
		selected = append(selected, action)
		used += tokenWidth
	}
	if !truncated || len(selected) == len(actions) {
		return selected
	}
	tail := actions[len(actions)-1]
	tailWidth := 1 + sdk.DisplayWidth(tail.label)
	if len(selected) > 0 {
		tailWidth += 3
	}
	for len(selected) > 0 && used+tailWidth > limit {
		dropped := selected[len(selected)-1]
		selected = selected[:len(selected)-1]
		used -= 1 + sdk.DisplayWidth(dropped.label)
		if len(selected) > 0 {
			used -= 3
		}
		tailWidth = 1 + sdk.DisplayWidth(tail.label)
		if len(selected) > 0 {
			tailWidth += 3
		}
	}
	if tailWidth <= limit && used+tailWidth <= limit {
		selected = append(selected, tail)
	}
	return selected
}

// filterFooterActions mirrors legacy tuiv3 contextual footer visibility: hide
// unavailable actions (e.g. tab.next/prev/jump/close on a single tab,
// workspace.next/prev/delete on a single workspace, detach/kill on empty panes,
// float close/hide when no floats exist) so useful actions like R RENAME stay
// prominent.
func (m *model) filterFooterActions(scene string, actions []footerAction) []footerAction {
	out := make([]footerAction, 0, len(actions))
	switch scene {
	case "tab":
		multi := len(m.ws().tabs) > 1
		for _, a := range actions {
			if !multi && (a.id == "tab.next" || a.id == "tab.previous" || a.id == "tab.jump.1" || a.id == "tab.close") {
				continue
			}
			out = append(out, a)
		}
		return out
	case "workspace":
		multi := len(m.spaces) > 1
		for _, a := range actions {
			if !multi && (a.id == "workspace.next" || a.id == "workspace.previous" || a.id == "workspace.delete") {
				continue
			}
			out = append(out, a)
		}
		return out
	case "pane":
		p := m.focusContentPane()
		src := m.paneSource(p)
		hasSource := p != nil && p.sourceID != ""
		needsReconnect := p != nil && (p.offline || p.detachedSourceID != "" || (src != nil && src.GetExited()))
		multiPane := m.activeTab() != nil && len(m.activeTab().panes) > 1
		for _, a := range actions {
			if !hasSource && (a.id == "panel.detach" || a.id == "panel.kill_and_close") {
				continue
			}
			if !needsReconnect && a.id == "panel.reconnect" {
				continue
			}
			if !multiPane && a.id == "panel.focus_prev" {
				continue
			}
			out = append(out, a)
		}
		return out
	case "floating":
		floats := m.tabFloatings()
		hasFloats := len(floats) > 0
		hasActive := m.activeFloating() != nil
		for _, a := range actions {
			if !hasFloats && (a.id == "floating.overview" || a.id == "floating.summon.1" || a.id == "floating.close" || a.id == "floating.collapse") {
				continue
			}
			if hasFloats && !hasActive && (a.id == "floating.close" || a.id == "floating.collapse") {
				continue
			}
			out = append(out, a)
		}
		return out
	}
	return actions
}

func (m *model) footerRuns() ([]footerRun, []footerRun) {
	scene := m.scene()
	spec := scenes[scene]
	var runs []footerRun
	if spec.icon != "" || spec.label != "" {
		badge := " " + spec.icon + " "
		if spec.label != "" {
			badge = " " + spec.icon + " " + spec.label + " "
		}
		token := modeStyles[scene]
		if token == "" {
			token = "footer-accent"
		}
		runs = append(runs, footerRun{badge, footerStyleTokens[token], "", 1})
	}
	right := m.footerRightRuns()
	reserve := 0
	for _, run := range right {
		if run.priority == 3 {
			continue
		}
		reserve += sdk.DisplayWidth(run.text)
	}
	badgeW := runsWidth(runs)
	limit := m.cols
	if m.cols >= 120 && scene == "live" {
		limit = maxInt(0, m.cols-reserve)
	} else if scene != "live" {
		// Secondary shortcut modes and overlays prioritize showing the full
		// command palette over passive right-side metadata; right indicators
		// still render automatically in whatever trailing space remains.
		sepW := 0
		if badgeW > 0 {
			sepW = 3
		}
		limit = maxInt(0, m.cols-badgeW-sepW)
	} else if m.cols < 100 {
		// Responsive narrow-width budget: leave space for the mode badge and
		// high-priority right indicators (keylock/float badge) instead of letting
		// action tokens crowd them out.
		rightMin := minInt(reserve, maxInt(8, m.cols/3))
		limit = maxInt(0, m.cols-badgeW-rightMin)
		if m.cols < 56 {
			limit = minInt(limit, 18)
		} else if m.cols < 72 {
			limit = minInt(limit, 32)
		}
	}
	actions := m.filterFooterActions(scene, spec.actions)
	selected := selectActions(actions, limit)
	for _, action := range selected {
		if len(runs) > 0 {
			runs = append(runs, footerRun{" \u00b7 ", stFooter, "", 1})
		}
		runs = append(runs, footerRun{" " + action.label, footerActionStyle(action), action.node, 1})
	}
	return runs, right
}

// trimRuns ports shell_bar.trimBarSegments: drop the highest-priority-number
// run until the width fits.
func trimRuns(runs []footerRun, width int) []footerRun {
	out := append([]footerRun(nil), runs...)
	total := func() int {
		sum := 0
		for _, run := range out {
			sum += sdk.DisplayWidth(run.text)
		}
		return sum
	}
	for total() > width && len(out) > 0 {
		index := 0
		for i, run := range out {
			if run.priority >= out[index].priority {
				index = i
			}
		}
		out = append(out[:index], out[index+1:]...)
	}
	return out
}

func (m *model) footerLine() string {
	runs, right := m.footerRuns()
	runs = trimRuns(runs, m.cols)
	leftWidth := 0
	for _, run := range runs {
		leftWidth += sdk.DisplayWidth(run.text)
	}
	right = trimRuns(right, m.cols-leftWidth)
	rightWidth := 0
	for _, run := range right {
		rightWidth += sdk.DisplayWidth(run.text)
	}
	pad := maxInt(0, m.cols-leftWidth-rightWidth)
	var b strings.Builder
	for _, run := range runs {
		b.WriteString(run.text)
	}
	b.WriteString(strings.Repeat(" ", pad))
	for _, run := range right {
		b.WriteString(run.text)
	}
	return b.String()
}

func centerPad(text string, cells int) string {
	text = sdk.Truncate(text, cells)
	pad := cells - sdk.DisplayWidth(text)
	left := pad / 2
	return strings.Repeat(" ", left) + text + strings.Repeat(" ", pad-left)
}

func (m *model) bodyNodes(out *[]*sdk.Builder, sl SolvedLayout) {
	var focused *pane
	for _, leaf := range sl.Leaves {
		if leaf.Focused {
			focused = leaf.Pane
			break
		}
	}
	paneFocus := m.mode == modeLive && m.activeFloat == "" && !m.copyActive()
	// Cards first, then the split drag regions. The drag regions are
	// transparent hit boxes, so they paint nothing but win the kernel's
	// same-area/later-declaration hit rule over every per-cell border and pane
	// focus node drawn here.
	for _, entry := range sl.order {
		if entry.divider {
			continue
		}
		leaf := sl.Leaves[entry.index]
		p := leaf.Pane
		// Keep the active panel fully bright and dim every sibling while a
		// panel is focused, matching the old TI overlay across pane/resize and
		// floating scenes. Modal overlays dim themselves separately.
		//
		// A floating window owns focus: every tiled card loses the active frame
		// and its chrome is dimmed, while the tiled app content stays at full
		// colour (the app around the window is not an overlay). Otherwise the
		// tiled pane and the float both keep the accent frame and the user sees
		// two purple windows.
		active := leaf.Focused && (paneFocus || m.copyActive())
		chromeDimmed := m.dimInactivePanels && m.overlay == "" && focused != nil && p != focused
		if m.activeFloat != "" || (m.mode != modeLive && !m.copyActive()) {
			chromeDimmed = true
		}
		contentDimmed := m.dimInactivePanels && m.overlay == "" && focused != nil && p != focused
		if m.zoomPane == p.id {
			m.zoomPaneNodes(out, leaf, paneFocus && leaf.Focused, contentDimmed)
		} else if m.isSplitLine() {
			m.splitLineCardNodes(out, leaf, active, paneFocus && leaf.Focused, chromeDimmed, contentDimmed)
		} else {
			m.cardNodes(out, leaf, active, paneFocus && leaf.Focused, chromeDimmed, contentDimmed)
		}
	}
	if m.isSplitLine() {
		m.splitLineDividerNodes(out, sl)
		return
	}
	for _, entry := range sl.order {
		if !entry.divider {
			continue
		}
		m.boundaryNodes(out, sl, sl.Dividers[entry.index])
	}
}

func (m *model) headerNodes(out *[]*sdk.Builder, sl SolvedLayout) {
	x := 0
	for _, run := range m.headerRuns() {
		width := sdk.DisplayWidth(run.text)
		if x >= m.cols {
			break
		}
		text := run.text
		if x+width > m.cols {
			text = sdk.Truncate(text, m.cols-x)
			width = sdk.DisplayWidth(text)
		}
		addRun(out, x, sl.HeaderRow, text, run.style, run.node, run.mouse, width)
		x += width
	}
	if x < m.cols {
		addRun(out, x, sl.HeaderRow, "", stHeaderFill, "", false, m.cols-x)
	}
}

// dimChromeStyle dims bright chrome runs while keeping dark inactive panel
// borders legible: #3b2f63 + dim is nearly invisible on #070611, so dimmed
// panel borders lift to muted+dim (#9ca3c9;dim) — still dimmer than the active
// accent border and still carrying the dim attribute.
func dimChromeStyle(s string) string {
	if s == stPanelBorder {
		return style(colorMuted, "", "dim")
	}
	return dimStyle(s)
}

// cardNodes draws one leaf card: full border + pane title/action chrome +
// content. The focused card keeps its accent frame in every mode;
// contentFocus only controls the embedded terminal box.
func (m *model) cardNodes(out *[]*sdk.Builder, leaf SolvedLeaf, active, contentFocus, chromeDimmed, contentDimmed bool) {
	p := leaf.Pane
	r := leaf.CardRect
	// Legacy renderCardPanel paints the whole panel with the theme background
	// before chrome/content. Without it every border/title/dot cell whose style
	// has no explicit bg would show the terminal default (black) instead of the
	// panel surface.
	addFillBox(out, r, "bg:"+colorBG)
	runs := m.paneRunsRect(p, active, r.w, r.h)
	focusNode := ""
	if m.paneSource(p) == nil {
		focusNode = "pane:" + p.id + ":focus"
	}
	rx := r.x
	for _, run := range runs {
		width := sdk.DisplayWidth(run.text)
		if rx >= m.cols {
			break
		}
		text := run.text
		if rx+width > m.cols {
			text = sdk.Truncate(text, m.cols-rx)
			width = sdk.DisplayWidth(text)
		}
		style := run.style
		if chromeDimmed {
			style = dimChromeStyle(style)
		}
		node, mouse := run.node, run.mouse
		if node == "" && focusNode != "" {
			node, mouse = focusNode, true
		}
		addRun(out, rx, r.y, text, style, node, mouse, width)
		rx += width
	}
	if r.h <= 0 || r.w <= 0 {
		return
	}
	frame := stPanelBorder
	if active {
		frame = stAccent
	}
	// The renderer decides per pane: an open copy session forces the yellow
	// history-border frame (legacy paneChromeStyle), matching paneRunsRect.
	if m.copyFor(p) != nil {
		frame = stHistoryBorder
	}
	if chromeDimmed {
		frame = dimChromeStyle(frame)
	}
	borderNode := ""
	if focusNode != "" {
		borderNode = focusNode
	}
	for row := 1; row < r.h-1; row++ {
		addRun(out, r.x, r.y+row, "\u2502", frame, borderNode, borderNode != "", 1)
		addRun(out, r.x+r.w-1, r.y+row, "\u2502", frame, borderNode, borderNode != "", 1)
	}
	addRun(out, r.x, r.y+r.h-1, "\u2514"+strings.Repeat("\u2500", maxInt(0, r.w-2))+"\u2518", frame, borderNode, borderNode != "", 0)
	m.subPaneNodes(out, p, leaf.ContentRect, contentFocus, contentDimmed)

	// Clipping markers on the card border, drawn last so they win over the
	// rules above: the legacy renderer overlays them on the border without
	// touching the content layer (render/content_overflow_marker.go). The top
	// marker is drawn on the top border row (paneRunsRect); the left marker sits
	// on the top content row's left edge, the right marker on the bottom content
	// row's right edge, and the bottom marker just before the bottom-right
	// corner (legacy contentOverflowVerticalMarkerY).
	//
	// Two sources of horizontal/vertical clipping share this chrome:
	//   - a frozen copy/scrollback pane whose window is scrolled or wider than
	//     the content area (copyOverflow), and
	//   - a live extent pane whose pane content is smaller than (or panned away
	//     from) the source's authoritative extent (the legacy extent model: the
	//     owner resizes the PTY to fit and only clips when the user pans/aligns,
	//     while a follower shows the owner's size and marks every clipped edge).
	if r.w > 2 && r.h > 2 {
		leftOverflow, rightOverflow, _, bottomOverflow := m.paneOverflow(p, r.w-2, r.h-2)
		markerStyle := stOverflowStyle
		if chromeDimmed {
			markerStyle = dimStyle(markerStyle)
		}
		if leftOverflow {
			addRun(out, r.x, r.y+1, glyphOverflowLeft, markerStyle, borderNode, borderNode != "", 1)
		}
		if rightOverflow {
			addRun(out, r.x+r.w-1, r.y+r.h-2, glyphOverflowRight, markerStyle, borderNode, borderNode != "", 1)
		}
		if bottomOverflow {
			addRun(out, r.x+r.w-2, r.y+r.h-1, glyphOverflowBottom, markerStyle, borderNode, borderNode != "", 1)
		}
	}

	// Full-card focus hit: a click anywhere on the tiled card (including the
	// terminal content) focuses this pane and clears activeFloat, so the user
	// can switch back from a floating window. The terminal box itself only
	// declares key/paste/wheel input; without this hit the click has no node
	// and the float keeps focus.
	*out = append(*out, sdk.Box().ID("pane:"+p.id+":focus").Pos(r.x, r.y).Width(r.w).Height(r.h).Input("mouse"))
}

// zoomPaneNodes renders a zoomed pane completely borderless, filling the full
// viewport like a native terminal (no card border, no title chrome).
func (m *model) zoomPaneNodes(out *[]*sdk.Builder, leaf SolvedLeaf, contentFocus, contentDimmed bool) {
	p := leaf.Pane
	r := leaf.ContentRect
	addFillBox(out, r, "bg:"+colorBG)
	m.subPaneNodes(out, p, r, contentFocus, contentDimmed)
	*out = append(*out, sdk.Box().ID("pane:"+p.id+":focus").Pos(r.x, r.y).Width(r.w).Height(r.h).Input("mouse"))
}

// splitLineCardNodes draws one leaf in split-line presentation: 1-row top
// chrome bar + full-width content without redundant double side/bottom borders.
func (m *model) splitLineCardNodes(out *[]*sdk.Builder, leaf SolvedLeaf, active, contentFocus, chromeDimmed, contentDimmed bool) {
	p := leaf.Pane
	r := leaf.CardRect
	addFillBox(out, r, "bg:"+colorBG)
	runs := m.paneRunsRect(p, active, r.w, r.h)
	focusNode := ""
	if m.paneSource(p) == nil {
		focusNode = "pane:" + p.id + ":focus"
	}
	rx := r.x
	for _, run := range runs {
		width := sdk.DisplayWidth(run.text)
		if rx >= r.x+r.w || rx >= m.cols {
			break
		}
		text := run.text
		if rx+width > r.x+r.w {
			text = sdk.Truncate(text, r.x+r.w-rx)
			width = sdk.DisplayWidth(text)
		}
		// Replace card corners with clean horizontal rule ends in split-line mode.
		if text == "\u250c" || text == "\u2510" {
			text = "\u2500"
		}
		style := run.style
		if chromeDimmed {
			style = dimChromeStyle(style)
		}
		node, mouse := run.node, run.mouse
		if node == "" && focusNode != "" {
			node, mouse = focusNode, true
		}
		addRun(out, rx, r.y, text, style, node, mouse, width)
		rx += width
	}
	m.subPaneNodes(out, p, leaf.ContentRect, contentFocus, contentDimmed)
	*out = append(*out, sdk.Box().ID("pane:"+p.id+":focus").Pos(r.x, r.y).Width(r.w).Height(r.h).Input("mouse"))
}

// splitLineDividerNodes renders shared 1-cell split dividers with box-drawing
// junction merging (├ ┤ ┬ ┴ ┼) and drag hit targets.
func (m *model) splitLineDividerNodes(out *[]*sdk.Builder, sl SolvedLayout) {
	type cellKey struct{ x, y int }
	const (
		dirUp    = 1
		dirRight = 2
		dirDown  = 4
		dirLeft  = 8
	)
	mask := map[cellKey]int{}
	nodeAt := map[cellKey]string{}
	for _, d := range sl.Dividers {
		if d.Split == nil {
			continue
		}
		node := "divider:" + d.TabID + ":" + strconv.Itoa(d.Split.seq)
		if d.Orient == "row" {
			x := d.Boundary.x
			for y := d.Boundary.y; y < d.Boundary.y+d.Boundary.h; y++ {
				k := cellKey{x, y}
				mask[k] |= dirUp | dirDown
				nodeAt[k] = node
			}
		} else {
			y := d.Boundary.y
			for x := d.Boundary.x; x < d.Boundary.x+d.Boundary.w; x++ {
				k := cellKey{x, y}
				mask[k] |= dirLeft | dirRight
				nodeAt[k] = node
			}
		}
	}
	// Connect T-junctions where one divider terminates adjacent to another.
	for _, d := range sl.Dividers {
		if d.Orient == "row" {
			x := d.Boundary.x
			if top := (cellKey{x, d.Boundary.y - 1}); mask[top] != 0 {
				mask[top] |= dirDown
			}
			if bot := (cellKey{x, d.Boundary.y + d.Boundary.h}); mask[bot] != 0 {
				mask[bot] |= dirUp
			}
		} else {
			y := d.Boundary.y
			if left := (cellKey{d.Boundary.x - 1, y}); mask[left] != 0 {
				mask[left] |= dirRight
			}
			if right := (cellKey{d.Boundary.x + d.Boundary.w, y}); mask[right] != 0 {
				mask[right] |= dirLeft
			}
		}
	}
	glyphFor := func(bits int) string {
		switch bits {
		case dirUp | dirDown:
			return "\u2502" // │
		case dirLeft | dirRight:
			return "\u2500" // ─
		case dirUp | dirDown | dirRight:
			return "\u251c" // ├
		case dirUp | dirDown | dirLeft:
			return "\u2524" // ┤
		case dirLeft | dirRight | dirDown:
			return "\u252c" // ┬
		case dirLeft | dirRight | dirUp:
			return "\u2534" // ┴
		case dirUp | dirDown | dirLeft | dirRight:
			return "\u253c" // ┼
		default:
			if bits&(dirUp|dirDown) != 0 {
				return "\u2502"
			}
			return "\u2500"
		}
	}
	divStyle := dimChromeStyle(stPanelBorder)
	for k, bits := range mask {
		addRun(out, k.x, k.y, glyphFor(bits), divStyle, nodeAt[k], true, 1)
	}
}

// paneOverflow reports the directions a pane's content is clipped. It merges
// the frozen copy-window overflow (copyOverflow) with the live extent overflow:
// a source-bound pane is clipped whenever the source's authoritative extent,
// positioned by the pane's view-local content layout, extends outside the pane
// content area. This is the legacy contentViewportOverflow rule: Left when
// extent.X < 0, Right when X+Cols > width, Top when Y < 0, Bottom when
// Y+Rows > height. The terminal box itself is always full-bleed; the extent is a
// drawn content footprint (content.offset/content.size), so the existing
// copy/non-host goldens are unchanged.
func (m *model) paneOverflow(p *pane, contentWidth, contentHeight int) (left, right, top, bottom bool) {
	if st := m.copyFor(p); st != nil {
		left, right, top, bottom = m.copyOverflow(st, contentWidth)
	}
	if !m.paneRendersExtent(p) {
		return left, right, top, bottom
	}
	content := rect{0, 0, maxInt(0, contentWidth), maxInt(0, contentHeight)}
	x, y, cols, rows := m.paneContentExtent(p, content)
	if x < 0 {
		left = true
	}
	if x+cols > content.w {
		right = true
	}
	if y < 0 {
		top = true
	}
	if y+rows > content.h {
		bottom = true
	}
	return left, right, top, bottom
}

// paneRendersExtent reports whether p is drawn by the host as a live terminal
// extent box (rather than a program-drawn line buffer): the host paints the live
// path, the pane is source-bound, and it is not showing a frozen copy window.
// Both the owner and its followers send their extent as content.offset/size.
func (m *model) paneRendersExtent(p *pane) bool {
	if p == nil || p.sourceID == "" || m.demo || !m.host {
		return false
	}
	// A copy/scrollback session owns the pane's interaction viewport; the
	// extent framing (and its placeholder mask) must not fight it, so a pane
	// showing a frozen copy window is never treated as an extent pane.
	if m.copyFor(p) != nil {
		return false
	}
	src := m.paneSource(p)
	return src != nil && src.GetKind() == "terminal"
}

// boundaryNodes declares the split's drag hit region. The regions are
// transparent 1x1 mouse boxes (they paint nothing), declared after every card,
// so dragging covers the WHOLE shared edge:
//
//   - row split: both adjacent border columns, a's right (boundary.x-1) and b's
//     left (boundary.x), over the split's full height;
//   - col split: both adjacent border rows, a's bottom (boundary.y-1) and b's
//     top (boundary.y), over the split's full width, except the columns where
//     b's top border carries its title/lock/state/owner/action or overflow
//     decorations. Those keep their own hit nodes, so the close/zoom/title
//     buttons are never stolen by the divider.
func (m *model) boundaryNodes(out *[]*sdk.Builder, sl SolvedLayout, d SolvedDivider) {
	sp := d.Split
	if sp == nil {
		return
	}
	node := "divider:" + d.TabID + ":" + strconv.Itoa(sp.seq)
	if d.Orient == "row" {
		for row := d.Rect.y; row < d.Rect.y+d.Rect.h; row++ {
			addHitBox(out, d.Boundary.x-1, row, node)
			addHitBox(out, d.Boundary.x, row, node)
		}
		return
	}
	for col := d.Rect.x; col < d.Rect.x+d.Rect.w; col++ {
		addHitBox(out, col, d.Boundary.y-1, node)
	}
	skip := m.dividerDecoratedCols(sl, d)
	for col := d.Rect.x; col < d.Rect.x+d.Rect.w; col++ {
		if skip[col] {
			continue
		}
		addHitBox(out, col, d.Boundary.y, node)
	}
}

// addHitBox declares one transparent 1x1 mouse target: no content means the
// kernel paints no cell, but the node still participates in hit testing.
func addHitBox(out *[]*sdk.Builder, x, y int, node string) {
	if node == "" {
		return
	}
	*out = append(*out, sdk.Box().ID(node).Pos(x, y).Width(1).Height(1).Input("mouse"))
}

// dividerDecoratedCols returns the columns of b's top border row that carry a
// title/action/state run, or any run with its own hit node. The hit-node test
// keeps the lock/owner/action buttons; the non-rule test also covers plain
// title text and the overflow marker, which have no node of their own.
func (m *model) dividerDecoratedCols(sl SolvedLayout, d SolvedDivider) map[int]bool {
	skip := map[int]bool{}
	if d.Split == nil || d.Split.b == nil {
		return skip
	}
	for _, leaf := range sl.Leaves {
		r := leaf.CardRect
		if r.y != d.Boundary.y || r.x < d.Rect.x || r.x >= d.Rect.x+d.Rect.w {
			continue
		}
		x := r.x
		for _, run := range m.paneRunsRect(leaf.Pane, leaf.Focused, r.w, r.h) {
			width := sdk.DisplayWidth(run.text)
			if width <= 0 {
				continue
			}
			if run.node != "" || !isRuleRun(run.text) {
				for col := x; col < x+width; col++ {
					skip[col] = true
				}
			}
			x += width
		}
	}
	return skip
}

// isRuleRun reports whether a top-border run is pure horizontal rule, the only
// cells the divider may cover without hiding a decoration.
func isRuleRun(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r != '\u2500' {
			return false
		}
	}
	return true
}

func (m *model) subPaneNodes(out *[]*sdk.Builder, p *pane, r rect, active, dimmed bool) {
	src := m.paneSource(p)
	if src != nil && !m.demo && m.host {
		props := map[string]string{
			"chrome.inset":      "0",
			"chrome.background": stExtentPlaceholder,
		}
		if dimmed {
			props["chrome.dim"] = "1"
		}
		// The program designates the resize owner explicitly: exactly the
		// sourceOwnerPane declares chrome.owner=1 so the host resizes the single
		// PTY to that pane's content rect. A follower never declares it, so
		// focusing a follower cannot steal the size (manual ownership, the legacy
		// panel.take_owner model).
		if m.paneOwnsSource(p) && m.paneHoldsResizeLease(p) {
			props["chrome.owner"] = "1"
		}
		st := m.copyFor(p)
		if st != nil {
			// The copy scene lives in the program: the host paints the
			// cursor/selection/matches and resolves terminal.copy{sel}
			// against the window the view shows.
			st.cols = r.w
			st.viewRows = r.h
			m.clampCopyCursorToViewport(st)
			for key, value := range m.copyProps(st) {
				props[key] = value
			}
		}
		// One terminal source has one size, owned by a single pane. The owner
		// drives the PTY resize via chrome.owner=1, so its terminal box is
		// always declared at the FULL pane content rect r: the PTY stays
		// full-bleed for every pane, and the view-local content layout
		// (Ctrl-R align/center/pan) is expressed purely as a content.offset /
		// content.size prop that shifts the drawn screen inside that box. The
		// component masks the cells outside the extent footprint with the dim
		// `·` placeholder and the caller draws the border clipping markers.
		//
		// A frozen copy/scrollback session owns the pane viewport and must stay
		// unshifted (its own window already positions the rows): the content
		// layout framing is declared only on the live path.
		if st == nil {
			props[terminalPropContentOffset] = m.contentOffsetProp(p, r)
			props[terminalPropContentSize] = m.contentSizeProp(p, r)
			props[terminalPropPlaceholder] = stExtentPlaceholder
		}
		termH := r.h
		if src.GetExited() && st == nil && r.h >= 4 {
			termH = r.h - 2
		}
		term := sdk.Terminal(p.sourceID).ID(p.id).Pos(r.x, r.y).Width(r.w).Height(termH).
			Props(props).
			Input("key", "paste", "wheel").
			Focused(active)
		if st != nil {
			// The program cursor wins over the PTY cursor (the compositor
			// prefers the kernel frame cursor). The edit caret lives in the
			// footer search bar, so the panel keeps the selection cursor.
			term.Cursor(st.cursorRow, st.cursorCol, "block")
		}
		*out = append(*out, term)
		if src.GetExited() && st == nil && r.h >= 4 {
			m.exitedBannerNodes(out, p, rect{r.x, r.y + termH, r.w, 2}, dimmed, false, "")
		}
		return
	}
	if src == nil {
		// A pane with no source normally shows the empty-panel CTA, but a frozen
		// copy window replaces that content entirely. (Live terminals always
		// have a source, so this path is the program-drawn copy window used by
		// the offline rasterizer and tests.)
		if st := m.copyFor(p); st != nil {
			m.copyWindowNodes(out, p, r, st, dimmed)
			return
		}
		if !m.demo && (p.pending == "bind" || p.pending == "restart") {
			m.connectingPaneNodes(out, p, r, dimmed)
			return
		}
		if !m.demo && ((p.sourceID != "" && p.offline) || (p.sourceID == "" && p.detachedSourceID != "")) {
			m.offlinePaneNodes(out, p, r, dimmed, false, "")
			return
		}
		if p.sourceID == "" {
			if len(p.lines) == 0 {
				// Only the focused empty panel carries the CTA selection
				// highlight; background panels render the default (first) entry,
				// like main.
				m.emptyPaneNodes(out, p, r, p == m.focusContentPane(), dimmed)
				return
			}
			// A local pane with program-drawn lines (demo/paste) scrolls its
			// line window instead of showing the attach/create CTA.
		}
		// Offline bound pane: keep the pane (and its binding) visible instead of
		// replacing it with the attach/create CTA.
	}
	lines := p.lines
	if len(lines) == 0 {
		lines = []string{""}
	}
	// scroll is the local (source-less/offline) pane's window start; wheel up
	// scrolls older content into view. Live terminal panes ignore it.
	start := clampInt(p.scroll, 0, maxInt(0, len(lines)-1))
	for index := 0; index < r.h; index++ {
		text := ""
		if start+index < len(lines) {
			text = lines[start+index]
		}
		style := stContent
		if dimmed {
			style = dimStyle(style)
		}
		addRun(out, r.x, r.y+index, sdk.Truncate(text, r.w), style,
			"pane:"+p.id+":focus", true, r.w)
	}
}

// copyWindowNodes paints a frozen copy/scrollback window in program-drawn
// panes (the offline rasterizer and tests; live terminals are painted by the
// host component). It mirrors render.RenderContentViewport: the window scrolls
// by the session offset, each row is clipped to the pane width, and any rows
// the window does not cover are filled with the dim extent placeholder dots so
// the pane behind never shows through (recommended `extent_placeholder`).
func (m *model) copyWindowNodes(out *[]*sdk.Builder, p *pane, r rect, st *copyState, dimmed bool) {
	if r.w <= 0 || r.h <= 0 || st == nil {
		return
	}
	st.cols = r.w
	st.viewRows = r.h
	// st.rows is the window the host already positioned at st.offset, so it is
	// painted from the top of the content area; the session's offset only
	// drives the overflow markers (older/newer content outside the window).
	windowStyle := stContent
	if dimmed {
		windowStyle = dimStyle(windowStyle)
	}
	placeholderStyle := stExtentPlaceholder
	if dimmed {
		placeholderStyle = dimStyle(placeholderStyle)
	}
	for row := 0; row < r.h; row++ {
		text := ""
		style := windowStyle
		if row < len(st.rows) {
			text = sdk.Truncate(st.rows[row], r.w)
		} else {
			// The window does not cover this row: fill it with the dim extent
			// dots so the pane behind never shows through.
			text = strings.Repeat(extentPlaceholder, r.w)
			style = placeholderStyle
		}
		addRun(out, r.x, r.y+row, text, style, "pane:"+p.id+":focus", true, r.w)
	}
}

func (m *model) emptyPaneNodes(out *[]*sdk.Builder, p *pane, r rect, active, dimmed bool) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	// The empty content area has no terminal component to provide a mouse hit
	// target. Keep the whole area clickable so selecting a blank panel still
	// moves focus and updates its border highlight; the smaller CTA boxes below
	// win hit testing when the user clicks an action label.
	*out = append(*out, sdk.Box().ID("pane:"+p.id+":focus").Pos(r.x, r.y).
		Width(r.w).Height(r.h).Input("mouse"))
	lines := []struct{ text, style, action string }{
		{"○ No terminal connected", stEmptyCTA, ""},
		{"Choose a terminal or create one.", stMuted, ""},
		{"", stMuted, ""},
		{"Choose how to start", stMuted, ""},
	}
	// main renders the CTA list with the highlighted entry bracketed and the
	// rest in square brackets; the same selection is used by keyboard and mouse.
	actions := []struct{ label, style, action string }{
		{"Attach existing terminal", stAccent, "empty-attach"},
		{"Create new terminal", stSuccess, "empty-create"},
		{"Open terminal manager", stEmptyCTA, "empty-manager"},
		{"Close pane", stDangerStrong, "close"},
	}
	selected := 0
	if active {
		selected = clampInt(p.emptySel, 0, len(actions)-1)
	}
	for index, action := range actions {
		text := "[ " + action.label + " ]"
		if index == selected {
			text = "► " + action.label + " ◄"
		}
		lines = append(lines, struct{ text, style, action string }{text, action.style, action.action})
	}
	start := maxInt(0, (r.h-len(lines))/2)
	for i, line := range lines {
		if start+i >= r.h {
			break
		}
		width := sdk.DisplayWidth(line.text)
		if width == 0 {
			continue
		}
		x := r.x + maxInt(0, (r.w-width)/2)
		style := line.style
		if dimmed {
			style = dimStyle(style)
		}
		addRun(out, x, r.y+start+i, line.text, style, "pane:"+p.id+":"+line.action, line.action != "", width)
	}
}

func (m *model) exitedBannerNodes(out *[]*sdk.Builder, p *pane, r rect, dimmed, isFloat bool, floatID string) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	prefix := "pane:" + p.id + ":"
	if isFloat && floatID != "" {
		prefix = "float:" + floatID + ":"
	}
	hdr := "\u00d7 Terminal exited \u00b7 " + sdk.Truncate(m.paneTitle(p), maxInt(1, r.w-22))
	hdrStyle := stWarning
	if dimmed {
		hdrStyle = dimStyle(hdrStyle)
	}
	addRun(out, r.x, r.y, sdk.Truncate(hdr, r.w), hdrStyle, "", false, r.w)
	if r.h < 2 {
		return
	}
	buttons := []struct{ label, style, action string }{
		{"[ Restart ]", stSuccess, "restart"},
		{"[ Reconnect ]", stFooterInfo, "reconnect"},
		{"[ Close ]", stDangerStrong, "close"},
	}
	x := r.x + 1
	for i, btn := range buttons {
		if i > 0 {
			x += 2
		}
		w := sdk.DisplayWidth(btn.label)
		if x+w > r.x+r.w {
			break
		}
		st := btn.style
		if dimmed {
			st = dimStyle(st)
		}
		addRun(out, x, r.y+1, btn.label, st, prefix+btn.action, true, w)
		x += w
	}
}

func (m *model) offlinePaneNodes(out *[]*sdk.Builder, p *pane, r rect, dimmed, isFloat bool, floatID string) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	prefix := "pane:" + p.id + ":"
	if isFloat && floatID != "" {
		prefix = "float:" + floatID + ":"
	}
	*out = append(*out, sdk.Box().ID(prefix+"focus").Pos(r.x, r.y).Width(r.w).Height(r.h).Input("mouse"))
	sourceRef := p.sourceID
	header := "\u25cc Terminal offline"
	hint := "Endpoint disconnected or unavailable."
	if sourceRef == "" && p.detachedSourceID != "" {
		sourceRef = p.detachedSourceID
		header = "\u25cc Terminal detached"
		hint = "Session kept alive on daemon."
	}
	lines := []struct{ text, style, action string }{
		{header, stWarning, ""},
		{shortSourceID(sourceRef), stMuted, ""},
		{hint, stMuted, ""},
		{"", stMuted, ""},
		{"[ Reconnect ]", stSuccess, "reconnect"},
		{"[ Attach another terminal ]", stAccent, "empty-attach"},
		{"[ Close pane ]", stDangerStrong, "close"},
	}
	start := maxInt(0, (r.h-len(lines))/2)
	for i, line := range lines {
		if start+i >= r.h {
			break
		}
		w := sdk.DisplayWidth(line.text)
		if w == 0 {
			continue
		}
		x := r.x + maxInt(0, (r.w-w)/2)
		st := line.style
		if dimmed {
			st = dimStyle(st)
		}
		node := ""
		if line.action != "" {
			node = prefix + line.action
		}
		addRun(out, x, r.y+start+i, sdk.Truncate(line.text, r.w), st, node, node != "", minInt(w, r.w))
	}
}

func (m *model) connectingPaneNodes(out *[]*sdk.Builder, p *pane, r rect, dimmed bool) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	*out = append(*out, sdk.Box().ID("pane:"+p.id+":focus").Pos(r.x, r.y).Width(r.w).Height(r.h).Input("mouse"))
	msg := "\u25cc Connecting terminal..."
	if p.pending == "restart" {
		msg = "\u25cc Restarting terminal..."
	}
	st := stWarning
	if dimmed {
		st = dimStyle(st)
	}
	w := minInt(sdk.DisplayWidth(msg), r.w)
	x := r.x + maxInt(0, (r.w-w)/2)
	y := r.y + r.h/2
	addRun(out, x, y, sdk.Truncate(msg, r.w), st, "pane:"+p.id+":focus", true, w)
}

// footerHintOnly reports whether a footer node is a merged group token whose
// individual keys cannot be represented by a single click. The legacy
// compactFooterActionGroup marked such groups ClickHintOnly, so they render as
// non-clickable hints.
func footerHintOnly(node string) bool {
	switch node {
	case "fs:resize:align", "fs:resize:center", "fs:resize:pan":
		return true
	}
	return false
}

func (m *model) footerNodes(out *[]*sdk.Builder, sl SolvedLayout) {
	y := sl.FooterRow
	runs, right := m.footerRuns()
	runs = trimRuns(runs, m.cols)
	leftWidth := 0
	for _, run := range runs {
		leftWidth += sdk.DisplayWidth(run.text)
	}
	right = trimRuns(right, m.cols-leftWidth)
	rightWidth := 0
	for _, run := range right {
		rightWidth += sdk.DisplayWidth(run.text)
	}
	pad := maxInt(0, m.cols-leftWidth-rightWidth)
	x := 0
	for _, run := range runs {
		width := sdk.DisplayWidth(run.text)
		if width <= 0 {
			continue
		}
		// Merged resize group tokens (ALIGN/CENTER/PAN) each stand for several
		// keys, so one click cannot represent them: render them as
		// non-clickable hints (the legacy marked merged groups ClickHintOnly).
		// Every atomic footer token stays clickable.
		clickable := run.node != "" && !footerHintOnly(run.node)
		addRun(out, x, y, run.text, run.style, run.node, clickable, width)
		x += width
	}
	if pad > 0 {
		addRun(out, x, y, "", stFooterFill, "", false, pad)
	}
	x += pad
	for _, run := range right {
		width := sdk.DisplayWidth(run.text)
		if width <= 0 {
			continue
		}
		clickable := run.node != "" && !footerHintOnly(run.node)
		addRun(out, x, y, run.text, run.style, run.node, clickable, width)
		x += width
	}
}
