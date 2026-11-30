package main

import (
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk"
)

// --------------------------------------------------------------- floating

func (m *model) floatingRuns(f *floating, active bool, width int) []paneRun {
	frame := stPanelBorder
	if active {
		frame = stAccent
	}
	type glyphAction struct {
		name  string
		glyph string
	}
	actions := []glyphAction{
		{"center", glyphCenter}, {"collapse", glyphCollaps},
		{"zoom", glyphZoom}, {"close", glyphClose},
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
	// The v3 floating title exposes the same owner/follow badge as a pane; the
	// follower badge is the take-owner action.
	ownerText, ownerStyle, ownerNode := m.paneOwner(f.pane)
	if ownerNode != "" {
		ownerNode = "float:" + f.id + ":take-owner"
	}
	ownerRun := ""
	if ownerText != "" {
		ownerRun = " " + ownerText + " "
	}
	title := sdk.Truncate(paneTitle, maxInt(0, rightLimit-2-sdk.DisplayWidth(lock)-sdk.DisplayWidth(ownerRun)))
	titleText := ""
	if title != "" {
		titleText = " " + title + " "
	}
	runs := []paneRun{
		{"\u250c", frame, "", false},
		{"\u2500", frame, "", false},
		{lock, frame, "float:" + f.id + ":lock", true},
		{titleText, frame, "float:" + f.id + ":title", true},
	}
	dragNode := "float:" + f.id + ":title"
	x := 2 + sdk.DisplayWidth(lock) + sdk.DisplayWidth(titleText)
	if ownerRun != "" && x+sdk.DisplayWidth(ownerRun) <= rightLimit {
		runs = append(runs, paneRun{ownerRun, ownerStyle, ownerNode, ownerNode != ""})
		x += sdk.DisplayWidth(ownerRun)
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
	focused := active && m.mode == modeLive && !f.collapsed
	frame := stPanelBorder
	if active {
		frame = stAccent
	}
	if dimmed {
		frame = dimStyle(frame)
	}
	fr := sf.FrameRect
	// Legacy v3 fills the whole floating rect before drawing anything else
	// (render/panel_chrome.go renderFloating -> fillRect(rect)). Filling the
	// outer rect, not the inner content rect, makes the window opaque even if
	// the content rect and the border disagree by a cell; the border and title
	// are drawn on top afterwards.
	// v3 fillRect paints the floating window as one opaque panel, exactly as
	// large as the frame. The surface is the theme's raised panel colour
	// (status_bg), not the terminal default: on a dark/transparent terminal the
	// default shows through as a pure black frame and corner squares around the
	// chrome. No extra gutter is painted outside the frame; a surface ring
	// there read as a coloured block spilling over the app behind the window.
	addFillBox(out, fr, floatSurfaceStyle())
	// Full-frame transparent hit: clicking anywhere in the window (blank body,
	// border or empty content) keeps the window focused instead of falling
	// through to the tiled pane behind. Smaller title/action/content hits still
	// win the kernel's smallest-area hit rule.
	*out = append(*out, sdk.Box().ID("float:"+f.id+":focus").Pos(fr.x, fr.y).Width(fr.w).Height(fr.h).Input("mouse"))
	rx := fr.x
	for _, run := range m.floatingRuns(f, active, fr.w) {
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
			style = dimStyle(style)
		}
		addSurfaceRun(out, rx, fr.y, text, style, run.node, run.mouse, width)
		rx += width
	}
	if f.collapsed {
		return
	}
	for row := 1; row < fr.h-1; row++ {
		addSurfaceRun(out, fr.x, fr.y+row, "\u2502", frame, "", false, 1)
		addSurfaceRun(out, fr.x+fr.w-1, fr.y+row, "\u2502", frame, "", false, 1)
	}
	addSurfaceRun(out, fr.x, fr.y+fr.h-1, "\u2514"+strings.Repeat("\u2500", maxInt(0, fr.w-2))+"\u2518", frame, "", false, 0)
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
		props := map[string]string{"chrome.inset": "0"}
		if dimmed {
			props["chrome.dim"] = "1"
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
		}
		box := sdk.Terminal(f.pane.sourceID).ID(f.pane.id).Pos(sf.ContentRect.x, sf.ContentRect.y).Width(innerW).Height(innerH).
			Props(props).
			Input("key", "paste", "wheel").
			Focused(focused)
		if st != nil {
			box.Cursor(st.cursorRow, st.cursorCol, "block")
		}
		*out = append(*out, box)
		return
	}
	if st != nil {
		// Program-drawn fallback (demo/offline rasterizer): paint the frozen
		// copy window instead of the live pane lines.
		m.copyWindowNodes(out, f.pane, sf.ContentRect, st, dimmed)
		return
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
