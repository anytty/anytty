package main

import (
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// addRun appends one positioned text box (the reference add_run). width <= 0
// derives the width from the text; a zero-width run is dropped.
func addRun(out *[]*sdk.Builder, x, y int, text, style, node string, mouse bool, width int) {
	if width <= 0 {
		width = sdk.DisplayWidth(text)
	}
	if width <= 0 {
		return
	}
	box := sdk.Text(text).Pos(x, y).Width(width).Height(1)
	if style != "" {
		box.Style(style)
	}
	if node != "" {
		box.ID(node)
	}
	if mouse {
		box.Input("mouse")
	}
	*out = append(*out, box)
}

func dimStyle(style string) string {
	if style == "" || strings.Contains(";"+style+";", ";dim;") {
		return style
	}
	return style + ";dim"
}

// ------------------------------------------------------------------ view

// View materializes the whole screen: header, cards, floating windows,
// overlays and footer, in the reference declaration order. There is
// deliberately no top-right toast card: the legacy v3 TUI suppressed it and
// status/diagnostic messages accumulate in the `log` overlay instead.
func (m *model) View() *pb.Box {
	// Keep the legacy defensive clamps (active tab / focus index) in View, not
	// in Solve; rendering then reads the solved geometry only.
	m.activeTab()
	m.focusPane()
	m.syncActiveFloat()
	if m.overlay == overlayPicker {
		if tabs := m.pickerTabs(); len(tabs) > 0 {
			m.pickerTab = clampInt(m.pickerTab, 0, len(tabs)-1)
		}
	}
	sl := Solve(m)
	out := []*sdk.Builder{}
	// Legacy viewport background: the shell sits on the theme background, not
	// on the terminal default. Without this layer every cell that no run paints
	// (pane chrome, the dot field, app rows without an explicit SGR background)
	// shows the terminal's default colour, which is black in most themes and
	// read as black blocks around panels and floating windows.
	addFillBox(&out, sl.Body, "bg:"+colorBG)
	if m.headerShown() {
		m.headerNodes(&out, sl)
	}
	// Legacy overlayHidesShellBackground: fullscreen routes own the body
	// directly so tiled panes and floats never bleed behind them.
	if !m.overlayHidesShellBackground() {
		m.bodyNodes(&out, sl)
		for _, f := range sl.Floats {
			m.floatingNodes(&out, f)
		}
	}
	if m.footerShown() {
		// The active panel's copy search replaces the global footer row, like
		// the legacy SearchBarVM.
		if st := m.copySearchFooterState(); st != nil {
			m.copySearchFooterNodes(&out, st, sl)
		} else {
			m.footerNodes(&out, sl)
		}
	}
	if m.overlay != "" {
		m.overlayNodes(&out, sl)
		m.promptSuggestionNodes(&out, sl)
	}
	return sdk.Stack(out...).ID("root").Build()
}

// copySearchFooterState returns the active copy session whose search bar should
// replace the footer, or nil. It mirrors the legacy SearchBarVisible rule: the
// bar shows while editing, scanning, or whenever a query/error is present.
func (m *model) copySearchFooterState() *copyState {
	if m.overlay != "" || m.mode != modeLive {
		return nil
	}
	st := m.copyFor(m.focusContentPane())
	if st == nil {
		return nil
	}
	if !st.searching && strings.TrimSpace(st.query) == "" && st.searchErr == "" {
		return nil
	}
	return st
}

// copySearchFooterNodes paints the search bar on the footer row: left prefix +
// query, right status + hint, and a reverse-video caret on the query while
// editing (the legacy bar cursor).
func (m *model) copySearchFooterNodes(out *[]*sdk.Builder, st *copyState, sl SolvedLayout) {
	y := sl.FooterRow
	left, right, valueStart := m.copySearchFooterLayout(st)
	left = trimRuns(left, m.cols)
	leftWidth := runsWidth(left)
	right = trimRuns(right, m.cols-leftWidth)
	rightWidth := runsWidth(right)
	pad := maxInt(0, m.cols-leftWidth-rightWidth)
	x := 0
	prefixEnd := -1
	valueX := -1
	for _, run := range left {
		width := sdk.DisplayWidth(run.text)
		if width <= 0 {
			continue
		}
		if run.style == stAccent {
			prefixEnd = x + width
		}
		if run.style == stContent {
			valueX = x
		}
		addRun(out, x, y, run.text, run.style, run.node, run.node != "", width)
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
		addRun(out, x, y, run.text, run.style, run.node, run.node != "", width)
		x += width
	}
	if st.searching {
		col, caretText, caretW := m.copySearchCaret(st, prefixEnd, valueX, valueStart)
		col = minInt(maxInt(0, m.cols-caretW), maxInt(0, col))
		addRun(out, col, y, caretText, copySearchCaretStyle, "", false, caretW)
	}
}

// copySearchCaret computes the caret screen column, the underlying rune (or
// space at EOL) so reverse-video highlights rather than erases it, and its cell
// width, accounting for any horizontal query window scroll (valueStart).
func (m *model) copySearchCaret(st *copyState, prefixEnd, valueX, valueStart int) (int, string, int) {
	runes := []rune(st.query)
	col := minInt(maxInt(0, st.searchCol), len(runes))
	caretText := " "
	caretW := 1
	if col < len(runes) {
		caretText = string(runes[col])
		if w := sdk.RuneWidth(runes[col]); w > 0 {
			caretW = w
		}
	}
	if valueX < 0 || prefixEnd < 0 {
		return maxInt(0, prefixEnd), caretText, caretW
	}
	rel := sdk.DisplayWidth(string(runes[:col])) - valueStart
	if rel < 0 {
		rel = 0
	}
	return valueX + rel, caretText, caretW
}
