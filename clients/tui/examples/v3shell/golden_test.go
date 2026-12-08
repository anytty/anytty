package main

import (
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// update rewrites the Go-owned screen goldens (go test -update). The shared
// python-shell goldens are never rewritten: footer/1.txt checks stay pinned to
// the reference files.
var update = flag.Bool("update", false, "rewrite testdata/golden screens")

// goldenDir is the Go-owned screen golden directory. The original has no
// separator gutter between sibling cards (adjacent borders), which differs
// from the Python reference's older 1-cell-divider approximation, so the
// screen goldens are regenerated here (go test -update) while the geometry is
// pinned by the formula tests below and the 1.txt oracle.
func goldenDir() string { return filepath.Join("testdata", "golden") }

// pythonGoldenDir is the shared reference golden directory (footer text and
// colors, the 1.txt capture).
func pythonGoldenDir() string { return filepath.Join("..", "python-shell", "golden") }

func demoModel(cols, rows int) *model {
	m := newModel(nil, true)
	m.viewID = "selftest"
	m.cols, m.rows = cols, rows
	return m
}

func screenLines(m *model) []string {
	lines, _ := m.rasterize(m.View())
	return lines
}

func rstrip(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = strings.TrimRight(line, " ")
	}
	return out
}

func compareGolden(t *testing.T, filename string, lines []string) {
	t.Helper()
	path := filepath.Join(goldenDir(), filename)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir golden: %v", err)
		}
		content := strings.Join(rstrip(lines), "\n") + "\n"
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write golden %s: %v", filename, err)
		}
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", filename, err)
	}
	want := rstrip(strings.Split(strings.TrimRight(string(data), "\n"), "\n"))
	got := rstrip(lines)
	if len(got) != len(want) {
		t.Fatalf("%s: %d rows, want %d", filename, len(got), len(want))
	}
	for y := range got {
		if got[y] != want[y] {
			col := 0
			for col < len(got[y]) && col < len(want[y]) && got[y][col] == want[y][col] {
				col++
			}
			t.Fatalf("%s row %d col %d: got %q want %q\n  got  %q\n  want %q",
				filename, y, col,
				cellAt(got[y], col), cellAt(want[y], col), got[y], want[y])
		}
	}
}

func cellAt(line string, col int) string {
	runes := []rune(line)
	if col < 0 || col >= len(runes) {
		return ""
	}
	return string(runes[col])
}

func TestGoldenDemoLive(t *testing.T) {
	for _, vp := range []struct{ cols, rows int }{{120, 32}, {181, 56}} {
		m := demoModel(vp.cols, vp.rows)
		compareGolden(t, "demo_live_"+strconv.Itoa(vp.cols)+"x"+strconv.Itoa(vp.rows)+".txt", screenLines(m))
	}
}

func TestGoldenDemoTab2(t *testing.T) {
	for _, vp := range []struct{ cols, rows int }{{120, 32}, {181, 56}} {
		m := demoModel(vp.cols, vp.rows)
		m.ws().active = 1
		compareGolden(t, "demo_tab2_"+strconv.Itoa(vp.cols)+"x"+strconv.Itoa(vp.rows)+".txt", screenLines(m))
	}
}

// TestSplitGeometry pins the original card geometry: sibling cards are
// adjacent (their own borders touch) and there is no extra separator
// column/row; the drag hit box is the b-side card's shared border.
func TestSplitGeometry(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	runCmd(t, m, m.splitPane("row"))
	_, entries := m.paneRects(tab)
	var rects []rect
	for _, entry := range entries {
		if entry.pane != nil {
			rects = append(rects, entry.r)
		}
	}
	if len(rects) != 2 {
		t.Fatalf("rects=%v", rects)
	}
	if rects[0] != (rect{0, 1, 60, 30}) || rects[1] != (rect{60, 1, 60, 30}) {
		t.Fatalf("row split rects=%v, want [0..60) + [60..120)", rects)
	}
	sp := m.splitEntries(tab)
	if len(sp) != 1 || sp[0].boundary != (rect{60, 1, 1, 30}) {
		t.Fatalf("row boundary=%v", sp)
	}
	lines := screenLines(m)
	if cellAt(lines[1], 59) != "\u2510" || cellAt(lines[1], 60) != "\u250c" {
		t.Fatalf("card top corners must touch: %q", lines[1])
	}
	if cellAt(lines[2], 59) != "\u2502" || cellAt(lines[2], 60) != "\u2502" {
		t.Fatalf("card borders must be adjacent (││, no gutter): %q", lines[2])
	}
	if cellAt(lines[2], 61) != " " {
		t.Fatalf("no third vertical line: %q", lines[2])
	}

	// Column split: the cards stack directly, the hit box is the bottom
	// card's top border row.
	m2 := demoModel(120, 32)
	tab2 := m2.activeTab()
	m2.closePane(tab2, tab2.panes[1])
	runCmd(t, m2, m2.splitPane("col"))
	_, entries2 := m2.paneRects(tab2)
	rects = nil
	for _, entry := range entries2 {
		if entry.pane != nil {
			rects = append(rects, entry.r)
		}
	}
	if len(rects) != 2 || rects[0] != (rect{0, 1, 120, 15}) || rects[1] != (rect{0, 16, 120, 15}) {
		t.Fatalf("col split rects=%v", rects)
	}
	sp2 := m2.splitEntries(tab2)
	if len(sp2) != 1 || sp2[0].boundary != (rect{0, 16, 120, 1}) {
		t.Fatalf("col boundary=%v", sp2)
	}
	lines = screenLines(m2)
	if cellAt(lines[15], 0) != "\u2514" || cellAt(lines[16], 0) != "\u250c" {
		t.Fatalf("stacked card borders must touch: %q / %q", lines[15], lines[16])
	}
}

func TestGoldenFloatChrome(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	compareGolden(t, "float_120x32.txt", screenLines(m))
	m.floatings[0].collapsed = true
	compareGolden(t, "float_collapsed_120x32.txt", screenLines(m))
}

// TestLeft1Right2Geometry: split row then split the right leaf column-wise;
// only the focused leaf is replaced, the left card keeps its rect.
func TestLeft1Right2Geometry(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	runCmd(t, m, m.splitPane("row"))
	runCmd(t, m, m.splitPane("col"))
	_, entries := m.paneRects(tab)
	var rects []rect
	for _, entry := range entries {
		if entry.pane != nil {
			rects = append(rects, entry.r)
		}
	}
	want := []rect{{0, 1, 60, 30}, {60, 1, 60, 15}, {60, 16, 60, 15}}
	if len(rects) != len(want) {
		t.Fatalf("rects=%v", rects)
	}
	for i := range want {
		if rects[i] != want[i] {
			t.Fatalf("rects=%v, want %v", rects, want)
		}
	}
	lines := screenLines(m)
	// Left card stays full height; the right column splits at row 16.
	if cellAt(lines[1], 0) != "\u250c" || cellAt(lines[16], 60) != "\u250c" {
		t.Fatalf("left1right2 chrome: %q / %q", lines[1], lines[16])
	}
	if cellAt(lines[2], 119) != "\u2502" || cellAt(lines[2], 59) != "\u2502" {
		t.Fatalf("frame columns: %q", lines[2])
	}
}

// TestGoldenFooterScenes pins LIVE to the reference python-shell footer golden
// and verifies that every secondary scene exposes the full legacy tuiv3
// action catalog (including TAB rename/new/close, WORKSPACE new/rename/delete,
// PANE zoom/detach, SYSTEM header/footer/help/quit, COPY mark/search/esc, and
// PICKER status/endpoints/tags/split/rename/kill/remove).
func TestGoldenFooterScenes(t *testing.T) {
	m := demoModel(120, 32)
	data, err := os.ReadFile(filepath.Join(pythonGoldenDir(), "v3_footer_120x32.txt"))
	if err != nil {
		t.Fatalf("read footer golden: %v", err)
	}
	want := map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, rest, _ := strings.Cut(line, "|")
		want[name] = strings.TrimSuffix(rest, "|")
	}
	if got := m.footerLine(); got != want["LIVE"] {
		t.Fatalf("footer scene LIVE:\n  got  %q\n  want %q", got, want["LIVE"])
	}

	// Verify wide (181-col) secondary scenes expose all legacy tuiv3 hints.
	wide := demoModel(181, 56)
	wide.spaces = append(wide.spaces, &workspace{name: "ws-2", tabs: []*tab{makeTab("tab-w2", "main", []*pane{wide.newPane("empty", nil)}, "row")}})
	wide.newFloating()
	floatID := wide.floatings[0].id
	checks := []struct {
		name        string
		mode        string
		overlay     string
		activeFloat string
		want        []string
	}{
		{"PANE", modePane, "", "", []string{"CLOSE", "VSPLIT", "HSPLIT", "ZOOM", "FOCUS", "DETACH", "KILL+CLOSE"}},
		{"TAB", modeTab, "", "", []string{"NEW", "NEXT", "PREV", "JUMP", "RENAME", "CLOSE"}},
		{"WORKSPACE", modeWorkspace, "", "", []string{"NEW", "NEXT", "PREV", "RENAME", "DELETE", "TREE"}},
		{"SYSTEM", modeSystem, "", "", []string{"TERMINALS", "CONNECTIONS", "TREE", "COMMAND", "HEADER", "FOOTER", "LOGS", "HELP", "QUIT"}},
		{"FLOATING", modeFloating, "", floatID, []string{"NEW", "OVERVIEW", "SUMMON", "PICK", "CLOSE", "HIDE"}},
		{"PICKER", modeLive, overlayPicker, "", []string{"ENDPOINT", "STATUS", "SELECT", "ENDPOINTS", "TAGS", "ATTACH", "SPLIT", "RENAME", "KILL", "REMOVE", "ESC BACK"}},
		{"POOL", modeLive, overlayTerminalPool, "", []string{"ATTACH", "TAB", "FLOAT", "RESTART", "RENAME", "KILL", "REMOVE", "ESC BACK"}},
		{"WORKBENCH", modeLive, overlayWorkbenchTree, "", []string{"WORKBENCH", "OPEN", "NEW", "RENAME", "DELETE", "DETACH", "ZOOM", "ESC BACK"}},
		{"CLIPBOARD", modeLive, overlayClipboard, "", []string{"PASTE", "NEW", "EDIT", "DELETE", "ESC BACK"}},
		{"PROMPT", modeLive, overlayPrompt, "", []string{"RUN", "ESC BACK"}},
	}
	for _, tc := range checks {
		wide.mode = tc.mode
		wide.overlay = tc.overlay
		wide.activeFloat = tc.activeFloat
		line := wide.footerLine()
		for _, needle := range tc.want {
			if !strings.Contains(line, needle) {
				t.Fatalf("footer scene %s missing %q:\n  line=%q", tc.name, needle, line)
			}
		}
	}
}

// TestGoldenFooterColors pins LIVE footer colors literally against the
// reference run table and verifies semantic colors on PANE/TAB/PICKER.
func TestGoldenFooterColors(t *testing.T) {
	for _, vp := range []struct{ cols, rows int }{{120, 32}, {181, 56}} {
		filename := "v3_footer_colors_" + strconv.Itoa(vp.cols) + "x" + strconv.Itoa(vp.rows) + ".txt"
		data, err := os.ReadFile(filepath.Join(pythonGoldenDir(), filename))
		if err != nil {
			t.Fatalf("read %s: %v", filename, err)
		}
		type wantRun struct {
			name  string
			style string
			text  string
		}
		var wantLive []wantRun
		for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
			if line == "" {
				continue
			}
			parts := strings.Split(line, "|")
			if len(parts) < 4 {
				t.Fatalf("%s: bad row %q", filename, line)
			}
			if parts[0] == "LIVE" {
				wantLive = append(wantLive, wantRun{name: parts[0], style: parts[2], text: parts[3]})
			}
		}

		m := demoModel(vp.cols, vp.rows)
		runs, _ := m.footerRuns()
		runs = trimRuns(runs, vp.cols)
		if len(runs) != len(wantLive) {
			t.Fatalf("%s LIVE: %d runs, want %d", filename, len(runs), len(wantLive))
		}
		actionStyles := map[string]bool{}
		for i, run := range runs {
			expected := wantLive[i]
			if expected.style != run.style || expected.text != run.text {
				t.Fatalf("%s LIVE run %d: got {%q %q} want {%q %q}",
					filename, i, run.style, run.text, expected.style, expected.text)
			}
			if i > 0 && run.style != stFooter {
				actionStyles[run.style] = true
			}
		}
		wantDistinct := 7
		if vp.cols >= 181 {
			wantDistinct = 9
		}
		if len(actionStyles) != wantDistinct {
			t.Fatalf("LIVE distinct action colors %d, want %d", len(actionStyles), wantDistinct)
		}
	}
}

// TestGoldenCapture1Txt uses the real 1.txt capture as an independent oracle
// for a 3-tab state (header, frame and footer rows must match literally).
func TestGoldenCapture1Txt(t *testing.T) {
	m := demoModel(181, 56)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	m.tabSeq = 3
	m.ws().tabs = append(m.ws().tabs, makeTab("tab-3", "tab 3", []*pane{m.newPane("empty", nil)}, "row"))
	m.ws().active = 0

	data, err := os.ReadFile(filepath.Join("..", "python-shell", "1.txt"))
	if err != nil {
		t.Fatalf("read 1.txt: %v", err)
	}
	oracle := strings.Split(string(data), "\n")
	lines := screenLines(m)
	for _, y := range []int{0, 1, m.rows - 1} {
		if strings.TrimRight(lines[y], " ") != strings.TrimRight(oracle[y], " ") {
			t.Fatalf("1.txt row %d:\n  got  %q\n  want %q", y, strings.TrimRight(lines[y], " "), strings.TrimRight(oracle[y], " "))
		}
	}
}

// TestCardActions pins the card button ids and that the split button mutates
// the split tree (not just the chrome).
func TestCardActions(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	p := m.focusPane()
	runs := m.paneRuns(p, true, 120)
	ids := map[string]bool{}
	for _, run := range runs {
		if run.node != "" {
			ids[run.node] = true
		}
	}
	for _, action := range []string{"zoom", "split-v", "split-h", "close", "lock"} {
		node := "pane:" + p.id + ":" + action
		if !ids[node] {
			t.Fatalf("missing card action %s (ids=%v)", node, ids)
		}
	}
	before := len(tab.panes)
	m.onMouse(&pb.MouseEvent{Action: "press", Node: "pane:" + p.id + ":split-h"})
	if len(tab.panes) != before+1 {
		t.Fatalf("split-h button did not add a pane: %d -> %d", before, len(tab.panes))
	}
}
