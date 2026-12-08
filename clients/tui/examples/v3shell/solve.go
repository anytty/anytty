package main

import (
	"strconv"
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk"
)

// ---------------------------------------------------------------- solved

// SolvedLeaf is one pane card in the solved tab layout.
type SolvedLeaf struct {
	Pane        *pane
	CardRect    rect
	ContentRect rect
	Focused     bool
	Index       int
}

// SolvedDivider is one split's shared card border: the 1-cell drag hit region.
// Rect is the full split rect (the extent dragResize is relative to).
type SolvedDivider struct {
	Split    *split
	Boundary rect
	Rect     rect
	Orient   string
	TabID    string
}

// SolvedFloat is one floating window: its frame and inner content rect.
type SolvedFloat struct {
	Floating    *floating
	FrameRect   rect
	ContentRect rect
	Active      bool
}

// SolvedOverlay is one modal overlay's frame, content viewport and its rows.
// InnerW is the single row-layout width: it always equals the frame content
// width (FrameRect.w-2), so overlayRows and overlayNodes agree on every
// terminal size.
type SolvedOverlay struct {
	Kind        string
	FrameRect   rect
	ContentRect rect
	InnerW      int
	Rows        []overlayRow
}

// solvedEntry is the declaration order of leaves and dividers: it preserves
// the old paneRects entry order (a-side cards, the divider, then b-side cards)
// so paint order and hit priority are pixel-identical.
type solvedEntry struct {
	divider bool
	index   int
}

type solvedTab struct {
	body     rect
	leaves   []SolvedLeaf
	dividers []SolvedDivider
	order    []solvedEntry
}

// SolvedLayout is the single geometry source for a view frame. Solve only
// reads the model; cursor/copy state side effects stay in View.
type SolvedLayout struct {
	Cols, Rows int
	Body       rect
	Leaves     []SolvedLeaf
	Dividers   []SolvedDivider
	Floats     []SolvedFloat
	Overlay    *SolvedOverlay
	Popup      *rect
	HeaderRow  int
	FooterRow  int

	order []solvedEntry
}

func (m *model) headerShown() bool {
	return m.headerVisible && m.zoomPane == ""
}

func (m *model) footerShown() bool {
	if m.copySearchFooterState() != nil {
		return true
	}
	return m.footerVisible && m.zoomPane == ""
}

func (m *model) overlayHidesShellBackground() bool {
	switch m.overlay {
	case overlayWorkbenchTree, overlayConnections, overlayTerminalPool:
		return true
	}
	return false
}

// Solve solves the active tab, the floating windows and the modal overlay
// without touching any model field (the old paneRects/layoutNode wrote
// leaf.rect/split.rect; this version collects the same geometry instead).
func Solve(m *model) SolvedLayout {
	sl := SolvedLayout{
		Cols:      m.cols,
		Rows:      m.rows,
		HeaderRow: -1,
		FooterRow: -1,
	}
	if m.headerShown() {
		sl.HeaderRow = 0
	}
	if m.footerShown() {
		sl.FooterRow = m.rows - 1
	}
	st := m.solveTab(m.activeTabReadonly())
	sl.Body = st.body
	sl.Leaves = st.leaves
	sl.Dividers = st.dividers
	sl.order = st.order

	for _, f := range m.tabFloatings() {
		// Hidden windows are not laid out at all: no title row, no surface,
		// no hit rect. The footer float button restores them.
		if f.collapsed {
			continue
		}
		frame := rect{f.x, f.y, f.w, f.h}
		sl.Floats = append(sl.Floats, SolvedFloat{
			Floating:    f,
			FrameRect:   frame,
			ContentRect: contentRect(frame),
			Active:      m.activeFloat == f.id,
		})
	}

	if m.overlay != "" {
		sl.Overlay = m.solveOverlay()
	}
	if sl.Overlay != nil && m.overlay == overlayPrompt && m.promptKind == "terminal.create" {
		if popup, ok := m.promptSuggestionPopup(sl.Overlay); ok {
			sl.Popup = &popup
		}
	}
	return sl
}

// activeTabReadonly is activeTab without its defensive focus/active clamps.
func (m *model) activeTabReadonly() *tab {
	if m.space < 0 || m.space >= len(m.spaces) {
		return nil
	}
	ws := m.spaces[m.space]
	if ws == nil || len(ws.tabs) == 0 {
		return nil
	}
	return ws.tabs[clampInt(ws.active, 0, len(ws.tabs)-1)]
}

// solveTab is the pure tab layout: the old paneRects/layoutNode algorithm with
// the geometry collected instead of written back into the split tree.
func (m *model) solveTab(t *tab) solvedTab {
	st := solvedTab{body: m.bodyRect()}
	if t == nil {
		return st
	}
	if m.zoomPane != "" {
		for _, p := range t.panes {
			if p.id == m.zoomPane {
				st.leaves = append(st.leaves, SolvedLeaf{
					Pane: p, CardRect: st.body, ContentRect: contentRect(st.body),
				})
				st.order = append(st.order, solvedEntry{index: 0})
				st.finish(t)
				return st
			}
		}
	}
	if t.root != nil {
		m.layoutNode(t.root, st.body, t.id, &st)
	}
	st.finish(t)
	return st
}

// finish assigns the focused flag and in-order index (the tab.panes order).
func (st *solvedTab) finish(t *tab) {
	focus := -1
	if t != nil && len(t.panes) > 0 {
		focus = clampInt(t.focus, 0, len(t.panes)-1)
	}
	for i := range st.leaves {
		st.leaves[i].Index = i
		st.leaves[i].Focused = focus >= 0 && st.leaves[i].Pane == t.panes[focus]
	}
}

func (m *model) isSplitLine() bool {
	return m.presentation == "split-line" && m.zoomPane == ""
}

// layoutNode mirrors the old recursive split solver without the rect writes.
func (m *model) layoutNode(node treeNode, r rect, tabID string, out *solvedTab) {
	splitLine := m.isSplitLine()
	switch n := node.(type) {
	case *leaf:
		index := len(out.leaves)
		cr := contentRect(r)
		if splitLine {
			cr = rect{r.x, r.y + 1, r.w, maxInt(0, r.h-1)}
		}
		out.leaves = append(out.leaves, SolvedLeaf{
			Pane: n.pane, CardRect: r, ContentRect: cr,
		})
		out.order = append(out.order, solvedEntry{index: index})
	case *split:
		if n.orient == "row" {
			if splitLine && r.w >= 3 {
				first := n.splitFirstExtent(r.w - 1)
				m.layoutNode(n.a, rect{r.x, r.y, first, r.h}, tabID, out)
				index := len(out.dividers)
				out.dividers = append(out.dividers, SolvedDivider{
					Split: n, Rect: r, Boundary: rect{r.x + first, r.y, 1, r.h},
					Orient: "row", TabID: tabID,
				})
				out.order = append(out.order, solvedEntry{divider: true, index: index})
				m.layoutNode(n.b, rect{r.x + first + 1, r.y, r.w - first - 1, r.h}, tabID, out)
				return
			}
			first := n.splitFirstExtent(r.w)
			m.layoutNode(n.a, rect{r.x, r.y, first, r.h}, tabID, out)
			index := len(out.dividers)
			out.dividers = append(out.dividers, SolvedDivider{
				Split: n, Rect: r, Boundary: rect{r.x + first, r.y, 1, r.h},
				Orient: "row", TabID: tabID,
			})
			out.order = append(out.order, solvedEntry{divider: true, index: index})
			m.layoutNode(n.b, rect{r.x + first, r.y, r.w - first, r.h}, tabID, out)
			return
		}
		if splitLine && r.h >= 3 {
			first := n.splitFirstExtent(r.h - 1)
			m.layoutNode(n.a, rect{r.x, r.y, r.w, first}, tabID, out)
			index := len(out.dividers)
			out.dividers = append(out.dividers, SolvedDivider{
				Split: n, Rect: r, Boundary: rect{r.x, r.y + first, r.w, 1},
				Orient: "col", TabID: tabID,
			})
			out.order = append(out.order, solvedEntry{divider: true, index: index})
			m.layoutNode(n.b, rect{r.x, r.y + first + 1, r.w, r.h - first - 1}, tabID, out)
			return
		}
		first := n.splitFirstExtent(r.h)
		m.layoutNode(n.a, rect{r.x, r.y, r.w, first}, tabID, out)
		index := len(out.dividers)
		out.dividers = append(out.dividers, SolvedDivider{
			Split: n, Rect: r, Boundary: rect{r.x, r.y + first, r.w, 1},
			Orient: "col", TabID: tabID,
		})
		out.order = append(out.order, solvedEntry{divider: true, index: index})
		m.layoutNode(n.b, rect{r.x, r.y + first, r.w, r.h - first}, tabID, out)
	}
}

func contentRect(r rect) rect {
	return rect{r.x + 1, r.y + 1, maxInt(0, r.w-2), maxInt(0, r.h-2)}
}

// ------------------------------------------------------- legacy accessors

// layoutEntry is one solved layout node: a pane leaf card or a split (with
// the 1-cell drag hit region on the shared card border).
type layoutEntry struct {
	pane     *pane
	node     *split
	r        rect
	boundary rect
}

func (m *model) bodyRect() rect {
	y := 0
	if m.headerShown() {
		y = 1
	}
	h := m.rows - y
	if m.footerShown() {
		h--
	}
	return rect{0, y, m.cols, maxInt(0, h)}
}

// paneRects is the compatibility view of solveTab (pane id + card rect), plus
// the legacy split.rect cache the geometry tests still read. Rendering never
// calls this; it reads Solve instead.
func (m *model) paneRects(t *tab) (rect, []layoutEntry) {
	st := m.solveTab(t)
	entries := make([]layoutEntry, 0, len(st.order))
	for _, entry := range st.order {
		if entry.divider {
			d := st.dividers[entry.index]
			d.Split.rect = d.Rect
			entries = append(entries, layoutEntry{node: d.Split, r: d.Rect, boundary: d.Boundary})
			continue
		}
		l := st.leaves[entry.index]
		entries = append(entries, layoutEntry{pane: l.Pane, r: l.CardRect})
	}
	return st.body, entries
}

func (m *model) splitEntries(t *tab) []layoutEntry {
	_, entries := m.paneRects(t)
	var out []layoutEntry
	for _, entry := range entries {
		if entry.node != nil {
			out = append(out, entry)
		}
	}
	return out
}

func (m *model) centerRect(width, height int) (int, int, int, int) {
	body := m.bodyRect()
	maxW := body.w
	if maxW <= 0 {
		maxW = m.cols
	}
	maxH := body.h
	if maxH <= 0 {
		maxH = m.rows
	}
	width = minInt(width, maxW)
	height = minInt(height, maxH)
	x := body.x + maxInt(0, (maxW-width)/2)
	y := body.y + maxInt(0, (maxH-height)/2)
	return width, height, x, y
}

// ------------------------------------------------------------- overlays

func (m *model) overlayFrameSpec() (string, int, int) {
	switch m.overlay {
	case overlayPicker:
		return "Terminal Picker", 80, 10
	case overlayPrompt:
		switch m.promptKind {
		case "terminal.create":
			return "Create Terminal", 64, 10
		case "terminal.rename":
			return "Rename Terminal", 56, 5
		case "clipboard.new":
			return "New Clipboard Entry", 64, 5
		case "clipboard.edit":
			return "Edit Clipboard Entry", 64, 5
		case "rename":
			switch m.promptTargetKind {
			case "workspace":
				return "Rename Workspace", 56, 5
			case "tab":
				return "Rename Tab", 56, 5
			case "pane":
				return "Rename Pane", 56, 5
			default:
				return "Rename", 56, 5
			}
		}
		return "Command", 56, 6
	case overlayHelp:
		return "Help", 66, 12
	case overlayClipboard:
		return "Clipboard History", 96, 14
	case overlayConnections:
		return "Connections", 104, 14
	case overlayWorkbenchTree:
		return "Workbench", 104, 14
	case overlayTerminalPool:
		return "Terminal Pool", 108, 16
	case overlayLog:
		return "Messages", 64, 6
	case overlayFloatOverview:
		return "Floating Windows", 64, 8
	}
	return "", 0, 0
}

func (m *model) solveOverlay() *SolvedOverlay {
	_, width, minHeight := m.overlayFrameSpec()
	if width == 0 {
		return nil
	}
	body := m.bodyRect()
	maxW := maxInt(1, body.w)
	maxH := maxInt(1, body.h)
	frameW := minInt(width, maxW)
	innerW := maxInt(0, frameW-2)
	rows := m.overlayRowsWithInnerW(innerW)
	height := minInt(maxH, maxInt(minHeight, len(rows)+4))
	if m.overlayHidesShellBackground() && body.w >= 40 && body.h >= 10 {
		// Fullscreen split-pane routes fill the shell body cleanly.
		width = body.w
		height = body.h
		innerW = maxInt(0, width-2)
		rows = m.overlayRowsWithInnerW(innerW)
		frame := body
		return &SolvedOverlay{
			Kind:        m.overlay,
			FrameRect:   frame,
			ContentRect: contentRect(frame),
			InnerW:      innerW,
			Rows:        rows,
		}
	}
	if m.overlay == overlayPicker {
		// main caps the terminal picker overlay at 24 rows (inside body).
		height = minInt(height, minInt(24, maxH))
	}
	if m.overlay == overlayClipboard || m.overlay == overlayHelp {
		height = minInt(maxH, maxInt(minHeight, minInt(24, maxH-2)))
	}
	width, height, x, y := m.centerRect(width, height)
	frame := rect{x, y, width, height}
	return &SolvedOverlay{
		Kind:        m.overlay,
		FrameRect:   frame,
		ContentRect: contentRect(frame),
		InnerW:      innerW,
		Rows:        rows,
	}
}

// pickerRowInnerW is the picker's row-layout width: the capped frame's content
// width, the same value Solve records as SolvedOverlay.InnerW.
func (m *model) pickerRowInnerW() int {
	return maxInt(0, minInt(80, m.cols)-2)
}

// promptSuggestionPopup solves the create-form completion popup geometry from
// the same overlay frame; promptSuggestionNodes paints inside the rect.
func (m *model) promptSuggestionPopup(overlay *SolvedOverlay) (rect, bool) {
	if overlay == nil || m.overlay != overlayPrompt || m.promptKind != "terminal.create" {
		return rect{}, false
	}
	if len(m.promptSuggestions) == 0 && m.promptSuggestionEmpty == "" {
		return rect{}, false
	}
	field := m.promptSuggestionField
	labels := []string{"name*", "command", "server*", "workdir", "tags"}
	if field < 0 || field >= len(m.promptFields) || field >= len(labels) {
		return rect{}, false
	}
	lines := m.promptSuggestionLines()
	if len(lines) == 0 {
		return rect{}, false
	}
	frame := overlay.FrameRect
	anchorX := frame.x + 1 + sdk.DisplayWidth(labels[field]+": ")
	anchorY := frame.y + 3 + field
	popupW := 0
	for _, line := range lines {
		popupW = maxInt(popupW, sdk.DisplayWidth(line))
	}
	// Reserve 2 cells horizontally and vertically for the popup border when the
	// terminal is large enough.
	popupH := len(lines) + 2
	popupW = minInt(maxInt(4, popupW+2), maxInt(1, m.cols))
	if anchorX+popupW > m.cols {
		anchorX = maxInt(0, m.cols-popupW)
	}
	popupY := anchorY
	bottom := m.rows
	if m.footerShown() {
		bottom--
	}
	if popupY+popupH > bottom {
		popupY = maxInt(0, anchorY-popupH-1)
	}
	popupH = minInt(popupH, maxInt(1, bottom-popupY))
	return rect{anchorX, popupY, popupW, popupH}, true
}

// dividerNodeSeq extracts the split sequence from "divider:<tab>:<seq>".
func dividerNodeSeq(node string) (int, bool) {
	parts := strings.SplitN(node, ":", 3)
	if len(parts) < 3 {
		return 0, false
	}
	seq, err := strconv.Atoi(parts[2])
	if err != nil {
		return 0, false
	}
	return seq, true
}
