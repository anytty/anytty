package main

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// ------------------------------------------------------------ reference

type refEntry struct {
	pane     *pane
	split    *split
	card     rect
	boundary rect
}

func refBody(m *model) rect {
	y := 0
	if m.headerVisible && m.zoomPane == "" {
		y = 1
	}
	h := m.rows - y
	if (m.footerVisible && m.zoomPane == "") || m.copySearchFooterState() != nil {
		h--
	}
	return rect{0, y, m.cols, maxInt(0, h)}
}

// refLayout is the pre-Solve paneRects/layoutNode formula, kept independent of
// production code so the equivalence test cannot pass tautologically.
func refLayout(m *model, t *tab) (rect, []refEntry) {
	body := refBody(m)
	var entries []refEntry
	if t == nil {
		return body, entries
	}
	if m.zoomPane != "" {
		for _, p := range t.panes {
			if p.id == m.zoomPane {
				return body, []refEntry{{pane: p, card: body}}
			}
		}
	}
	if t.root != nil {
		refNode(t.root, body, &entries)
	}
	return body, entries
}

func refNode(node treeNode, r rect, entries *[]refEntry) {
	switch n := node.(type) {
	case *leaf:
		*entries = append(*entries, refEntry{pane: n.pane, card: r})
	case *split:
		if n.orient == "row" {
			first := n.splitFirstExtent(r.w)
			refNode(n.a, rect{r.x, r.y, first, r.h}, entries)
			*entries = append(*entries, refEntry{split: n, card: r, boundary: rect{r.x + first, r.y, 1, r.h}})
			refNode(n.b, rect{r.x + first, r.y, r.w - first, r.h}, entries)
			return
		}
		first := n.splitFirstExtent(r.h)
		refNode(n.a, rect{r.x, r.y, r.w, first}, entries)
		*entries = append(*entries, refEntry{split: n, card: r, boundary: rect{r.x, r.y + first, r.w, 1}})
		refNode(n.b, rect{r.x, r.y + first, r.w, r.h - first}, entries)
	}
}

// ---------------------------------------------------------------- fixtures

func solveTestModel(cols, rows int, shape string, header, footer bool) *model {
	m := newModel(nil, false)
	m.cols, m.rows = cols, rows
	m.headerVisible = header
	m.footerVisible = footer
	t := m.activeTab()
	t.panes = nil
	count := 2
	if shape == "single" {
		count = 1
	}
	if shape == "nested" {
		count = 3
	}
	for i := 0; i < count; i++ {
		t.panes = append(t.panes, m.newPane(fmt.Sprintf("pane-%d", i+1), nil))
	}
	p := t.panes
	switch shape {
	case "single":
		t.root = &leaf{pane: p[0]}
	case "row":
		t.root = &split{orient: "row", ratio: 0.5, a: &leaf{pane: p[0]}, b: &leaf{pane: p[1]}, seq: 1}
	case "col":
		t.root = &split{orient: "col", ratio: 0.5, a: &leaf{pane: p[0]}, b: &leaf{pane: p[1]}, seq: 1}
	case "nested":
		t.root = &split{
			orient: "row", ratio: 0.5, seq: 1,
			a: &leaf{pane: p[0]},
			b: &split{
				orient: "col", ratio: 0.5, seq: 2,
				a: &leaf{pane: p[1]},
				b: &leaf{pane: p[2]},
			},
		}
	}
	t.rebuild()
	t.focus = 0
	return m
}

func assertSolvedMatchesReference(t *testing.T, m *model) {
	t.Helper()
	body, entries := refLayout(m, m.activeTab())
	sl := Solve(m)
	if sl.Body != body {
		t.Fatalf("Body=%+v, want %+v", sl.Body, body)
	}
	var refLeaves []refEntry
	var refDividers []refEntry
	for _, entry := range entries {
		if entry.split != nil {
			refDividers = append(refDividers, entry)
		} else {
			refLeaves = append(refLeaves, entry)
		}
	}
	if len(sl.Leaves) != len(refLeaves) {
		t.Fatalf("leaves=%d, want %d", len(sl.Leaves), len(refLeaves))
	}
	for i, want := range refLeaves {
		got := sl.Leaves[i]
		wantContent := contentRect(want.card)
		if m.zoomPane != "" && want.pane != nil && m.zoomPane == want.pane.id {
			wantContent = want.card
		}
		if got.Pane != want.pane || got.CardRect != want.card || got.ContentRect != wantContent {
			t.Fatalf("leaf[%d]=%+v, want pane=%s card=%+v content=%+v",
				i, got, want.pane.id, want.card, wantContent)
		}
	}
	if len(sl.Dividers) != len(refDividers) {
		t.Fatalf("dividers=%d, want %d", len(sl.Dividers), len(refDividers))
	}
	for i, want := range refDividers {
		got := sl.Dividers[i]
		if got.Split != want.split || got.Boundary != want.boundary || got.Rect != want.card {
			t.Fatalf("divider[%d]=%+v, want split=%d boundary=%+v rect=%+v",
				i, got, want.split.seq, want.boundary, want.card)
		}
		if got.Orient != want.split.orient {
			t.Fatalf("divider[%d] orient=%q, want %q", i, got.Orient, want.split.orient)
		}
		if got.TabID != m.activeTab().id {
			t.Fatalf("divider[%d] tab=%q, want %q", i, got.TabID, m.activeTab().id)
		}
	}
}

func TestSolvedLayoutMatchesPaneRects(t *testing.T) {
	sizes := []struct{ cols, rows int }{{120, 32}, {80, 20}, {60, 18}}
	shapes := []string{"single", "row", "col", "nested"}
	for _, size := range sizes {
		for _, shape := range shapes {
			for _, header := range []bool{true, false} {
				for _, footer := range []bool{true, false} {
					name := fmt.Sprintf("%dx%d/%s/h%v/f%v", size.cols, size.rows, shape, header, footer)
					t.Run(name, func(t *testing.T) {
						m := solveTestModel(size.cols, size.rows, shape, header, footer)
						assertSolvedMatchesReference(t, m)
					})
				}
			}
		}
	}
}

func TestSolvedLayoutMatchesPaneRectsZoom(t *testing.T) {
	for _, shape := range []string{"row", "nested"} {
		for _, size := range []struct{ cols, rows int }{{120, 32}, {80, 20}, {60, 18}} {
			t.Run(fmt.Sprintf("%dx%d/%s", size.cols, size.rows, shape), func(t *testing.T) {
				m := solveTestModel(size.cols, size.rows, shape, true, true)
				m.zoomPane = m.activeTab().panes[1].id
				assertSolvedMatchesReference(t, m)
				// A zoomed layout has exactly one leaf and no dividers.
				sl := Solve(m)
				if len(sl.Leaves) != 1 || len(sl.Dividers) != 0 {
					t.Fatalf("zoomed solve=%d leaves / %d dividers", len(sl.Leaves), len(sl.Dividers))
				}
			})
		}
	}
}

func TestSolvedDividersMatchSplitEntries(t *testing.T) {
	m := solveTestModel(120, 32, "nested", true, true)
	_, entries := refLayout(m, m.activeTab())
	var want []refEntry
	for _, entry := range entries {
		if entry.split != nil {
			want = append(want, entry)
		}
	}
	got := Solve(m).Dividers
	if len(got) != len(want) {
		t.Fatalf("dividers=%d, want %d", len(got), len(want))
	}
	for i, ref := range want {
		if got[i].Split != ref.split || got[i].Boundary != ref.boundary || got[i].Rect != ref.card {
			t.Fatalf("divider[%d]=%+v, want split=%d boundary=%+v rect=%+v",
				i, got[i], ref.split.seq, ref.boundary, ref.card)
		}
	}
	// The compatibility splitEntries wrapper must expose the same boundaries.
	old := m.splitEntries(m.activeTab())
	if len(old) != len(got) {
		t.Fatalf("splitEntries=%d, want %d", len(old), len(got))
	}
	for i := range got {
		if old[i].boundary != got[i].Boundary {
			t.Fatalf("splitEntries[%d] boundary=%+v, want %+v", i, old[i].boundary, got[i].Boundary)
		}
	}
}

// --------------------------------------------------------------- purity

func solvedTreeFingerprint(node treeNode) string {
	switch n := node.(type) {
	case nil:
		return "nil"
	case *leaf:
		if n.pane == nil {
			return "leaf(nil)"
		}
		return "leaf(" + n.pane.id + ")"
	case *split:
		return fmt.Sprintf("split(%s,%v,%d,%d,%+v,%s,%s)",
			n.orient, n.ratio, n.bias, n.seq, n.rect,
			solvedTreeFingerprint(n.a), solvedTreeFingerprint(n.b))
	}
	return "?"
}

func solvedGeometryFingerprint(m *model) string {
	var b strings.Builder
	fmt.Fprintf(&b, "size %d %d header=%v footer=%v\n", m.cols, m.rows, m.headerVisible, m.footerVisible)
	fmt.Fprintf(&b, "zoom=%q pickerTab=%d picker=%d\n", m.zoomPane, m.pickerTab, m.picker)
	for _, ws := range m.spaces {
		fmt.Fprintf(&b, "ws %q active=%d\n", ws.name, ws.active)
		for _, tab := range ws.tabs {
			fmt.Fprintf(&b, "tab %q %q focus=%d splitSeq=%d root=%s\n",
				tab.id, tab.title, tab.focus, tab.splitSeq, solvedTreeFingerprint(tab.root))
			for _, p := range tab.panes {
				fmt.Fprintf(&b, "pane %q %q %q %+v\n", p.id, p.title, p.sourceID, p.layout)
			}
		}
	}
	for _, f := range m.floatings {
		fmt.Fprintf(&b, "float %q %d %d %d %d collapsed=%v\n", f.id, f.x, f.y, f.w, f.h, f.collapsed)
	}
	return b.String()
}

func TestSolveIsPure(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	m.overlay = overlayPicker
	// Deliberately out of range: Solve must not clamp it (overlayRows uses the
	// read-only picker helpers so the model stays untouched).
	m.pickerTab = 999

	before := solvedGeometryFingerprint(m)
	_ = Solve(m)
	after := solvedGeometryFingerprint(m)
	if before != after {
		t.Fatalf("Solve mutated the model:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// --------------------------------------------------------------- drag

func TestDividerDragUsesOneBasedPointer(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	runCmd(t, m, m.splitPane("row"))

	sl := Solve(m)
	if len(sl.Dividers) != 1 {
		t.Fatalf("dividers=%d", len(sl.Dividers))
	}
	divider := sl.Dividers[0]
	if divider.Boundary.x != 60 {
		t.Fatalf("boundary.x=%d, want 60", divider.Boundary.x)
	}
	sp := divider.Split
	node := "divider:" + divider.TabID + ":" + strconv.Itoa(sp.seq)
	// Press exactly on the boundary cell (1-based), then drag to X=71.
	m.onMouse(&pb.MouseEvent{Action: "press", Node: node, X: int32(divider.Boundary.x + 1), Y: int32(divider.Boundary.y + 1)})
	m.onMouse(&pb.MouseEvent{Action: "drag", X: 71, Y: int32(divider.Boundary.y + 1)})

	got := sp.splitFirstExtent(divider.Rect.w)
	if got != 70 {
		t.Fatalf("dragged first extent=%d, want 70 (1-based X=71 minus 1)", got)
	}
	if got == 71 || got == 73 {
		t.Fatalf("drag used a 1-based/offset pointer: %d", got)
	}
	m.onMouse(&pb.MouseEvent{Action: "release"})
}

func TestDividerDragRemembersGrabOffset(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	runCmd(t, m, m.splitPane("row"))

	divider := Solve(m).Dividers[0]
	sp := divider.Split
	initial := sp.splitFirstExtent(divider.Rect.w)
	node := "divider:" + divider.TabID + ":" + strconv.Itoa(sp.seq)
	// Grab one cell right of the boundary; the divider must ride with the
	// pointer instead of snapping its first extent to the pointer cell.
	pressX := divider.Boundary.x + 2
	m.onMouse(&pb.MouseEvent{Action: "press", Node: node, X: int32(pressX), Y: int32(divider.Boundary.y + 1)})
	m.onMouse(&pb.MouseEvent{Action: "drag", X: int32(pressX + 5), Y: int32(divider.Boundary.y + 1)})

	got := sp.splitFirstExtent(divider.Rect.w)
	if got != initial+5 {
		t.Fatalf("dragged first extent=%d, want %d (grab offset must not snap)", got, initial+5)
	}
	m.onMouse(&pb.MouseEvent{Action: "release"})
}
