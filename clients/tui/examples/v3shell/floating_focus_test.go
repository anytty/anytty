package main

import (
	"strings"
	"testing"

	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// TestAttachTargetPrefersActiveFloatInLiveMode pins the picker target after a
// float has been raised in the live scene: reopening the global terminal picker
// must attach into the float, not the tiled pane behind it.
func TestAttachTargetPrefersActiveFloatInLiveMode(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	f := m.activeFloating()
	if f == nil {
		t.Fatal("float not created")
	}
	m.mode = modeLive
	m.openPicker()
	if got := m.attachTarget(); got != f.pane {
		t.Fatalf("picker target in live mode = %p, want the float pane %p", got, f.pane)
	}

	// Close and reopen the picker: the active float must stay the target.
	m.overlay = ""
	m.mode = modeLive
	m.openPicker()
	if got := m.attachTarget(); got != f.pane {
		t.Fatalf("picker target after reopen = %p, want the float pane %p", got, f.pane)
	}
}

// TestFloatFrameClickFocusesWindow pins the full-frame hit: a press on the
// float body/border (not only its title) activates the window and returns the
// scene to live input, so the tiled pane behind cannot steal the focus.
func TestFloatFrameClickFocusesWindow(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	f := m.activeFloating()
	if f == nil {
		t.Fatal("float not created")
	}
	m.activeFloat = ""
	m.mode = modeLive

	var hit *pb.Box
	for _, box := range m.View().GetChildren() {
		if box.GetId() == "float:"+f.id+":focus" {
			hit = box
			break
		}
	}
	if hit == nil {
		t.Fatalf("view has no full-frame focus hit for %s", f.id)
	}
	m.onMouse(&pb.MouseEvent{
		Action: "press",
		Node:   "float:" + f.id + ":focus",
		X:      int32(f.x + 2),
		Y:      int32(f.y + 2),
	})
	if m.activeFloat != f.id {
		t.Fatalf("active float after body click = %q, want %q", m.activeFloat, f.id)
	}
	if m.mode != modeLive {
		t.Fatalf("mode after float click = %q, want live", m.mode)
	}
	if got := m.focusContentPane(); got != f.pane {
		t.Fatalf("focusContentPane after click = %p, want the float pane %p", got, f.pane)
	}

	m.openPicker()
	if got := m.attachTarget(); got != f.pane {
		t.Fatalf("picker target after float click = %p, want the float pane %p", got, f.pane)
	}
}

// TestTiledChromeDimsWhenFloatActive pins the visual focus split: with a float
// active, the tiled card loses the accent frame and its chrome is dimmed, while
// the float keeps the accent. The tiled app content itself is not dimmed, so
// the app around the window remains readable.
func TestTiledChromeDimsWhenFloatActive(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 || len(sl.Leaves) == 0 {
		t.Fatal("missing float or tiled leaf")
	}
	_, styles := m.rasterize(m.View())
	tiled := sl.Leaves[0].CardRect
	window := sl.Floats[0].FrameRect

	tiledStyle := styles[tiled.y][tiled.x]
	if strings.Contains(tiledStyle, colorPrimary) {
		t.Fatalf("tiled card still uses the active accent frame: %q", tiledStyle)
	}
	if !strings.Contains(tiledStyle, "dim") {
		t.Fatalf("tiled card chrome is not dimmed while a float is active: %q", tiledStyle)
	}
	floatStyle := styles[window.y][window.x]
	if !strings.Contains(floatStyle, colorPrimary) {
		t.Fatalf("float frame = %q, want the active accent", floatStyle)
	}

	// The tiled application content stays at full colour; only the chrome is
	// dimmed.
	content := sl.Leaves[0].ContentRect
	foundText := false
	for y := content.y; y < content.y+content.h && !foundText; y++ {
		for x := content.x; x < content.x+content.w; x++ {
			if rectHas(window, x, y) || strings.TrimSpace(styles[y][x]) == "" {
				continue
			}
			if strings.Contains(styles[y][x], "dim") {
				t.Fatalf("tiled app content at (%d,%d) was dimmed: %q", x, y, styles[y][x])
			}
			foundText = true
			break
		}
	}
	if !foundText {
		t.Fatal("no tiled app content style to inspect")
	}
}
