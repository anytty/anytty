package endpointhost

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
	"unicode/utf16"
)

func TestInputIsStale(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000)
	fresh := fmt.Sprintf(`{"type":"pointer","sentAt":%d}`, now.Add(-100*time.Millisecond).UnixMilli())
	if inputIsStale([]byte(fresh), now) {
		t.Fatal("fresh input was marked stale")
	}
	old := fmt.Sprintf(`{"type":"pointer","sentAt":%d}`, now.Add(-inputMaxAge-time.Second).UnixMilli())
	if !inputIsStale([]byte(old), now) {
		t.Fatal("expired input was accepted")
	}
	if inputIsStale([]byte(`{"type":"pointer"}`), now) {
		t.Fatal("missing timestamp was marked stale")
	}
	// A badly skewed wall clock must not disable the input path.
	skewed := fmt.Sprintf(`{"type":"pointer","sentAt":%d}`, now.Add(-time.Hour).UnixMilli())
	if inputIsStale([]byte(skewed), now) {
		t.Fatal("implausible clock skew was treated as stale")
	}
}

func TestInputStalenessFilterHandlesClockSkewAndHighRTT(t *testing.T) {
	var filter inputStalenessFilter
	baseHost := time.UnixMilli(1_700_000_000_000)
	// Host clock is 5s ahead of client clock and link has 300ms steady latency.
	clientAt := func(offset time.Duration) []byte {
		return []byte(fmt.Sprintf(`{"type":"pointer","sentAt":%d}`, baseHost.Add(-5*time.Second+offset).UnixMilli()))
	}
	if filter.isStale(clientAt(0), baseHost.Add(300*time.Millisecond)) {
		t.Fatal("first packet with 5s clock skew was dropped")
	}
	if filter.isStale(clientAt(200*time.Millisecond), baseHost.Add(600*time.Millisecond)) {
		t.Fatal("normal high-RTT packet was dropped")
	}
	// A 3.5s stall burst above baseline must still be dropped as stale.
	if !filter.isStale(clientAt(500*time.Millisecond), baseHost.Add(4300*time.Millisecond)) {
		t.Fatal("stalled input burst was not dropped")
	}
}

func TestPointerTransitionReleasesHeldButton(t *testing.T) {
	rightDown := desktopInputEvent{Type: "pointer", X: 0.5, Y: 0.5, Button: "right", Down: true}
	action, button := pointerTransition(rightDown, pointerState{})
	if action != pointerDown || button != 1 {
		t.Fatalf("right down = (%v,%d), want down/right", action, button)
	}

	move := desktopInputEvent{Type: "pointer", X: 0.6, Y: 0.5, Move: true}
	action, button = pointerTransition(move, pointerState{down: true, button: 1})
	if action != pointerDrag || button != 1 {
		t.Fatalf("drag = (%v,%d), want drag/right", action, button)
	}

	// The Flutter client's release may carry the default "left" button; the
	// host must still release the right button that is actually held.
	up := desktopInputEvent{Type: "pointer", X: 0.6, Y: 0.5}
	action, button = pointerTransition(up, pointerState{down: true, button: 1})
	if action != pointerUp || button != 1 {
		t.Fatalf("up = (%v,%d), want up/right", action, button)
	}
}

func TestKeyInjectorTypesUnicodeAndMapsShortcuts(t *testing.T) {
	injector := newKeyInjector()

	plain := desktopInputEvent{Type: "key", KeyCode: 0x04, Down: true, Text: "a"}
	plan := injector.plan(plain)
	if plan.text != "a" || plan.post {
		t.Fatalf("plain key plan = %+v, want unicode text", plan)
	}
	repeat := injector.plan(desktopInputEvent{Type: "key", KeyCode: 0x04, Down: true})
	if repeat.post || repeat.text != "" {
		t.Fatalf("repeat without a character plan = %+v, want no duplicate key", repeat)
	}
	if up := injector.plan(desktopInputEvent{Type: "key", KeyCode: 0x04}); up.post || up.text != "" {
		t.Fatalf("text key up plan = %+v, want no event", up)
	}

	backspace := desktopInputEvent{Type: "key", KeyCode: 0x2A, Down: true, Text: "\b"}
	backspacePlan := injector.plan(backspace)
	if !backspacePlan.post || backspacePlan.keyCode != 0x33 || backspacePlan.text != "" {
		t.Fatalf("backspace plan = %+v, want the macOS delete key code", backspacePlan)
	}
	_ = injector.plan(desktopInputEvent{Type: "key", KeyCode: 0x2A})

	// Command down, then C: both use macOS virtual key codes with the command
	// flag so Cmd+C reaches the host as a shortcut, not as the letter "c".
	commandDown := injector.plan(desktopInputEvent{
		Type: "key", KeyCode: hidLeftGUI, Down: true,
	})
	if !commandDown.post || commandDown.keyCode != 0x37 || commandDown.flags&cgEventFlagMaskCommand == 0 {
		t.Fatalf("command down = %+v", commandDown)
	}
	cDown := injector.plan(desktopInputEvent{
		Type: "key", KeyCode: 0x06, Down: true, Text: "c",
	})
	if !cDown.post || cDown.keyCode != 0x08 || cDown.flags&cgEventFlagMaskCommand == 0 {
		t.Fatalf("cmd+c down = %+v", cDown)
	}
	cUp := injector.plan(desktopInputEvent{Type: "key", KeyCode: 0x06})
	if !cUp.post || cUp.down || cUp.keyCode != 0x08 {
		t.Fatalf("cmd+c up = %+v", cUp)
	}
	commandUp := injector.plan(desktopInputEvent{Type: "key", KeyCode: hidLeftGUI})
	if !commandUp.post || commandUp.flags&cgEventFlagMaskCommand != 0 {
		t.Fatalf("command up = %+v", commandUp)
	}
}

func TestKeyInjectorReleasesHeldKeys(t *testing.T) {
	injector := newKeyInjector()
	_ = injector.plan(desktopInputEvent{Type: "key", KeyCode: hidLeftControl, Down: true})
	_ = injector.plan(desktopInputEvent{Type: "key", KeyCode: 0x4F, Down: true}) // Right arrow
	plans := injector.releaseAll()
	if len(plans) != 2 {
		t.Fatalf("releaseAll returned %d plans, want 2", len(plans))
	}
	for _, plan := range plans {
		if !plan.post || plan.down || plan.flags != 0 {
			t.Fatalf("release plan = %+v, want a key up with no flags", plan)
		}
	}
	if injector.modifiers.hasShortcut() || len(injector.pressed) != 0 || len(injector.pressedModifier) != 0 {
		t.Fatal("releaseAll did not clear the injector state")
	}
}

func TestModifierStateTracksBothSides(t *testing.T) {
	var state modifierState
	state.apply(cgEventFlagMaskShift, true)
	state.apply(cgEventFlagMaskShift, true)
	state.apply(cgEventFlagMaskShift, false)
	if state.flags()&cgEventFlagMaskShift == 0 {
		t.Fatal("releasing one shift key cleared the other shift key")
	}
	state.apply(cgEventFlagMaskShift, false)
	if state.flags() != 0 {
		t.Fatalf("modifier flags = %#x, want 0", state.flags())
	}
	state.apply(cgEventFlagMaskControl, true)
	state.apply(cgEventFlagMaskAlternate, true)
	if !state.hasShortcut() {
		t.Fatal("control/option must count as shortcut modifiers")
	}
}

func TestMacVirtualKeycodeCoverage(t *testing.T) {
	cases := map[uint32]uint16{
		0x04:        0x00, // A
		0x1D:        0x06, // Z
		0x14:        0x0C, // Q
		0x28:        0x24, // Return
		0x29:        0x35, // Escape
		0x4F:        0x7C, // Right
		0x50:        0x7B, // Left
		0x51:        0x7D, // Down
		0x52:        0x7E, // Up
		0x3A:        0x7A, // F1
		0x45:        0x6F, // F12
		hidLeftGUI:  0x37,
		hidRightGUI: 0x36,
	}
	for usage, want := range cases {
		got, ok := macVirtualKeycode(usage)
		if !ok || got != want {
			t.Fatalf("macVirtualKeycode(%#x) = %#x,%v, want %#x", usage, got, ok, want)
		}
	}
	if _, ok := macVirtualKeycode(0xFFFF); ok {
		t.Fatal("unmapped usage must not resolve")
	}
}

func TestUTF16ChunksDoNotSplitSurrogatePairs(t *testing.T) {
	text := "1234567890123456789😀tail"
	chunks := utf16Chunks(text, 20)
	if len(chunks) == 0 {
		t.Fatal("no chunks")
	}
	var joined []uint16
	for _, chunk := range chunks {
		if len(chunk) > 20 {
			t.Fatalf("chunk has %d UTF-16 units, want <= 20", len(chunk))
		}
		if len(chunk) > 0 {
			last := chunk[len(chunk)-1]
			if last >= 0xD800 && last <= 0xDBFF {
				t.Fatalf("chunk ends with a lone high surrogate: %#x", last)
			}
		}
		joined = append(joined, chunk...)
	}
	if !reflect.DeepEqual(joined, utf16.Encode([]rune(text))) {
		t.Fatal("chunks did not preserve the original UTF-16 text")
	}
}

func TestScrollPixels(t *testing.T) {
	if got := scrollPixels(120); got != -120 {
		t.Fatalf("scrollPixels(120) = %d, want -120", got)
	}
	if got := scrollPixels(-45); got != 45 {
		t.Fatalf("scrollPixels(-45) = %d, want 45", got)
	}
	if got := scrollPixels(math.Inf(1)); got != math.MinInt32 {
		t.Fatalf("scrollPixels(+Inf) = %d, want MinInt32", got)
	}
	if got := scrollPixels(0); got != 0 {
		t.Fatalf("scrollPixels(0) = %d, want 0", got)
	}
}

func TestParseDesktopInput(t *testing.T) {
	event, err := parseDesktopInput([]byte(`{"type":"key","keyCode":4,"down":true,"text":"a"}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if event.Type != "key" || event.KeyCode != 4 || !event.Down || event.Text != "a" {
		t.Fatalf("parsed = %+v", event)
	}
	if _, err := parseDesktopInput([]byte("not json")); err == nil {
		t.Fatal("invalid JSON must fail")
	}
}

func TestTrackpadPhaseMapping(t *testing.T) {
	cases := []struct {
		name             string
		phase            string
		scroll, momentum int
		gesture          int
	}{
		{"began", "began", 1, 0, 1},
		{"changed", "changed", 2, 0, 2},
		{"ended", "ended", 4, 0, 4},
		{"cancelled", "cancelled", 8, 0, 8},
		{"momentum began", "momentumBegan", 0, 1, 0},
		{"momentum changed", "momentumChanged", 0, 2, 0},
		{"momentum ended", "momentumEnded", 0, 3, 0},
		{"unknown", "nope", 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scroll, momentum := scrollPhase(tc.phase)
			if scroll != tc.scroll || momentum != tc.momentum {
				t.Fatalf("scrollPhase(%q) = (%d,%d), want (%d,%d)", tc.phase, scroll, momentum, tc.scroll, tc.momentum)
			}
			if got := gesturePhase(tc.phase); got != tc.gesture {
				t.Fatalf("gesturePhase(%q) = %d, want %d", tc.phase, got, tc.gesture)
			}
		})
	}
}

func TestDockSwipeAxisMapping(t *testing.T) {
	for name, want := range map[string]int{
		"horizontal": 1,
		"vertical":   2,
		"pinch":      3,
		"":           0,
		"unknown":    0,
	} {
		if got := dockSwipeAxis(name); got != want {
			t.Fatalf("dockSwipeAxis(%q) = %d, want %d", name, got, want)
		}
	}
}

func TestTrackpadEventParses(t *testing.T) {
	event, err := parseDesktopInput([]byte(`{
		"type":"trackpad","gesture":"dockSwipe","phase":"changed",
		"x":0.5,"y":0.5,"axis":"vertical","progress":0.12,
		"dx":1.5,"dy":-2.5,"magnification":0.1,"rotation":3
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if event.Type != "trackpad" || event.Gesture != "dockSwipe" ||
		event.Phase != "changed" || event.Axis != "vertical" ||
		event.Progress != 0.12 || event.DX != 1.5 || event.DY != -2.5 ||
		event.Magnification != 0.1 || event.Rotation != 3 {
		t.Fatalf("unexpected parsed event: %+v", event)
	}
}

func TestClickStateDefaultsToOne(t *testing.T) {
	if got := clickState(0); got != 1 {
		t.Fatalf("clickState(0) = %d, want 1", got)
	}
	if got := clickState(3); got != 3 {
		t.Fatalf("clickState(3) = %d, want 3", got)
	}
}

func TestSplitTextForInjectionHandlesVoiceNewlinesAndTabs(t *testing.T) {
	got := splitTextForInjection("你好，世界\r\n第二行\t测试😀\n")
	want := []textInjectionSegment{
		{text: "你好，世界"},
		{macKeyCode: 0x24},
		{text: "第二行"},
		{macKeyCode: 0x30},
		{text: "测试😀"},
		{macKeyCode: 0x24},
	}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("seg[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}
