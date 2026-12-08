package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/anytty/anytty/clients/tui/sdk"
	"github.com/anytty/anytty/clients/tui/sdk/app"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// -------------------------------------------------------------- claims

// claim is the routing declaration: live mode with a focused terminal claims
// only the global chords so typing reaches the PTY; every modal scene (and
// every overlay) claims every key, exactly the old UI's modal input model.
func (m *model) claim() sdk.Keys {
	if m.overlay != "" || m.mode != modeLive || m.copyActive() {
		return sdk.Keys{All: true}
	}
	if m.shortcutLocked {
		// Keep the system chord available as the unlock path. Ctrl-Q remains
		// host-reserved by the protocol; other shortcuts fall through to PTY.
		return sdk.Keys{Claim: []string{"ctrl-g"}}
	}
	base := []string{
		"ctrl-p", "ctrl-r", "ctrl-o", "ctrl-t", "ctrl-w", "ctrl-f",
		"ctrl-shift-c", "ctrl-shift-h", "ctrl-shift-v", "ctrl-g",
		// Legacy global copy.enter also binds Ctrl-V and PageUp.
		"ctrl-v", "page-up",
	}
	for n := 1; n <= 5; n++ {
		base = append(base, fmt.Sprintf("ctrl-alt-%d", n))
	}
	return sdk.Keys{Claim: base}
}

// ------------------------------------------------------------------- input

// ------------------------------------------------------------------- input

func (m *model) onKey(key, char string) app.Cmd {
	if m.overlay != "" {
		return m.handleOverlayKey(key, char)
	}
	if m.mode == modeLive && m.copyActive() {
		return m.handleCopyKey(key, char)
	}
	// A focused empty panel owns Up/Down/Enter for its CTA list in live/pane
	// scenes (main's EmptyPaneCTA keyboard selection); resize/floating/tab/ws/
	// system scenes keep Up/Down/Enter for their own navigation.
	if (m.mode == modeLive || m.mode == modePane) && m.focusedEmptyPane() != nil {
		p := m.focusedEmptyPane()
		switch key {
		case "up":
			m.moveEmptyPaneSelection(-1)
			return nil
		case "down":
			m.moveEmptyPaneSelection(1)
			return nil
		case "enter":
			return m.runEmptyPaneSelection(p)
		}
	}
	switch m.mode {
	case modePane:
		return m.handlePaneKey(key)
	case modeResize:
		return m.handleResizeKey(key)
	case modeTab:
		return m.handleTabKey(key)
	case modeWorkspace:
		return m.handleWorkspaceKey(key)
	case modeSystem:
		return m.handleSystemKey(key)
	case modeFloating:
		return m.handleFloatingKey(key)
	}
	return m.handleLiveKey(key)
}

func (m *model) enterStickyMode(mode, prefixKey string) app.Cmd {
	now := time.Now()
	m.mode = mode
	m.modeEnteredAt = now
	m.lastPrefixKey = prefixKey
	m.lastPrefixAt = now
	if m.host && m.stickyTimeout > 0 && !m.modeTickArmed {
		m.modeTickArmed = true
		return app.Tick(m.stickyTimeout)
	}
	return nil
}

func (m *model) touchStickyMode() {
	if m.mode != modeLive {
		m.modeEnteredAt = time.Now()
	}
}

func (m *model) applyStickyModeTimeout() app.Cmd {
	if !m.modeTickArmed {
		return nil
	}
	m.modeTickArmed = false
	if m.mode == modeLive || m.overlay != "" || m.stickyTimeout <= 0 {
		return nil
	}
	elapsed := time.Since(m.modeEnteredAt)
	if elapsed >= m.stickyTimeout {
		m.mode = modeLive
		return nil
	}
	m.modeTickArmed = true
	return app.Tick(m.stickyTimeout - elapsed)
}

func (m *model) forwardPrefixKey(key string) app.Cmd {
	if m.client == nil || m.currentKeyEventID == "" {
		return nil
	}
	p := m.focusContentPane()
	if p == nil || p.sourceID == "" {
		return nil
	}
	return m.emit("input.forward", &pb.MethodParams{
		EventId: m.currentKeyEventID,
		Source:  p.sourceID,
	}, opMsg{op: "forward"})
}

// handleModePrefixKey implements legacy double-tap prefix passthrough (e.g.
// Ctrl-P Ctrl-P forwards Ctrl-P to the PTY) and direct mode-to-mode switching
// between sticky scenes without pressing Esc first.
func (m *model) handleModePrefixKey(currentPrefix, key string) (bool, app.Cmd) {
	if key == currentPrefix {
		m.mode = modeLive
		if m.passthroughWindow > 0 && m.lastPrefixKey == key && !m.lastPrefixAt.IsZero() && time.Since(m.lastPrefixAt) <= m.passthroughWindow {
			m.lastPrefixKey = ""
			return true, m.forwardPrefixKey(key)
		}
		m.lastPrefixKey = ""
		return true, nil
	}
	switch key {
	case "ctrl-p", "ctrl-r", "ctrl-o", "ctrl-t", "ctrl-w", "ctrl-f", "ctrl-g",
		"ctrl-shift-c", "ctrl-shift-h", "ctrl-shift-v", "ctrl-q":
		m.mode = modeLive
		return true, m.handleLiveKey(key)
	}
	return false, nil
}

func (m *model) handleLiveKey(key string) app.Cmd {
	switch key {
	case "ctrl-p":
		return m.enterStickyMode(modePane, "ctrl-p")
	case "ctrl-r":
		return m.enterStickyMode(modeResize, "ctrl-r")
	case "ctrl-o":
		cmd := m.enterStickyMode(modeFloating, "ctrl-o")
		m.openFloatMenu()
		return cmd
	case "ctrl-t":
		return m.enterStickyMode(modeTab, "ctrl-t")
	case "ctrl-w":
		return m.enterStickyMode(modeWorkspace, "ctrl-w")
	case "ctrl-f":
		m.lastPrefixKey = "ctrl-f"
		m.lastPrefixAt = time.Now()
		m.openPicker()
	case "ctrl-g":
		return m.enterStickyMode(modeSystem, "ctrl-g")
	case "ctrl-shift-c", "ctrl-v", "page-up":
		// Legacy global copy.enter binds Ctrl-V and PageUp too.
		if p := m.focusContentPane(); p != nil {
			if st := m.copyFor(p); st != nil {
				return m.resetCopyToLatest(p, st)
			}
		}
		return m.enterCopy()
	case "ctrl-shift-h":
		return m.openClipboardHistory()
	case "ctrl-shift-v":
		return m.pasteSystem()
	case "ctrl-q":
		return m.quitCmd()
	case "esc":
		m.mode = modeLive
	default:
		if strings.HasPrefix(key, "ctrl-alt-") {
			digits := strings.TrimPrefix(key, "ctrl-alt-")
			if n, err := strconv.Atoi(digits); err == nil {
				index := n - 1
				if index >= 0 && index < len(m.ws().tabs) {
					m.ws().active = index
					m.syncActiveFloat()
					m.markWorkbenchDirty()
					m.mode = modeLive
				}
			}
		}
	}
	return nil
}

func (m *model) handlePaneKey(key string) app.Cmd {
	if handled, cmd := m.handleModePrefixKey("ctrl-p", key); handled {
		return cmd
	}
	t := m.activeTab()
	af := m.activeFloating()
	p := m.focusPane()
	target := m.focusContentPane()
	m.touchStickyMode()
	switch key {
	case "esc":
		m.mode = modeLive
	case "x", "w":
		// Legacy panel.close binds both x and w (also closes active float).
		m.mode = modeLive
		if af != nil {
			return m.closeFloating(af)
		}
		m.closePane(t, p)
	case "%", "ctrl-d":
		return m.splitPane("row")
	case "\"", "ctrl-e":
		return m.splitPane("col")
	case "q":
		m.mode = modeLive
		if af != nil {
			return chain(m.killPane(af.pane), m.closeFloating(af))
		}
		return m.killClosePane(t, p)
	case "k":
		return m.killPane(target)
	case "X":
		// Legacy panel.kill.
		m.mode = modeLive
		return m.killPane(target)
	case "R":
		// Legacy panel.restart.
		return m.restartPane(target)
	case "t":
		return m.restartPane(target)
	case "a":
		return m.takeOwner(target)
	case "s":
		if target != nil {
			target.locked = !target.locked
			m.markWorkbenchDirty()
		}
	case "z":
		if af != nil {
			m.maximizeFloating(af)
		} else {
			m.toggleZoom(p)
		}
	case "b":
		m.resetTabSplits(t)
	case "c", "p":
		m.notice("presentation: card (default)")
	case "d":
		if target != nil && target.sourceID != "" {
			return m.emit("terminal.detach", m.clipboardPasteParams(target), opMsg{op: "detach", ref: target.id})
		}
		m.notice("detach: no terminal")
	case "r":
		if target != nil {
			sourceID := target.sourceID
			if sourceID == "" {
				sourceID = target.detachedSourceID
			}
			if sourceID != "" {
				return m.emit("terminal.reconnect", m.terminalParamsForSource(sourceID), opMsg{op: "reconnect", ref: target.id, source: sourceID})
			}
		}
		m.notice("reconnect: no terminal")
	case "h", "left", "up", "N":
		m.focusPaneDelta(-1)
	case "l", "right", "down", "j", "n":
		m.focusPaneDelta(1)
	case ":":
		m.mode = modeLive
		m.openPrompt()
	case "?":
		m.mode = modeLive
		m.overlay = overlayHelp
	default:
		if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= 9 {
			index := n - 1
			if index < len(m.ws().tabs) {
				m.ws().active = index
				m.syncActiveFloat()
				m.markWorkbenchDirty()
				m.mode = modeLive
			}
		}
	}
	return nil
}

func (m *model) handleResizeKey(key string) app.Cmd {
	if handled, cmd := m.handleModePrefixKey("ctrl-r", key); handled {
		return cmd
	}
	t := m.activeTab()
	af := m.activeFloating()
	p := m.focusContentPane()
	m.touchStickyMode()
	switch key {
	case "esc":
		m.mode = modeLive
	case "?":
		// Discoverability affordance: the resize scene owns most of the new
		// keys (align/center/pan), but the full list lives in the `?` help
		// overlay (the footer hint bar is a curated subset pinned to the
		// reference). The legacy bound `?` only in the system scene; opening it
		// straight from resize keeps the just-pressed keys discoverable.
		m.mode = modeLive
		m.overlay = overlayHelp
	case ":":
		m.mode = modeLive
		m.openPrompt()
	case "h", "left":
		if af != nil {
			m.resizeFloating(af, -2, 0)
		} else {
			m.resizeFocused(-2, false)
		}
	case "l", "right":
		if af != nil {
			m.resizeFloating(af, 2, 0)
		} else {
			m.resizeFocused(2, false)
		}
	case "k", "up":
		if af != nil {
			m.resizeFloating(af, 0, -2)
		} else {
			m.resizeFocused(-2, true)
		}
	case "j", "down":
		if af != nil {
			m.resizeFloating(af, 0, 2)
		} else {
			m.resizeFocused(2, true)
		}
	case "r":
		// Legacy resize.layout_reset resets the view-local CONTENT layout. The
		// replica also keeps its split-balance on `r` (pinned by the existing
		// resize test), so `r` resets both: the content framing and the split
		// hints. `=`/`b` remain the pure split balance (panel.balance).
		m.resetFocusedContentLayout()
		if af != nil {
			m.fitFloating(af)
		} else {
			m.resetTabSplits(t)
		}
	case "s":
		if p != nil {
			p.locked = !p.locked
			m.markWorkbenchDirty()
		}
	case "=", "b":
		if af != nil {
			m.fitFloating(af)
		} else {
			m.resetTabSplits(t)
		}
	case "a":
		// Legacy panel.take_owner (resize scene also binds `a`).
		return m.takeOwner(p)
	case "space":
		// DELIBERATE DEVIATION: the legacy resize.layout_toggle cycles the
		// view-local content layout mode (auto -> fit -> center). This replica
		// pinned `space` to the SPLIT orientation toggle in its existing tests
		// (TestResizeModeChangesNearestSplit, TestLayoutToggleOnlyFocusedSplit),
		// so `space` keeps that meaning and the legacy content mode cycle moves
		// to `M` (contentLayoutToggleFocused). See README §2/§4.
		m.toggleLayout(t)
	case "M":
		// Replica-only escape hatch for the legacy resize.layout_toggle content
		// mode cycle (auto -> fit -> center -> auto); `space` is taken by the
		// split orientation toggle. See README §2/§4.
		m.contentLayoutToggleFocused()
	case "H":
		// Legacy resize.left_large (bias delta 6).
		if af != nil {
			m.resizeFloating(af, -6, 0)
		} else {
			m.resizeFocused(-6, false)
		}
	case "L":
		if af != nil {
			m.resizeFloating(af, 6, 0)
		} else {
			m.resizeFocused(6, false)
		}
	case "K":
		if af != nil {
			m.resizeFloating(af, 0, -6)
		} else {
			m.resizeFocused(-6, true)
		}
	case "J":
		if af != nil {
			m.resizeFloating(af, 0, 6)
		} else {
			m.resizeFocused(6, true)
		}
	case "m":
		// Legacy resize.center: content center on BOTH axes. It must NOT move
		// the split ratio (TestResizeCenterAndLarge keeps ratio 0.5); the legacy
		// content `center` sets mode=center + align center/center.
		m.applyContentLayoutAction("center")
	case "0":
		m.applyContentLayoutAction("align-left")
	case "$":
		m.applyContentLayoutAction("align-right")
	case "^":
		m.applyContentLayoutAction("align-top")
	case "B":
		m.applyContentLayoutAction("align-bottom")
	case "|", "x":
		// `|` is the defaults.go center_x; `x` is the recommended yaml alias.
		m.applyContentLayoutAction("center-x")
	case "_", "y":
		// `_` is the defaults.go center_y; `y` is the recommended yaml alias.
		m.applyContentLayoutAction("center-y")
	case "A":
		m.applyContentLayoutAction("pan-left")
	case "D":
		m.applyContentLayoutAction("pan-right")
	case "W":
		m.applyContentLayoutAction("pan-up")
	case "S":
		m.applyContentLayoutAction("pan-down")
	case "shift-left":
		m.applyContentLayoutAction("pan-left")
	case "shift-right":
		m.applyContentLayoutAction("pan-right")
	case "shift-up":
		m.applyContentLayoutAction("pan-up")
	case "shift-down":
		m.applyContentLayoutAction("pan-down")
	}
	// NOTE: the recommended yaml also names Ctrl+arrows and Alt+H/J/K/L as pan
	// aliases, but runtime/keys.Name folds those modifiers: Ctrl+arrow becomes
	// "left/right/up/down" and Alt+letter becomes the bare letter "h/j/k/l",
	// indistinguishably from the plain split-resize keys already handled above.
	// Dead "ctrl-*"/"alt-h/j/k/l" cases were therefore removed so the footer and
	// `?` help never imply more pan bindings than A/S/W/D and shift+arrows.
	return nil
}

// applyContentLayoutAction applies one legacy terminal.layout command to the
// focused pane's view-local content layout and logs the resulting state
// (app.terminalViewLayoutToast). It is the resize-scene port of
// state.TerminalViewLayout.Apply: align forces mode=auto, center sets
// mode=center and zeroes the pan, and pan accumulates the exact legacy deltas.
func (m *model) applyContentLayoutAction(action string) {
	p := m.focusContentPane()
	if p == nil {
		m.notice("terminal.layout: no active view")
		return
	}
	switch action {
	case "toggle-layout":
		p.layout = p.layout.withModeToggle()
	case "pan-left":
		p.layout = p.layout.withPan(-2, 0)
	case "pan-right":
		p.layout = p.layout.withPan(2, 0)
	case "pan-up":
		p.layout = p.layout.withPan(0, -1)
	case "pan-down":
		p.layout = p.layout.withPan(0, 1)
	case "align-left":
		p.layout = p.layout.withAlign(alignStart, "")
	case "align-right":
		p.layout = p.layout.withAlign(alignEnd, "")
	case "align-top":
		p.layout = p.layout.withAlign("", alignStart)
	case "align-bottom":
		p.layout = p.layout.withAlign("", alignEnd)
	case "center":
		p.layout = p.layout.withCenter()
	case "center-x":
		p.layout = p.layout.withCenterX()
	case "center-y":
		p.layout = p.layout.withCenterY()
	case "reset":
		p.layout = p.layout.withReset()
	default:
		return
	}
	m.markWorkbenchDirty()
	m.notice(contentLayoutToast(p.locked, p.layout))
}

// contentLayoutToggleFocused cycles the focused pane's content layout mode
// (the legacy resize.layout_toggle; see the `space` deviation note).
func (m *model) contentLayoutToggleFocused() {
	m.applyContentLayoutAction("toggle-layout")
}

// resetFocusedContentLayout clears the focused pane's view-local content layout.
// It reuses the shared command path so the log reflects the reset state too.
func (m *model) resetFocusedContentLayout() {
	m.applyContentLayoutAction("reset")
}

func (m *model) handleTabKey(key string) app.Cmd {
	if handled, cmd := m.handleModePrefixKey("ctrl-t", key); handled {
		return cmd
	}
	ws := m.ws()
	m.touchStickyMode()
	switch key {
	case "esc":
		m.mode = modeLive
	case "c":
		m.newTab()
		m.mode = modeLive
	case "n", "l", "]":
		if len(ws.tabs) > 0 {
			ws.active = (ws.active + 1) % len(ws.tabs)
			m.syncActiveFloat()
			m.markWorkbenchDirty()
		}
	case "p", "h", "[":
		if len(ws.tabs) > 0 {
			ws.active = (ws.active - 1 + len(ws.tabs)) % len(ws.tabs)
			m.syncActiveFloat()
			m.markWorkbenchDirty()
		}
	case "x":
		return m.closeTab(ws.active)
	case "X":
		// Legacy tab.kill.
		return m.killTab(ws.active)
	case "k":
		return m.killTab(ws.active)
	case "r":
		m.openRename("tab", m.activeTab().id, m.activeTab().title)
	default:
		if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= 9 {
			index := n - 1
			if index < len(ws.tabs) {
				ws.active = index
				m.syncActiveFloat()
				m.mode = modeLive
				m.markWorkbenchDirty()
			}
		}
	}
	return nil
}

func (m *model) handleWorkspaceKey(key string) app.Cmd {
	if handled, cmd := m.handleModePrefixKey("ctrl-w", key); handled {
		return cmd
	}
	m.touchStickyMode()
	switch key {
	case "esc":
		m.mode = modeLive
	case "c":
		m.createWorkspace()
	case "n", "l", "]":
		m.space = (m.space + 1) % len(m.spaces)
		m.syncActiveFloat()
		m.markWorkbenchDirty()
	case "p", "h", "[":
		m.space = (m.space - 1 + len(m.spaces)) % len(m.spaces)
		m.syncActiveFloat()
		m.markWorkbenchDirty()
	case "x":
		return m.deleteWorkspace(m.space)
	case "r":
		m.openRename("workspace", m.ws().name, m.ws().name)
	case "t", "f", "s":
		// Legacy system.open_workbench_tree: the read-only navigator over
		// workspaces and their tabs (previously a bare toast).
		m.mode = modeLive
		m.openWorkbenchTree()
	}
	return nil
}

func (m *model) handleSystemKey(key string) app.Cmd {
	if handled, cmd := m.handleModePrefixKey("ctrl-g", key); handled {
		return cmd
	}
	m.touchStickyMode()
	switch key {
	case "esc":
		m.mode = modeLive
	case "q":
		return m.quitCmd()
	case "o", ":":
		m.mode = modeLive
		m.openPrompt()
	case "?":
		m.mode = modeLive
		m.overlay = overlayHelp
	case "h":
		m.headerVisible = !m.headerVisible
		m.markWorkbenchDirty()
	case "f":
		m.footerVisible = !m.footerVisible
		m.markWorkbenchDirty()
	case "c", "x", "T":
		// Legacy system.close_toast cleared the top-right toast card. That
		// card is retired and messages now accumulate in the log overlay, so
		// these keys are deliberately no-ops: nothing is drawn persistently.
	case "g":
		// Open the bounded message log (the on-demand replacement for the
		// suppressed top-right toast card).
		m.mode = modeLive
		m.openLog()
	case "p", "m", "t":
		m.mode = modeLive
		m.openPicker()
	case "w":
		m.mode = modeLive
		m.openWorkbenchTree()
	case "e":
		m.mode = modeLive
		// Legacy system.open_connections: list endpoints in an overlay so they
		// can be tested/reconnected, not just a toast count.
		return m.openConnections()
	case "l":
		m.shortcutLocked = !m.shortcutLocked
		m.mode = modeLive
		if m.shortcutLocked {
			m.notice("shortcut lock: on")
		} else {
			m.notice("shortcut lock: off")
		}
	case "a", "A":
		m.notice("plugins: not available in the v2 host")
	}
	return nil
}

func (m *model) handleFloatingKey(key string) app.Cmd {
	if handled, cmd := m.handleModePrefixKey("ctrl-o", key); handled {
		return cmd
	}
	if key == "esc" {
		m.mode = modeLive
		return nil
	}
	m.touchStickyMode()
	f := m.activeFloating()
	switch key {
	case "n":
		return m.newFloating()
	case "o":
		m.openFloatOverview()
		return nil
	case "x":
		if f != nil {
			return m.closeFloating(f)
		}
	case "z", "m":
		if f != nil {
			m.toggleFloatingCollapse(f)
		}
	case "c":
		if f != nil {
			m.centerFloating(f)
		}
	case "v":
		items := m.tabFloatings()
		allCollapsed := true
		for _, item := range items {
			if !item.collapsed {
				allCollapsed = false
			}
		}
		for _, item := range items {
			item.collapsed = !allCollapsed
		}
		m.markWorkbenchDirty()
	case "=":
		// v3 floating.fit: size to the terminal content, not maximize.
		if f != nil && !m.fitFloating(f) {
			m.notice("fit: no terminal")
		}
	case "s":
		m.toggleAutoFit(f)
	case "f":
		m.openPicker()
	case "a":
		// Legacy panel.take_owner. There may be no active floating (the mode
		// is reachable with zero windows), so never dereference a nil f: take
		// ownership of the focused pane instead, matching the sibling guards.
		if f != nil {
			return m.takeOwner(f.pane)
		}
		if p := m.focusContentPane(); p != nil {
			return m.takeOwner(p)
		}
		m.notice("resize owner: no focused terminal")
	case "h", "left":
		if f != nil {
			f.x = maxInt(0, f.x-2)
			m.raiseFloating(f)
		}
	case "l", "right":
		if f != nil {
			f.x = minInt(maxInt(0, m.cols-f.w), f.x+2)
			m.raiseFloating(f)
		}
	case "k", "up":
		if f != nil {
			f.y = maxInt(1, f.y-1)
			m.raiseFloating(f)
		}
	case "j", "down":
		if f != nil {
			f.y = minInt(maxInt(1, m.rows-1-f.h), f.y+1)
			m.raiseFloating(f)
		}
	case ",":
		m.resizeFloating(f, -4, 0)
	case ".":
		m.resizeFloating(f, 4, 0)
	case ";":
		m.resizeFloating(f, 0, -2)
	case "/":
		m.resizeFloating(f, 0, 2)
	case "H":
		// Legacy floating.narrow.
		m.resizeFloating(f, -4, 0)
	case "L":
		// Legacy floating.wide.
		m.resizeFloating(f, 4, 0)
	case "K":
		// Legacy floating.short.
		m.resizeFloating(f, 0, -2)
	case "J":
		// Legacy floating.tall.
		m.resizeFloating(f, 0, 2)
	default:
		if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= 9 {
			index := n - 1
			items := m.tabFloatings()
			if index >= 0 && index < len(items) {
				target := items[index]
				target.collapsed = false
				m.raiseFloating(target)
			}
		}
	}
	return nil
}

func (m *model) handleOverlayKey(key, char string) app.Cmd {
	switch m.overlay {
	case overlayPicker:
		if m.pickerTagsOpen {
			return m.handlePickerTagsKey(key, char)
		}
		rows := m.pickerRows()
		switch key {
		case "backspace":
			if m.pickerQuery != "" {
				r := []rune(m.pickerQuery)
				m.pickerQuery = string(r[:len(r)-1])
				m.picker = 0
			}
		case "delete":
			if m.pickerQuery != "" {
				r := []rune(m.pickerQuery)
				m.pickerQuery = string(r[:len(r)-1])
				m.picker = 0
			}
		case "/":
			m.pickerQuery = ""
		case "ctrl-t":
			m.openPickerTags()
		case "up":
			m.picker = clampInt(m.picker-1, 0, maxInt(0, len(rows)-1))
		case "down":
			m.picker = clampInt(m.picker+1, 0, maxInt(0, len(rows)-1))
		case "enter", "tab":
			return m.attach(m.picker, key == "tab")
		case "ctrl-f":
			m.overlay = ""
			m.mode = modeLive
			if m.passthroughWindow > 0 && m.lastPrefixKey == "ctrl-f" && !m.lastPrefixAt.IsZero() && time.Since(m.lastPrefixAt) <= m.passthroughWindow {
				m.lastPrefixKey = ""
				return m.forwardPrefixKey("ctrl-f")
			}
			m.lastPrefixKey = ""
		case "esc":
			m.overlay = ""
			m.mode = modeLive
			m.promptTargetKind = ""
		case "left":
			m.pickerTab--
			m.picker = 0
		case "right":
			m.pickerTab++
			m.picker = 0
		case "shift-left":
			m.pickerFilter = (m.pickerFilter + 2) % 3
			m.picker = 0
		case "shift-right":
			m.pickerFilter = (m.pickerFilter + 1) % 3
			m.picker = 0
		case "ctrl-e":
			if m.picker < len(rows) && rows[m.picker].source != nil {
				src := rows[m.picker].source
				m.openRename("terminal.rename", src.GetId(), src.GetTitle())
			}
		case "ctrl-k":
			if m.picker < len(rows) && rows[m.picker].source != nil {
				return m.killSource(rows[m.picker].source)
			}
		case "ctrl-x":
			if m.picker < len(rows) && rows[m.picker].source != nil {
				return m.removeSource(rows[m.picker].source)
			}
		default:
			if char != "" && len([]rune(char)) == 1 && !strings.HasPrefix(key, "ctrl-") {
				m.pickerQuery += char
				m.picker = 0
			}
		}
	case overlayPrompt:
		if m.promptKind == "terminal.create" {
			return m.handleCreatePromptKey(key, char)
		}
		matches := m.promptMatches()
		switch key {
		case "ctrl-f":
			m.overlay = ""
			m.mode = modeLive
			if m.passthroughWindow > 0 && m.lastPrefixKey == "ctrl-f" && !m.lastPrefixAt.IsZero() && time.Since(m.lastPrefixAt) <= m.passthroughWindow {
				m.lastPrefixKey = ""
				return m.forwardPrefixKey("ctrl-f")
			}
			m.lastPrefixKey = ""
		case "esc":
			m.overlay = ""
			m.mode = modeLive
			m.promptTargetKind = ""
		case "up":
			m.promptSel = clampInt(m.promptSel-1, 0, maxInt(0, len(matches)-1))
		case "down":
			m.promptSel = clampInt(m.promptSel+1, 0, maxInt(0, len(matches)-1))
		case "backspace":
			if m.prompt != "" {
				runes := []rune(m.prompt)
				cursor := clampInt(m.promptCursor, 0, len(runes))
				if cursor > 0 {
					m.prompt = string(append(runes[:cursor-1], runes[cursor:]...))
					m.promptCursor = cursor - 1
				}
				m.promptSel = 0
			}
		case "delete":
			runes := []rune(m.prompt)
			cursor := clampInt(m.promptCursor, 0, len(runes))
			if cursor < len(runes) {
				m.prompt = string(append(runes[:cursor], runes[cursor+1:]...))
				m.promptSel = 0
			}
		case "left":
			m.promptCursor = clampInt(m.promptCursor-1, 0, len([]rune(m.prompt)))
		case "right":
			m.promptCursor = clampInt(m.promptCursor+1, 0, len([]rune(m.prompt)))
		case "home":
			m.promptCursor = 0
		case "end":
			m.promptCursor = len([]rune(m.prompt))
		case "enter":
			if m.promptKind == "rename" || m.promptKind == "terminal.rename" {
				return m.applyRename()
			} else if m.promptSel >= 0 && m.promptSel < len(matches) {
				return m.runCommand(matches[m.promptSel])
			}
		default:
			if char != "" && !strings.HasPrefix(key, "ctrl-") && !strings.HasPrefix(key, "alt-") {
				m.insertPromptText(char)
				m.promptSel = 0
			} else if len([]rune(key)) == 1 && !strings.HasPrefix(key, "ctrl-") && !strings.HasPrefix(key, "alt-") {
				m.insertPromptText(key)
				m.promptSel = 0
			}
		}
	case overlayHelp:
		switch key {
		case "esc", "?", "enter", "q":
			m.overlay = ""
		}
	case overlayClipboard:
		switch key {
		case "ctrl-f":
			m.overlay = ""
			m.mode = modeLive
			if m.passthroughWindow > 0 && m.lastPrefixKey == "ctrl-f" && !m.lastPrefixAt.IsZero() && time.Since(m.lastPrefixAt) <= m.passthroughWindow {
				m.lastPrefixKey = ""
				return m.forwardPrefixKey("ctrl-f")
			}
			m.lastPrefixKey = ""
		case "esc":
			m.overlay = ""
			m.mode = modeLive
			m.promptTargetKind = ""
		case "up":
			m.clipSel = clampInt(m.clipSel-1, 0, maxInt(0, len(m.clipboard)-1))
		case "down":
			m.clipSel = clampInt(m.clipSel+1, 0, maxInt(0, len(m.clipboard)-1))
		case "enter":
			if len(m.clipboard) > 0 {
				m.overlay = ""
				p := m.focusContentPane()
				if p == nil || p.sourceID == "" {
					m.notice("clipboard: no focused terminal")
					return nil
				}
				params := m.clipboardPasteParams(p)
				if len(m.clipboardIDs) > m.clipSel {
					params.ClipboardId = m.clipboardIDs[m.clipSel]
				}
				return m.emit("clipboard.paste", params, opMsg{op: "paste"})
			}
		}
	case overlayConnections:
		switch key {
		case "ctrl-f":
			m.overlay = ""
			m.mode = modeLive
			if m.passthroughWindow > 0 && m.lastPrefixKey == "ctrl-f" && !m.lastPrefixAt.IsZero() && time.Since(m.lastPrefixAt) <= m.passthroughWindow {
				m.lastPrefixKey = ""
				return m.forwardPrefixKey("ctrl-f")
			}
			m.lastPrefixKey = ""
		case "esc":
			m.overlay = ""
			m.mode = modeLive
			m.promptTargetKind = ""
		case "up":
			m.connSel = clampInt(m.connSel-1, 0, maxInt(0, len(m.connections)-1))
		case "down":
			m.connSel = clampInt(m.connSel+1, 0, maxInt(0, len(m.connections)-1))
		case "enter", "t":
			// Legacy system.open_connections test action: endpoint.test only
			// succeeds for a registered endpoint (health != unknown).
			return m.connTest()
		case "r":
			// Legacy reconnect action.
			return m.connReconnect()
		}
	case overlayFloatOverview:
		items := m.tabFloatings()
		switch key {
		case "esc":
			m.overlay = ""
			m.mode = modeLive
		case "up", "k":
			m.floatSel = clampInt(m.floatSel-1, 0, maxInt(0, len(items)-1))
		case "down", "j":
			m.floatSel = clampInt(m.floatSel+1, 0, maxInt(0, len(items)-1))
		case "enter":
			if len(items) > 0 {
				idx := clampInt(m.floatSel, 0, len(items)-1)
				m.summonFloating(items[idx])
			}
		case "n":
			m.overlay = ""
			m.mode = modeLive
			return m.newFloating()
		case "s":
			m.overlay = ""
			return m.showHiddenFloats()
		case "c":
			for _, item := range items {
				item.collapsed = true
			}
			m.activeFloat = ""
			m.overlay = ""
			m.mode = modeLive
			m.markWorkbenchDirty()
		case "x":
			if len(items) > 0 {
				idx := clampInt(m.floatSel, 0, len(items)-1)
				cmd := m.closeFloating(items[idx])
				m.floatSel = clampInt(m.floatSel, 0, maxInt(0, len(m.tabFloatings())-1))
				return cmd
			}
		default:
			if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= len(items) {
				m.summonFloating(items[n-1])
			}
		}
	case overlayWorkbenchTree:
		rows := m.treeRows()
		switch key {
		case "ctrl-f":
			m.overlay = ""
			m.mode = modeLive
			if m.passthroughWindow > 0 && m.lastPrefixKey == "ctrl-f" && !m.lastPrefixAt.IsZero() && time.Since(m.lastPrefixAt) <= m.passthroughWindow {
				m.lastPrefixKey = ""
				return m.forwardPrefixKey("ctrl-f")
			}
			m.lastPrefixKey = ""
		case "esc":
			m.overlay = ""
			m.mode = modeLive
			m.promptTargetKind = ""
		case "up":
			m.treeSel = clampInt(m.treeSel-1, 0, maxInt(0, len(rows)-1))
		case "down":
			m.treeSel = clampInt(m.treeSel+1, 0, maxInt(0, len(rows)-1))
		case "enter", "t":
			if m.treeSel >= 0 && m.treeSel < len(rows) {
				m.selectTreeRow(rows[m.treeSel])
			}
		}
	case overlayLog:
		switch key {
		case "esc", "q":
			m.overlay = ""
		case "up":
			m.logSel = clampInt(m.logSel-1, 0, maxInt(0, len(m.logLines)-1))
		case "down":
			m.logSel = clampInt(m.logSel+1, 0, maxInt(0, len(m.logLines)-1))
		case "page-up", "home":
			m.logSel = 0
		case "page-down", "end":
			m.logSel = maxInt(0, len(m.logLines)-1)
		}
	}
	return nil
}
