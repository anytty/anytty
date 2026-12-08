package main

import (
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk/app"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// ------------------------------------------------------------------- mouse

func (m *model) onMouse(ev *pb.MouseEvent) app.Cmd {
	action := ev.GetAction()
	node := ev.GetNode()
	x, y := int(ev.GetX()), int(ev.GetY())

	switch action {
	case "release":
		wasDragging := m.dragging
		m.dragging = ""
		m.clearCopyDragScroll()
		if wasDragging != "" {
			// A divider drag changes the layout: write it once on release
			// instead of on every pointer move.
			return m.flushWorkbenchCmd()
		}
		return nil
	case "drag":
		if m.dragging == "clip:divider" && m.overlay == overlayClipboard {
			if ov := Solve(m).Overlay; ov != nil && ov.InnerW > 0 {
				rel := float64((x-1)-(ov.FrameRect.x+1)) / float64(ov.InnerW)
				if rel < 0.22 {
					rel = 0.22
				}
				if rel > 0.78 {
					rel = 0.78
				}
				m.clipSplitRatio = rel
			}
			return nil
		}
		if m.overlay != "" {
			// A modal owns the pointer: drop any drag that started before it
			// opened instead of letting it reach the pane/divider below.
			m.dragging = ""
			m.clearCopyDragScroll()
			return nil
		}
		if strings.HasPrefix(m.dragging, "copy:") {
			paneID := strings.TrimPrefix(m.dragging, "copy:")
			if p := m.paneByID(paneID); p != nil {
				m.placeCopyCursorAtMouse(p, m.copyFor(p), x, y)
				// The pointer also drives the legacy edge auto-scroll: hold it
				// at the top/bottom content row while a MARK is set and the
				// selection keeps growing older/newer every 100ms.
				return m.setCopyDragEdge(p, x, y)
			}
			m.clearCopyDragScroll()
			return nil
		}
		m.dragMove(x, y)
		return nil
	}
	// Copy sessions are per pane; a press only changes the active pane, so
	// input ownership moves with it while the other pane keeps its scrollback
	// position (the old CopyModeByView model).
	return m.handlePress(node, x, y)
}

func (m *model) handlePress(node string, x, y int) app.Cmd {
	// Modal guard: while an overlay is open only its own nodes may react.
	// Divider/pane/float/header/footer nodes are ignored outright, so a click
	// or drag can never fall through to the layout below the dialog.
	if m.overlay != "" {
		if node == "overlay:backdrop" || node == "overlay:esc" {
			return m.dismissOverlay()
		}
		if node == "overlay:frame" {
			return nil
		}
		if !m.overlayOwnsNode(node) {
			return nil
		}
	}
	if strings.HasPrefix(node, "divider:") {
		m.dragging = node
		m.dragLastX, m.dragLastY = x, y
		m.dragOffset = 0
		if seq, ok := dividerNodeSeq(node); ok {
			for _, d := range Solve(m).Dividers {
				if d.Split == nil || d.Split.seq != seq {
					continue
				}
				if d.Orient == "row" {
					m.dragOffset = (x - 1) - d.Boundary.x
				} else {
					m.dragOffset = (y - 1) - d.Boundary.y
				}
				break
			}
		}
		return nil
	}
	if strings.HasPrefix(node, "float:") && strings.HasSuffix(node, ":resize") {
		parts := strings.SplitN(node, ":", 3)
		f := m.floatingByID(parts[1])
		if f != nil {
			m.dragging = "float-resize:" + f.id
			m.dragLastX, m.dragLastY = x, y
			m.dragStartW, m.dragStartH = f.w, f.h
			m.raiseFloating(f)
		}
		return nil
	}
	if strings.HasPrefix(node, "float:") && strings.HasSuffix(node, ":title") {
		parts := strings.SplitN(node, ":", 3)
		m.dragging = parts[1]
		m.dragLastX, m.dragLastY = x, y
		m.raiseFloating(m.floatingByID(m.dragging))
		return nil
	}
	if strings.HasPrefix(node, "float:") && strings.HasSuffix(node, ":focus") {
		parts := strings.SplitN(node, ":", 3)
		if f := m.floatingByID(parts[1]); f != nil {
			if f.collapsed {
				return nil
			}
			m.raiseFloating(f)
			m.mode = modeLive
			m.activeFloat = f.id
		}
		return nil
	}
	if strings.HasPrefix(node, "picker:tab:") {
		index := atoiNode(node, "picker:tab:")
		if index >= 0 && index < len(m.pickerTabs()) {
			m.pickerTab = index
			m.picker = 0
		}
		return nil
	}
	if strings.HasPrefix(node, "picker-ep:") && m.overlay == overlayPicker {
		index := atoiNode(node, "picker-ep:")
		items := m.filteredPickerEndpoints()
		if index >= 0 && index < len(items) {
			m.pickerTab = items[index].tabIndex
			m.picker = 0
			m.pickerEndpointsOpen = false
		}
		return nil
	}
	if strings.HasPrefix(node, "pool:") && m.overlay == overlayTerminalPool {
		if node == "pool:new" {
			return m.attach(-1, false)
		}
		index := atoiNode(node, "pool:")
		items := m.poolTerminals()
		if index < 0 || index >= len(items) {
			return nil
		}
		if m.poolSel != index {
			m.poolSel = index
			return nil
		}
		return m.poolAttachSource(items[index])
	}
	if node == "clip:divider" && m.overlay == overlayClipboard {
		m.dragging = "clip:divider"
		return nil
	}
	if strings.HasPrefix(node, "picker-tag:") {
		index := atoiNode(node, "picker-tag:")
		m.pickerTagSel = index
		m.togglePickerTag(index)
		return nil
	}
	if strings.HasPrefix(node, "picker-status:") {
		m.pickerFilter = atoiNode(node, "picker-status:")
		m.picker = 0
		return nil
	}
	if strings.HasPrefix(node, "connection:") && m.overlay == overlayConnections {
		index := atoiNode(node, "connection:")
		if index >= 0 && index < len(m.connections) {
			if m.connSel == index {
				return m.connPairOrTest()
			}
			m.connSel = index
		}
		return nil
	}
	if strings.HasPrefix(node, "prompt-field:") && m.overlay == overlayPrompt && m.promptKind == "terminal.create" {
		index := atoiNode(node, "prompt-field:")
		if index >= 0 && index < len(m.promptFields) {
			m.ensurePromptCursors()
			m.promptField = index
			// The row hitbox already identifies the field. Keep the caret at the
			// end, matching the old form's mouse-focus behavior.
			m.promptCursors[index] = len([]rune(m.promptFields[index]))
			m.promptError = ""
			m.clearPromptSuggestions()
			return m.refreshCreateSuggestions(false)
		}
		return nil
	}
	if strings.HasPrefix(node, "prompt-suggestion:") && m.overlay == overlayPrompt && m.promptKind == "terminal.create" {
		index := atoiNode(node, "prompt-suggestion:")
		if index >= 0 && index < len(m.promptSuggestions) {
			m.promptField = m.promptSuggestionField
			m.promptSuggestionSel = index
			return m.handleCreateSuggestionKey("enter", "")
		}
		return nil
	}
	if strings.HasPrefix(node, "prompt:") && m.overlay == overlayPrompt {
		// A command-palette candidate row: clicking it runs exactly what Enter
		// on that row runs (same runCommand path).
		if m.promptKind == "terminal.create" || m.promptKind == "rename" || m.promptKind == "terminal.rename" {
			return nil
		}
		index := atoiNode(node, "prompt:")
		matches := m.promptMatches()
		if index < 0 || index >= len(matches) {
			return nil
		}
		m.promptSel = index
		return m.runCommand(matches[index])
	}
	if strings.HasPrefix(node, "picker:") && m.overlay == overlayPicker {
		// A picker row hit box (terminal row or the "+ New terminal" row).
		// The first click selects the row; clicking the already-selected row
		// activates it exactly like Enter in handlePickerKey (attach the
		// terminal, or open the create form on the + New terminal row). A
		// plain click carries no Tab modifier, so it maps to the Enter path
		// (attach), not the split path.
		index := atoiNode(node, "picker:")
		rows := m.pickerRows()
		if index < 0 || index >= len(rows) {
			return nil
		}
		if m.picker != index {
			m.picker = index
			return nil
		}
		return m.attach(index, false)
	}
	if strings.HasPrefix(node, "tree:") && m.overlay == overlayWorkbenchTree {
		// First click selects the row, second click jumps (Enter parity).
		index := atoiNode(node, "tree:")
		rows := m.treeRows()
		if index < 0 || index >= len(rows) {
			return nil
		}
		if m.treeSel != index {
			m.treeSel = index
			return nil
		}
		m.selectTreeRow(rows[index])
		return nil
	}
	if strings.HasPrefix(node, "clip:") && m.overlay == overlayClipboard {
		pos := atoiNode(node, "clip:")
		indices := m.clipboardFilteredIndices()
		if pos < 0 || pos >= len(indices) {
			return nil
		}
		if m.clipSel != pos {
			m.clipSel = pos
			return nil
		}
		return m.pasteClipboardIndex(indices[pos])
	}
	if strings.HasPrefix(node, "float-ov:") && m.overlay == overlayFloatOverview {
		index := atoiNode(node, "float-ov:")
		items := m.tabFloatings()
		if index < 0 || index >= len(items) {
			return nil
		}
		if m.floatSel != index {
			m.floatSel = index
			return nil
		}
		m.summonFloating(items[index])
		return nil
	}
	if strings.HasPrefix(node, "log:") && m.overlay == overlayLog {
		// Clicking a log row selects it; clicking elsewhere in the overlay does
		// not dismiss it.
		index := atoiNode(node, "log:")
		if index >= 0 && index < len(m.logLines) {
			m.logSel = index
		}
		return nil
	}
	if node == "picker-tags" {
		m.openPickerTags()
		return nil
	}
	if strings.HasPrefix(node, "f:") || strings.HasPrefix(node, "fs:") {
		// Footer action hit nodes carry the legacy invocation id; route each
		// to the same handler its keyboard binding uses (the legacy footer
		// actions were clickable through their Invocation).
		return m.handleFooterNode(node)
	}
	if p := m.paneByID(node); p != nil {
		for _, f := range m.floatings {
			if f.pane == p {
				if f.collapsed {
					return nil
				}
				m.raiseFloating(f)
				m.mode = modeLive
				m.activeFloat = f.id
				return nil
			}
		}
		if m.copyActive() && m.focusContentPane() == p {
			st := m.copyFor(p)
			m.placeCopyCursorAtMouse(p, st, x, y)
			m.markCopyAtCursor(st)
			m.dragging = "copy:" + p.id
			return nil
		}
		m.activeFloat = ""
		m.mode = modeLive
		m.focusPaneObject(p)
		return nil
	}
	switch {
	case strings.HasPrefix(node, "hdr:tabclose:"):
		return m.closeTab(atoiNode(node, "hdr:tabclose:"))
	case strings.HasPrefix(node, "hdr:tab:"):
		index := atoiNode(node, "hdr:tab:")
		if index >= 0 && index < len(m.ws().tabs) {
			m.ws().active = index
			m.syncActiveFloat()
			m.mode = modeLive
			m.markWorkbenchDirty()
		}
	case node == "hdr:create":
		m.newTab()
	case node == "hdr:workspace":
		// The workspace name in the header opens the workbench tree, matching
		// the legacy header click (the old shell opened the workbench
		// navigator, not Help). Same destination as the footer TREE token.
		m.mode = modeLive
		m.openWorkbenchTree()
	case strings.HasPrefix(node, "pane:") || strings.HasPrefix(node, "float:"):
		return m.handleChromeClick(node)
	}
	return nil
}

// overlayOwnsNode reports whether node belongs to the currently open modal
// overlay. Each prefix is the ownership set of that dialog's interactive runs:
//
//	picker            picker:N, picker:tab:N, picker-tag:N,
//	                  picker-status:N, picker-tags
//	prompt            prompt:N, prompt-field:N, prompt-suggestion:N
//	workbench-tree    tree:N
//	log               log:N
//	connections       connection:N
//
// help and clipboard expose no hit nodes, so nothing is accepted there.
func (m *model) dismissOverlay() app.Cmd {
	if m.overlay == overlayPicker && m.pickerEndpointsOpen {
		m.pickerEndpointsOpen = false
		return nil
	}
	if m.overlay == overlayPicker && m.pickerTagsOpen {
		m.pickerTagsOpen = false
		return nil
	}
	if m.overlay == overlayPrompt && (m.promptKind == "clipboard.new" || m.promptKind == "clipboard.edit") {
		m.overlay = overlayClipboard
		m.prompt = ""
		m.promptCursor = 0
		m.promptKind = "command"
		return nil
	}
	m.overlay = ""
	m.mode = modeLive
	m.promptTargetKind = ""
	m.helpScroll = 0
	return nil
}

func (m *model) pasteClipboardSelection() app.Cmd {
	if len(m.clipboard) == 0 {
		return nil
	}
	idx := clampInt(m.clipSel, 0, len(m.clipboard)-1)
	m.overlay = ""
	m.mode = modeLive
	p := m.focusContentPane()
	if p == nil || p.sourceID == "" {
		m.notice("clipboard: no focused terminal")
		return nil
	}
	params := m.clipboardPasteParams(p)
	if len(m.clipboardIDs) > idx && m.clipboardIDs[idx] != "" {
		params.ClipboardId = m.clipboardIDs[idx]
	}
	return m.emit("clipboard.paste", params, opMsg{op: "paste"})
}

func (m *model) overlayOwnsNode(node string) bool {
	if node == "" {
		return false
	}
	if node == "overlay:backdrop" || node == "overlay:frame" || node == "overlay:esc" {
		return true
	}
	switch m.overlay {
	case overlayPicker:
		return strings.HasPrefix(node, "picker")
	case overlayPrompt:
		return strings.HasPrefix(node, "prompt")
	case overlayWorkbenchTree:
		return strings.HasPrefix(node, "tree:")
	case overlayLog:
		return strings.HasPrefix(node, "log:")
	case overlayConnections:
		return strings.HasPrefix(node, "connection:")
	case overlayClipboard:
		return strings.HasPrefix(node, "clip:")
	case overlayHelp:
		return strings.HasPrefix(node, "help:")
	case overlayFloatOverview:
		return strings.HasPrefix(node, "float-ov:")
	case overlayTerminalPool:
		return strings.HasPrefix(node, "pool:")
	}
	return false
}

// handleFooterNode routes a footer action hit node ("f:..." mode token or
// "fs:..." scene action) to the same handler as its keyboard binding. The
// legacy footer actions were clickable through their Invocation, so each node
// maps 1:1 to the key the footer advertises. Merged group tokens (resize
// ALIGN/CENTER/PAN) cannot be represented by one click: their nodes are hints
// (not clickable), see footerNodes. They are handled here defensively as a
// single canonical action so a stray hit still does something predictable.
func (m *model) handleFooterNode(node string) app.Cmd {
	switch node {
	// live scene: the global mode chords.
	case "f:ctrl-p":
		m.mode = modePane
	case "f:ctrl-r":
		m.mode = modeResize
	case "f:ctrl-o":
		m.mode = modeFloating
		m.openFloatMenu()
	case "f:ctrl-t":
		m.mode = modeTab
	case "f:ctrl-w":
		m.mode = modeWorkspace
	case "f:ctrl-f":
		m.openPicker()
	case "f:ctrl-g":
		m.mode = modeSystem
	case "f:ctrl-shift-c":
		return m.enterCopy()
	case "f:ctrl-shift-h":
		return m.openClipboardHistory()
	case "f:ctrl-shift-v":
		return m.pasteSystem()

	// pane scene.
	case "fs:pane:close":
		m.mode = modeLive
		if af := m.activeFloating(); af != nil {
			return m.closeFloating(af)
		}
		p := m.focusPane()
		_, t := m.tabOfPane(p)
		m.closePane(t, p)
	case "fs:pane:detach":
		if p := m.focusContentPane(); p != nil && p.sourceID != "" {
			return m.emit("terminal.detach", m.clipboardPasteParams(p), opMsg{op: "detach", ref: p.id})
		}
		m.notice("detach: no terminal")
	case "fs:pane:reconnect":
		if p := m.focusContentPane(); p != nil {
			sourceID := p.sourceID
			if sourceID == "" {
				sourceID = p.detachedSourceID
			}
			if sourceID != "" {
				return m.emit("terminal.reconnect", m.terminalParamsForSource(sourceID), opMsg{op: "reconnect", ref: p.id, source: sourceID})
			}
		}
		m.notice("reconnect: no terminal")
	case "fs:pane:zoom":
		if af := m.activeFloating(); af != nil {
			m.maximizeFloating(af)
		} else {
			m.toggleZoom(m.focusPane())
		}
		m.mode = modeLive
	case "fs:pane:split-h":
		return m.splitPane("row")
	case "fs:pane:split-v":
		return m.splitPane("col")
	case "fs:pane:focus":
		m.focusPaneDelta(1)
	case "fs:pane:kill-close":
		m.mode = modeLive
		if af := m.activeFloating(); af != nil {
			return chain(m.killPane(af.pane), m.closeFloating(af))
		}
		p := m.focusPane()
		_, t := m.tabOfPane(p)
		return m.killClosePane(t, p)

	// resize scene.
	case "fs:resize:left":
		m.resizeFocused(-2, false)
	case "fs:resize:right":
		m.resizeFocused(2, false)
	case "fs:resize:up":
		m.resizeFocused(-2, true)
	case "fs:resize:down":
		m.resizeFocused(2, true)
	case "fs:resize:lock":
		if p := m.focusPane(); p != nil {
			p.locked = !p.locked
		}
	case "fs:resize:layout":
		m.toggleLayout(m.activeTab())
	case "fs:resize:reset":
		m.resetFocusedContentLayout()
		m.resetTabSplits(m.activeTab())
	case "fs:resize:balance":
		m.resetTabSplits(m.activeTab())
	// Merged ALIGN/CENTER/PAN groups each advertise several keys; a click
	// applies the first key of the group (matching the legend/id).
	case "fs:resize:align":
		m.applyContentLayoutAction("align-left")
	case "fs:resize:center":
		m.applyContentLayoutAction("center")
	case "fs:resize:pan":
		m.applyContentLayoutAction("pan-left")

	// tab scene.
	case "fs:tab:new":
		m.newTab()
		m.mode = modeLive
	case "fs:tab:next":
		m.tabStep(1)
	case "fs:tab:prev":
		m.tabStep(-1)
	case "fs:tab:rename":
		if t := m.activeTab(); t != nil {
			m.openRename("tab", t.id, t.title)
		}
	case "fs:tab:close":
		m.mode = modeLive
		return m.closeTab(m.ws().active)

	// workspace scene.
	case "fs:ws:new":
		m.createWorkspace()
		m.mode = modeLive
	case "fs:ws:next":
		m.spaceStep(1)
	case "fs:ws:prev":
		m.spaceStep(-1)
	case "fs:ws:rename":
		m.openRename("workspace", m.ws().name, m.ws().name)
	case "fs:ws:delete":
		m.mode = modeLive
		return m.deleteWorkspace(m.space)
	case "fs:ws:tree":
		m.mode = modeLive
		m.openWorkbenchTree()

	// system scene.
	case "fs:sys:terminals":
		m.mode = modeLive
		m.openTerminalPool()
	case "fs:sys:connections":
		m.mode = modeLive
		return m.openConnections()
	case "fs:sys:tree":
		m.mode = modeLive
		m.openWorkbenchTree()
	case "fs:sys:prompt":
		m.mode = modeLive
		m.openPrompt()
	case "fs:sys:header":
		m.headerVisible = !m.headerVisible
		m.markWorkbenchDirty()
	case "fs:sys:footer":
		m.footerVisible = !m.footerVisible
		m.markWorkbenchDirty()
	case "fs:sys:logs":
		m.mode = modeLive
		m.openLog()
	case "fs:sys:help":
		m.mode = modeLive
		m.overlay = overlayHelp
	case "fs:sys:quit":
		return m.quitCmd()

	// floating scene.
	case "fs:float:new":
		return m.newFloating()
	case "fs:float:show":
		return m.showHiddenFloats()
	case "fs:float:overview":
		m.openFloatOverview()
	case "fs:float:pick":
		m.openPicker()
	case "fs:float:close":
		if f := m.activeFloating(); f != nil {
			return m.closeFloating(f)
		}
	case "fs:float:collapse":
		if f := m.activeFloating(); f != nil {
			m.toggleFloatingCollapse(f)
		}

	// copy scene.
	case "fs:copy:older":
		if p := m.focusContentPane(); p != nil {
			if st := m.copyFor(p); st != nil {
				return m.moveCopyCursorRows(p, st, -m.copyPage(st))
			}
		}
	case "fs:copy:newer":
		if p := m.focusContentPane(); p != nil {
			if st := m.copyFor(p); st != nil {
				return m.moveCopyCursorRows(p, st, m.copyPage(st))
			}
		}
	case "fs:copy:mark":
		if p := m.focusContentPane(); p != nil {
			if st := m.copyFor(p); st != nil {
				if st.marked {
					st.marked = false
					m.clearCopyDragScroll()
				} else {
					st.marked = true
					st.markRow, st.markCol = st.cursorRow, st.cursorCol
				}
			}
		}
	case "fs:copy:copy":
		if p := m.focusContentPane(); p != nil {
			if st := m.copyFor(p); st != nil && st.marked {
				return m.copySelection(p, st, false)
			}
			m.notice("nothing to copy: select text before copying")
		}
	case "fs:copy:search":
		if p := m.focusContentPane(); p != nil {
			if st := m.copyFor(p); st != nil {
				st.searchCol = len([]rune(st.query))
				st.searching = true
				st.searchDirty = false
			}
		}
	case "fs:copy:oldest":
		if p := m.focusContentPane(); p != nil {
			if st := m.copyFor(p); st != nil {
				return m.moveCopyCursorRows(p, st, -1<<20)
			}
		}
	case "fs:copy:exit":
		if p := m.focusContentPane(); p != nil {
			return m.endCopy(p)
		}
	}
	return nil
}

// tabStep moves the active tab by delta (the footer NEXT/PREV tokens).
func (m *model) tabStep(delta int) {
	ws := m.ws()
	if len(ws.tabs) == 0 {
		return
	}
	ws.active = (ws.active + delta + len(ws.tabs)) % len(ws.tabs)
	m.syncActiveFloat()
	m.markWorkbenchDirty()
}

// spaceStep moves the active workspace by delta (the footer NEXT/PREV tokens).
func (m *model) spaceStep(delta int) {
	if len(m.spaces) == 0 {
		return
	}
	m.space = (m.space + delta + len(m.spaces)) % len(m.spaces)
	m.syncActiveFloat()
	m.markWorkbenchDirty()
}

func (m *model) handleChromeClick(node string) app.Cmd {
	parts := strings.Split(node, ":")
	if len(parts) < 3 {
		return nil
	}
	switch parts[0] {
	case "pane":
		p := m.paneByID(parts[1])
		if p == nil {
			return nil
		}
		// Every pane chrome click selects the pane first. Empty panels have no
		// terminal focus box, so without this the action would run while the
		// previous panel kept the accent border.
		m.activeFloat = ""
		m.focusPaneObject(p)
		action := strings.Join(parts[2:], ":")
		switch action {
		case "focus":
			return nil
		case "empty-attach":
			return m.activateEmptyPaneAction(p, "empty-attach")
		case "empty-create":
			return m.activateEmptyPaneAction(p, "empty-create")
		case "empty-manager":
			return m.activateEmptyPaneAction(p, "empty-manager")
		case "close":
			_, t := m.tabOfPane(p)
			m.closePane(t, p)
			return nil
		case "split-v":
			return m.splitPaneFor("row", p)
		case "split-h":
			return m.splitPaneFor("col", p)
		case "zoom":
			m.toggleZoom(p)
			return nil
		case "lock":
			p.locked = !p.locked
			return nil
		case "take-owner":
			return m.takeOwner(p)
		case "restart":
			return m.restartPane(p)
		case "reconnect":
			sourceID := p.sourceID
			if sourceID == "" {
				sourceID = p.detachedSourceID
			}
			if sourceID != "" {
				return m.emit("terminal.reconnect", m.terminalParamsForSource(sourceID), opMsg{op: "reconnect", ref: p.id, source: sourceID})
			}
			m.notice("reconnect: no terminal")
		}
	case "float":
		f := m.floatingByID(parts[1])
		if f == nil {
			return nil
		}
		action := parts[2]
		m.raiseFloating(f)
		switch action {
		case "lock":
			f.pane.locked = !f.pane.locked
		case "close":
			return m.closeFloating(f)
		case "collapse":
			m.toggleFloatingCollapse(f)
		case "center":
			m.centerFloating(f)
		case "zoom":
			m.maximizeFloating(f)
		case "take-owner":
			return m.takeOwner(f.pane)
		case "restart":
			return m.restartPane(f.pane)
		case "reconnect":
			sourceID := f.pane.sourceID
			if sourceID == "" {
				sourceID = f.pane.detachedSourceID
			}
			if sourceID != "" {
				return m.emit("terminal.reconnect", m.terminalParamsForSource(sourceID), opMsg{op: "reconnect", ref: f.pane.id, source: sourceID})
			}
			m.notice("reconnect: no terminal")
		case "empty-attach":
			m.activeFloat = f.id
			m.openPicker()
		}
	}
	return nil
}

func (m *model) onWheel(ev *pb.WheelEvent) app.Cmd {
	node := ev.GetNode()
	delta := int(ev.GetDelta())
	if m.overlay != "" {
		// Route wheel events to the active overlay instead of leaking through
		// to terminal panes behind the modal. Positive delta scrolls up.
		step := 1
		if delta > 0 {
			step = -1
		} else if delta == 0 {
			return nil
		}
		switch m.overlay {
		case overlayPicker:
			if m.pickerEndpointsOpen {
				items := m.filteredPickerEndpoints()
				m.pickerEndpointSel = clampInt(m.pickerEndpointSel+step, 0, maxInt(0, len(items)-1))
			} else if m.pickerTagsOpen {
				opts := m.pickerTagOptions()
				m.pickerTagSel = clampInt(m.pickerTagSel+step, 0, maxInt(0, len(opts)-1))
			} else {
				rows := m.pickerRows()
				m.picker = clampInt(m.picker+step, 0, maxInt(0, len(rows)-1))
			}
		case overlayTerminalPool:
			items := m.poolTerminals()
			m.poolSel = clampInt(m.poolSel+step, 0, maxInt(0, len(items)-1))
		case overlayHelp:
			maxVis := maxInt(1, m.bodyRect().h-4)
			maxScroll := maxInt(0, len(helpLines)-maxVis)
			m.helpScroll = clampInt(m.helpScroll+step, 0, maxScroll)
		case overlayClipboard:
			indices := m.clipboardFilteredIndices()
			m.clipSel = clampInt(m.clipSel+step, 0, maxInt(0, len(indices)-1))
		case overlayConnections:
			m.connSel = clampInt(m.connSel+step, 0, maxInt(0, len(m.connections)-1))
		case overlayWorkbenchTree:
			rows := m.treeRows()
			m.treeSel = clampInt(m.treeSel+step, 0, maxInt(0, len(rows)-1))
		case overlayLog:
			m.logSel = clampInt(m.logSel+step, 0, maxInt(0, len(m.logLines)-1))
		case overlayFloatOverview:
			items := m.tabFloatings()
			m.floatSel = clampInt(m.floatSel+step, 0, maxInt(0, len(items)-1))
		case overlayPrompt:
			if m.promptKind == "command" || m.promptKind == "" {
				matches := m.promptMatches()
				m.promptSel = clampInt(m.promptSel+step, 0, maxInt(0, len(matches)-1))
			}
		}
		return nil
	}
	p := m.paneByID(node)
	if p == nil {
		return nil
	}
	// Wheel = interact with the pane under the cursor: activate it first (the
	// active view owns copy input), then apply the old wheel rules. A floating
	// pane is not part of a tab, so focusPaneObject would bail; raise the
	// window and make it the active float instead.
	floating := false
	for _, f := range m.floatings {
		if f.pane != p {
			continue
		}
		if f.collapsed {
			return nil
		}
		m.raiseFloating(f)
		m.mode = modeLive
		m.activeFloat = f.id
		floating = true
		break
	}
	if !floating {
		m.activeFloat = ""
		if m.focusPane() != p {
			m.focusPaneObject(p)
		}
		if !m.paneInActiveTab(p) {
			// Not focusable (should not happen for a known pane): never create a
			// copy session for a pane the user cannot see.
			return nil
		}
	}
	src := m.paneSource(p)
	if src != nil && src.GetTerminalId() != "" {
		st := m.copyFor(p)
		if st == nil {
			if delta < 0 {
				return nil
			}
			st = &copyState{offset: 0}
			m.copyPanes[p.id] = st
			m.prepareCopyViewport(p, st)
			// The window is in flight; remember the wheel movement so the
			// cursor/selection follow once it arrives.
			st.pendingRows = -delta
			return m.fetchCopyWindow(p, st)
		}
		return m.moveCopyCursorRows(p, st, -delta)
	}
	p.scroll = clampInt(p.scroll-delta, 0, len(p.lines))
	return nil
}

// paneInActiveTab reports whether p belongs to the active tab.
func (m *model) paneInActiveTab(p *pane) bool {
	t := m.activeTab()
	if t == nil || p == nil {
		return false
	}
	for _, candidate := range t.panes {
		if candidate == p {
			return true
		}
	}
	return false
}

func (m *model) dragMove(x, y int) {
	if m.overlay != "" {
		// A modal owns the pointer: never let a drag move a divider or float
		// below it.
		return
	}
	if strings.HasPrefix(m.dragging, "divider:") {
		m.dragResize(x, y)
		return
	}
	if strings.HasPrefix(m.dragging, "float-resize:") {
		f := m.floatingByID(strings.TrimPrefix(m.dragging, "float-resize:"))
		if f == nil {
			return
		}
		f.w = clampInt(m.dragStartW+(x-m.dragLastX), 8, maxInt(8, m.cols-2))
		f.h = clampInt(m.dragStartH+(y-m.dragLastY), 3, maxInt(3, m.rows-2))
		f.x = clampInt(f.x, 0, maxInt(0, m.cols-f.w))
		f.y = clampInt(f.y, 1, maxInt(1, m.rows-1-f.h))
		m.raiseFloating(f)
		return
	}
	for _, sf := range Solve(m).Floats {
		f := sf.Floating
		if f == nil || f.id != m.dragging {
			continue
		}
		dx := x - m.dragLastX
		dy := y - m.dragLastY
		f.x = clampInt(sf.FrameRect.x+dx, 0, maxInt(0, m.cols-sf.FrameRect.w))
		f.y = clampInt(sf.FrameRect.y+dy, 1, maxInt(1, m.rows-1-sf.FrameRect.h))
		m.dragLastX, m.dragLastY = x, y
		return
	}
}

// dragResize writes the dragged boundary back into exactly one Split ratio.
// Event x/y are 1-based SGR cells; the pointer cell is x-1/y-1. The grab
// offset recorded on press keeps the divider under the same pointer cell
// instead of snapping it to the event coordinate.
func (m *model) dragResize(x, y int) {
	seq, ok := dividerNodeSeq(m.dragging)
	if !ok {
		return
	}
	var divider SolvedDivider
	found := false
	for _, candidate := range Solve(m).Dividers {
		if candidate.Split != nil && candidate.Split.seq == seq {
			divider, found = candidate, true
			break
		}
	}
	if !found || divider.Split == nil {
		return
	}
	sp := divider.Split
	// The divider drag writes an absolute first-extent ratio; clear the
	// additive bias so the ratio is authoritative.
	sp.bias = 0
	if divider.Orient == "row" {
		avail := maxInt(2, divider.Rect.w)
		first := clampInt((x-1)-m.dragOffset-divider.Rect.x, 1, avail-1)
		sp.ratio = float64(first) / float64(avail)
	} else {
		avail := maxInt(2, divider.Rect.h)
		first := clampInt((y-1)-m.dragOffset-divider.Rect.y, 1, avail-1)
		sp.ratio = float64(first) / float64(avail)
	}
	m.markWorkbenchDirty()
}
