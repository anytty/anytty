package main

import (
	"strconv"
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk"
)

// --------------------------------------------------------------- floating

func (m *model) floatingRuns(f *floating, active bool, width int) []paneRun {
	return m.floatingRunsRect(f, active, width, f.h)
}

func (m *model) floatingRunsRect(f *floating, active bool, width, height int) []paneRun {
	frame := stPanelBorder
	if active {
		frame = stAccent
	}
	if m.copyFor(f.pane) != nil {
		frame = stHistoryBorder
	}
	type glyphAction struct {
		name  string
		glyph string
	}
	actions := []glyphAction{
		{"center", glyphCenter}, {"collapse", glyphCollaps},
		{"zoom", m.zoomGlyph(f.pane)}, {"close", glyphClose},
	}
	actionWidth := actionGroupWidth(len(actions))
	if actionWidth > width-6 {
		actions = actions[len(actions)-2:]
		actionWidth = actionGroupWidth(len(actions))
	}
	if actionWidth > width-5 {
		actions = nil
		actionWidth = 0
	}
	innerRight := width - 1
	actionX := innerRight
	rightLimit := innerRight
	if len(actions) > 0 {
		actionX = innerRight - actionWidth - 1
		rightLimit = actionX - 1
	}
	lock := " " + glyphUnlock + " "
	if f.pane.locked {
		lock = " " + glyphLocked + " "
	}
	paneTitle := m.paneTitle(f.pane)
	if !f.pane.layout.isDefault() {
		paneTitle = glyphLayoutAdjusted + " " + paneTitle
	}
	src := m.paneSource(f.pane)
	// The v3 floating title exposes the same state dot, attach count and
	// owner/follow badge as a tiled pane when bound to a terminal.
	type rightSlot struct {
		text  string
		style string
		node  string
		mouse bool
	}
	var rightSlots []rightSlot
	rightW := 0
	if src != nil {
		stateText, stateStyle := m.paneState(f.pane, active)
		if m.paneSizeMismatch(f.pane, width, height) {
			stateText, stateStyle = "size?", stWarning
		}
		ownerText, ownerStyle, ownerNode := m.paneOwner(f.pane)
		if ownerNode != "" {
			ownerNode = "float:" + f.id + ":take-owner"
		}
		rightSlots = append(rightSlots,
			rightSlot{" " + stateText + " ", stateStyle, "", false},
			rightSlot{"x" + strconv.Itoa(m.attachCount(f.pane)) + " ", frame, "", false},
		)
		if ownerText != "" {
			rightSlots = append(rightSlots, rightSlot{" " + ownerText + " ", ownerStyle, ownerNode, ownerNode != ""})
		}
		for _, slot := range rightSlots {
			rightW += sdk.DisplayWidth(slot.text)
		}
	}
	availTitle := maxInt(0, rightLimit-2-sdk.DisplayWidth(lock)-rightW)
	if availTitle < 4 && rightW > 0 {
		// On very narrow floats, keep only the owner slot.
		if len(rightSlots) > 0 && rightSlots[len(rightSlots)-1].node != "" {
			last := rightSlots[len(rightSlots)-1]
			rightSlots = []rightSlot{last}
			rightW = sdk.DisplayWidth(last.text)
		} else {
			rightSlots = nil
			rightW = 0
		}
		availTitle = maxInt(0, rightLimit-2-sdk.DisplayWidth(lock)-rightW)
	}
	title := sdk.Truncate(paneTitle, maxInt(0, availTitle-2))
	titleText := ""
	if title != "" {
		titleText = " " + title + " "
	}
	titleStyle := stMuted
	if active {
		titleStyle = stAccent
	}
	topRule := "\u2500"
	topRuleStyle := frame
	if width >= 3 {
		if _, _, top, _ := m.paneOverflow(f.pane, width-2, maxInt(0, height-2)); top {
			topRule = glyphOverflowTop
			topRuleStyle = stOverflowStyle
		}
	}
	runs := []paneRun{
		{"\u250c", frame, "", false},
		{topRule, topRuleStyle, "", false},
		{lock, frame, "float:" + f.id + ":lock", true},
		{titleText, titleStyle, "float:" + f.id + ":title", true},
	}
	dragNode := "float:" + f.id + ":title"
	x := 2 + sdk.DisplayWidth(lock) + sdk.DisplayWidth(titleText)
	if rightW > 0 && x+rightW <= rightLimit {
		if gap := rightLimit - x - rightW; gap > 0 {
			runs = append(runs, paneRun{strings.Repeat("\u2500", gap), frame, dragNode, true})
			x += gap
		}
		for _, slot := range rightSlots {
			runs = append(runs, paneRun{slot.text, slot.style, slot.node, slot.mouse})
			x += sdk.DisplayWidth(slot.text)
		}
	}
	if x < rightLimit {
		runs = append(runs, paneRun{strings.Repeat("\u2500", rightLimit-x), frame, dragNode, true})
		x = rightLimit
	}
	for index, action := range actions {
		if x < actionX {
			runs = append(runs, paneRun{strings.Repeat("\u2500", actionX-x), frame, "", false})
			x = actionX
		}
		if index == 0 {
			runs = append(runs, paneRun{edgeL, frame, "", false})
			x++
		}
		itemStyle := stInactiveGroup
		if active {
			itemStyle = stAccentGroup
		}
		runs = append(runs, paneRun{" " + action.glyph + " ", itemStyle, "float:" + f.id + ":" + action.name, true})
		x += 3
	}
	if len(actions) > 0 {
		runs = append(runs, paneRun{edgeRoundR, frame, "", false})
		x++
	}
	tail := width - x
	if tail > 1 {
		runs = append(runs, paneRun{strings.Repeat("\u2500", tail-1), frame, "", false})
	}
	runs = append(runs, paneRun{"\u2510", frame, "", false})
	return runs
}

func (m *model) floatingNodes(out *[]*sdk.Builder, sf SolvedFloat) {
	f := sf.Floating
	active := sf.Active
	// Exactly one focus owner: when the tiled pane owns focus (activeFloat is
	// empty), every float is inactive and dimmed; when a float is active, the
	// tiled cards dim instead. This keeps the active surface the only bright
	// accent instead of two purple windows.
	dimmed := !active
	focused := active && m.mode == modeLive && !m.copyActive()
	frame := stPanelBorder
	if active {
		frame = stAccent
	}
	if m.copyFor(f.pane) != nil {
		frame = stHistoryBorder
	}
	if dimmed {
		frame = dimChromeStyle(frame)
	}
	fr := sf.FrameRect
	addFillBox(out, fr, floatSurfaceStyle())
	*out = append(*out, sdk.Box().ID("float:"+f.id+":focus").Pos(fr.x, fr.y).Width(fr.w).Height(fr.h).Input("mouse"))
	rx := fr.x
	for _, run := range m.floatingRunsRect(f, active, fr.w, fr.h) {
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
		if dimmed {
			style = dimChromeStyle(style)
		}
		addSurfaceRun(out, rx, fr.y, text, style, run.node, run.mouse, width)
		rx += width
	}
	for row := 1; row < fr.h-1; row++ {
		addSurfaceRun(out, fr.x, fr.y+row, "\u2502", frame, "", false, 1)
		addSurfaceRun(out, fr.x+fr.w-1, fr.y+row, "\u2502", frame, "", false, 1)
	}
	addSurfaceRun(out, fr.x, fr.y+fr.h-1, "\u2514"+strings.Repeat("\u2500", maxInt(0, fr.w-2))+"\u2518", frame, "", false, 0)
	if fr.w > 2 && fr.h > 2 {
		leftOverflow, rightOverflow, _, bottomOverflow := m.paneOverflow(f.pane, fr.w-2, fr.h-2)
		markerStyle := stOverflowStyle
		if dimmed {
			markerStyle = dimChromeStyle(markerStyle)
		}
		if leftOverflow {
			addSurfaceRun(out, fr.x, fr.y+1, glyphOverflowLeft, markerStyle, "", false, 1)
		}
		if rightOverflow {
			addSurfaceRun(out, fr.x+fr.w-1, fr.y+fr.h-2, glyphOverflowRight, markerStyle, "", false, 1)
		}
		if bottomOverflow {
			addSurfaceRun(out, fr.x+fr.w-2, fr.y+fr.h-1, glyphOverflowBottom, markerStyle, "", false, 1)
		}
	}
	// Bottom-right drag corner (v3 ActionFloatingResizeDrag). Transparent hit
	// cells, like the divider: the border pixels stay unchanged.
	for dy := 0; dy < 2; dy++ {
		for dx := 0; dx < 2; dx++ {
			addHitBox(out, fr.x+fr.w-2+dx, fr.y+fr.h-2+dy, "float:"+f.id+":resize")
		}
	}
	innerW, innerH := sf.ContentRect.w, sf.ContentRect.h
	src := m.paneSource(f.pane)
	st := m.copyFor(f.pane)
	if src != nil && !m.demo && m.host {
		props := map[string]string{
			"chrome.inset":      "0",
			"chrome.background": stExtentPlaceholder,
		}
		if dimmed {
			props["chrome.dim"] = "1"
		}
		if m.paneOwnsSource(f.pane) && m.paneHoldsResizeLease(f.pane) {
			props["chrome.owner"] = "1"
		}
		if st != nil {
			// A copy session in a floating window uses the same host-painted
			// copy props/cursor branch as a tab pane: the frozen window, cursor,
			// selection and search matches are program state, not the live PTY.
			st.cols = innerW
			st.viewRows = innerH
			m.clampCopyCursorToViewport(st)
			for key, value := range m.copyProps(st) {
				props[key] = value
			}
		} else {
			props[terminalPropContentOffset] = m.contentOffsetProp(f.pane, sf.ContentRect)
			props[terminalPropContentSize] = m.contentSizeProp(f.pane, sf.ContentRect)
			props[terminalPropPlaceholder] = stExtentPlaceholder
		}
		termH := innerH
		if src.GetExited() && st == nil && innerH >= 4 {
			termH = innerH - 2
		}
		box := sdk.Terminal(f.pane.sourceID).ID(f.pane.id).Pos(sf.ContentRect.x, sf.ContentRect.y).Width(innerW).Height(termH).
			Props(props).
			Input("key", "paste", "wheel").
			Focused(focused)
		if st != nil {
			box.Cursor(st.cursorRow, st.cursorCol, "block")
		}
		*out = append(*out, box)
		if src.GetExited() && st == nil && innerH >= 4 {
			m.exitedBannerNodes(out, f.pane, rect{sf.ContentRect.x, sf.ContentRect.y + termH, innerW, 2}, dimmed, true, f.id)
		}
		return
	}
	if st != nil {
		// Program-drawn fallback (demo/offline rasterizer): paint the frozen
		// copy window instead of the live pane lines.
		m.copyWindowNodes(out, f.pane, sf.ContentRect, st, dimmed)
		return
	}
	if src == nil && !m.demo {
		if f.pane.pending == "bind" || f.pane.pending == "restart" {
			m.connectingPaneNodes(out, f.pane, sf.ContentRect, dimmed)
			return
		}
		if f.pane.sourceID != "" || f.pane.detachedSourceID != "" {
			m.offlinePaneNodes(out, f.pane, sf.ContentRect, dimmed, true, f.id)
			return
		}
		if len(f.pane.lines) == 0 {
			m.emptyPaneNodes(out, f.pane, sf.ContentRect, active, dimmed)
			return
		}
	}
	lines := f.pane.lines
	if len(lines) == 0 {
		lines = []string{""}
	}
	for index := 0; index < innerH; index++ {
		text := ""
		if index < len(lines) {
			text = lines[index]
		}
		// Foreground only: the float surface is one default-background fill,
		// so the placeholder must not paint a coloured band on top of it.
		addSurfaceRun(out, sf.ContentRect.x, sf.ContentRect.y+index, sdk.Truncate(text, innerW), stContent, f.pane.id, true, innerW)
	}
}
