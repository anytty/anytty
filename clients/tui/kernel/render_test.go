package kernel

import (
	"reflect"
	"strings"
	"testing"
)

// TestRenderContentUsesFullRect pins the M1 semantics: the content area is
// the full box rect, with no border inset of any kind.
func TestRenderContentUsesFullRect(t *testing.T) {
	root := &Node{ID: "root", Content: &Content{Lines: []string{"ab", "cd"}}}
	f := Layout(root, 5, 3)
	want := []Line{
		{X: 0, Y: 0, Text: "ab"},
		{X: 0, Y: 1, Text: "cd"},
	}
	if len(f.Lines) != len(want) {
		t.Fatalf("lines = %v, want %v", f.Lines, want)
	}
	for i, line := range f.Lines {
		if line != want[i] {
			t.Fatalf("line %d = %+v, want %+v", i, line, want[i])
		}
	}
}

func TestRenderContentClippedToRect(t *testing.T) {
	root := &Node{ID: "root", Content: &Content{Lines: []string{"你好世界", "toolong"}}}
	f := Layout(root, 6, 4)
	want := map[int]string{0: "你好世", 1: "toolon"}
	for y, text := range want {
		found := false
		for _, line := range f.Lines {
			if line.Y != y || line.X != 0 {
				continue
			}
			found = true
			if line.Text != text {
				t.Fatalf("line %d = %q, want %q", y, line.Text, text)
			}
			if DisplayWidth(line.Text) > 6 {
				t.Fatalf("line %d wider than rect: %q", y, line.Text)
			}
		}
		if !found {
			t.Fatalf("missing rendered line at Y=%d in %v", y, f.Lines)
		}
	}
}

func TestRenderContentHeightClipped(t *testing.T) {
	root := &Node{ID: "root", Content: &Content{Lines: []string{"a", "b", "c"}}}
	f := Layout(root, 5, 2)
	rendered := 0
	for _, line := range f.Lines {
		if line.X == 0 && line.Text != "" {
			rendered++
		}
	}
	if rendered != 2 {
		t.Fatalf("rendered content lines = %d, want 2 (%v)", rendered, f.Lines)
	}
}

func TestRenderDegenerateRectKeepsTextClipping(t *testing.T) {
	t.Run("one column", func(t *testing.T) {
		f := Layout(&Node{ID: "root", Content: &Content{Lines: []string{"ab", "cd", "ef"}}}, 1, 3)
		if len(f.Lines) != 3 {
			t.Fatalf("lines = %v, want 3 single-cell runs", f.Lines)
		}
		for _, line := range f.Lines {
			if line.Text != "a" && line.Text != "c" && line.Text != "e" {
				t.Fatalf("line = %q, want one cell of content", line.Text)
			}
		}
	})
	t.Run("one row", func(t *testing.T) {
		f := Layout(&Node{ID: "root", Content: &Content{Lines: []string{"abc", "def"}}}, 5, 1)
		if len(f.Lines) != 1 || f.Lines[0].Text != "abc" {
			t.Fatalf("lines = %v, want only the first content row", f.Lines)
		}
	})
}

func TestRenderNoANSIBytes(t *testing.T) {
	root := &Node{
		ID:      "root",
		Style:   "fg:#ffffff;bold",
		Content: &Content{Lines: []string{"你好", "world"}},
		Cursor:  &Cursor{Row: 0, Col: 1, Shape: "block"},
		Children: []Node{
			{ID: "p", Pos: &Pos{X: 1, Y: 1}, Content: &Content{Lines: []string{"x"}}},
		},
	}
	f := Layout(root, 12, 6)
	var walk func(Frame)
	walk = func(frame Frame) {
		for _, line := range frame.Lines {
			if strings.ContainsRune(line.Text, '\x1b') || strings.ContainsRune(line.Style, '\x1b') {
				t.Fatalf("ANSI escape found in line %+v", line)
			}
		}
		for _, overlay := range frame.OverlayFrames {
			walk(overlay)
		}
	}
	walk(f)
}

func TestRenderStyleIsOpaque(t *testing.T) {
	root := &Node{ID: "root", Style: "status", Content: &Content{Lines: []string{"x"}}}
	f := Layout(root, 8, 3)
	if len(f.Lines) == 0 {
		t.Fatal("no lines rendered")
	}
	for _, line := range f.Lines {
		if line.Style != "status" {
			t.Fatalf("line style = %q, want the opaque status style", line.Style)
		}
	}
}

func TestRenderExplicitStylePassesThrough(t *testing.T) {
	root := &Node{ID: "root", Style: "fg:#a78bfa;bg:#161823;bold", Content: &Content{Lines: []string{"x"}}}
	f := Layout(root, 8, 3)
	if len(f.Lines) != 1 || f.Lines[0].Style != "fg:#a78bfa;bg:#161823;bold" {
		t.Fatalf("lines = %+v, want the explicit style untouched", f.Lines)
	}
}

// TestFramePaintsMatchLegacyLayers pins the ordered paint stream: one OpFill
// from chrome.background comes first, then the node's own OpText rows, and a
// Pos subtree stays in its own overlay frame. The derived Lines/Backgrounds
// must be byte-for-byte the fields the pre-Paint renderer produced.
func TestFramePaintsMatchLegacyLayers(t *testing.T) {
	root := &Node{ID: "root", Children: []Node{
		{ID: "pane", Size: Size{Width: 4, Height: 2}, Content: &Content{
			Text:  "ab\ncd",
			Props: map[string]string{"chrome.background": "bg"},
		}, Children: []Node{
			{ID: "pop", Pos: &Pos{X: 1, Y: 0}, Size: Size{Width: 3, Height: 1}, Content: &Content{Text: "xy"}},
		}},
	}}
	f := Layout(root, 4, 2)
	if len(f.OverlayFrames) != 1 {
		t.Fatalf("OverlayFrames = %d, want 1", len(f.OverlayFrames))
	}
	rect := Rect{X: 0, Y: 0, Width: 4, Height: 2}
	wantPaints := []Paint{
		{Clip: rect, Op: OpFill, Glyph: "\u00b7", Style: "bg"},
		{Clip: rect, Op: OpText, X: 0, Y: 0, Text: "ab"},
		{Clip: rect, Op: OpText, X: 0, Y: 1, Text: "cd"},
	}
	if !reflect.DeepEqual(f.Paints, wantPaints) {
		t.Fatalf("Paints =\n%+v\nwant\n%+v", f.Paints, wantPaints)
	}
	wantBackgrounds := []Line{
		{X: 0, Y: 0, Text: "\u00b7\u00b7\u00b7\u00b7", Style: "bg"},
		{X: 0, Y: 1, Text: "\u00b7\u00b7\u00b7\u00b7", Style: "bg"},
	}
	if !reflect.DeepEqual(f.Backgrounds, wantBackgrounds) {
		t.Fatalf("derived Backgrounds =\n%+v\nwant\n%+v", f.Backgrounds, wantBackgrounds)
	}
	wantLines := []Line{
		{X: 0, Y: 0, Text: "ab"},
		{X: 0, Y: 1, Text: "cd"},
	}
	if !reflect.DeepEqual(f.Lines, wantLines) {
		t.Fatalf("derived Lines =\n%+v\nwant\n%+v", f.Lines, wantLines)
	}
	if got := f.OverlayFrames[0].Paints; len(got) != 1 || got[0].Op != OpText || got[0].Text != "xy" {
		t.Fatalf("overlay paints = %+v, want one OpText xy", got)
	}
}

// TestChromeFillProps pins the explicit fill instruction: chrome.fill emits one
// OpFill with chrome.fill.glyph resolved to a one-cell glyph, and it wins over
// the legacy chrome.background so the rectangle is never filled twice.
func TestChromeFillProps(t *testing.T) {
	tests := []struct {
		name  string
		props map[string]string
		style string
		glyph string
	}{
		{"fill default dot", map[string]string{"chrome.fill": "bg"}, "bg", "\u00b7"},
		{"fill space", map[string]string{"chrome.fill": "bg", "chrome.fill.glyph": "space"}, "bg", " "},
		{"fill default background", map[string]string{"chrome.fill": "default", "chrome.fill.glyph": "space"}, "", " "},
		{"fill default background dot", map[string]string{"chrome.fill": "default"}, "", "\u00b7"},
		{"fill dot", map[string]string{"chrome.fill": "bg", "chrome.fill.glyph": "dot"}, "bg", "\u00b7"},
		{"fill custom glyph", map[string]string{"chrome.fill": "bg", "chrome.fill.glyph": "x"}, "bg", "x"},
		{"fill wide glyph falls back", map[string]string{"chrome.fill": "bg", "chrome.fill.glyph": "\u4f60"}, "bg", "\u00b7"},
		{"fill wins over background", map[string]string{"chrome.fill": "fill-bg", "chrome.background": "old-bg"}, "fill-bg", "\u00b7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := &Node{ID: "root", Content: &Content{Props: tt.props}}
			f := Layout(root, 3, 2)
			if len(f.Paints) != 1 {
				t.Fatalf("Paints = %+v, want exactly one fill", f.Paints)
			}
			paint := f.Paints[0]
			if paint.Op != OpFill || paint.Style != tt.style || paint.Glyph != tt.glyph {
				t.Fatalf("paint = %+v, want OpFill style %q glyph %q", paint, tt.style, tt.glyph)
			}
			if paint.Clip != (Rect{Width: 3, Height: 2}) {
				t.Fatalf("clip = %v, want the whole box", paint.Clip)
			}
		})
	}
}

// TestChromeFillDefaultStaysOpaque pins the "default" fill semantics: it emits
// an OpFill with an empty style (compositor TokenDefault) that still occupies
// the whole rect, so the derived legacy Backgrounds are present and unstyled.
func TestChromeFillDefaultStaysOpaque(t *testing.T) {
	root := &Node{ID: "root", Content: &Content{Props: map[string]string{
		"chrome.fill": "default", "chrome.fill.glyph": "space",
	}}}
	f := Layout(root, 2, 2)
	if len(f.Paints) != 1 || f.Paints[0].Op != OpFill || f.Paints[0].Style != "" || f.Paints[0].Glyph != " " {
		t.Fatalf("paints = %+v, want one unstyled space OpFill", f.Paints)
	}
	if len(f.Backgrounds) != 2 {
		t.Fatalf("backgrounds = %+v, want one derived row per fill row", f.Backgrounds)
	}
	for _, line := range f.Backgrounds {
		if line.Text != "  " || line.Style != "" {
			t.Fatalf("background line = %+v, want two unstyled spaces", line)
		}
	}
}
