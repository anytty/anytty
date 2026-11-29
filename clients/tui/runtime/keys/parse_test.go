package keys

import (
	"strings"
	"testing"
	"time"
)

func TestParserFeedBasics(t *testing.T) {
	p := NewParser()
	events := p.Feed([]byte("hi\r\t\x7f\x11"))
	if len(events) != 6 {
		t.Fatalf("events = %d, want 6: %+v", len(events), events)
	}
	if Name(events[0]) != "h" || Name(events[1]) != "i" {
		t.Fatalf("printable = %q,%q", Name(events[0]), Name(events[1]))
	}
	if Name(events[2]) != "enter" || Name(events[3]) != "tab" || Name(events[4]) != "backspace" || Name(events[5]) != "ctrl-q" {
		t.Fatalf("named = %q,%q,%q,%q", Name(events[2]), Name(events[3]), Name(events[4]), Name(events[5]))
	}
	ctrl := p.Feed([]byte{0x01, 0x1b})
	if len(ctrl) != 1 || Name(ctrl[0]) != "ctrl-a" {
		t.Fatalf("ctrl events = %+v", ctrl)
	}
	if p.Pending() != 1 {
		t.Fatalf("pending = %d, want the lone ESC buffered", p.Pending())
	}
}

func TestParserSplitsUTF8AcrossReads(t *testing.T) {
	p := NewParser()
	if events := p.Feed([]byte{0xe4, 0xb8}); len(events) != 0 {
		t.Fatalf("half rune produced %+v", events)
	}
	events := p.Feed([]byte{0xad})
	if len(events) != 1 || Name(events[0]) != "中" {
		t.Fatalf("events = %+v", events)
	}
}

func TestParserSpecialKeys(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"\x1b[A", "up"},
		{"\x1b[B", "down"},
		{"\x1b[1;5C", "right"},
		{"\x1b[H", "home"},
		{"\x1b[3~", "delete"},
		{"\x1b[5~", "page-up"},
		{"\x1b[6~", "page-down"},
		{"\x1b[Z", "shift-tab"},
		{"\x1bOP", "f1"},
		{"\x1b[15~", "f5"},
		// Kitty/CSI-u enhanced keys carry the modifiers the v3 recommended
		// profile binds (ctrl-shift-c/v/h, ctrl-alt-1..5).
		{"\x1b[118;6u", "ctrl-shift-v"},
		{"\x1b[99;6u", "ctrl-shift-c"},
		{"\x1b[49;7u", "ctrl-alt-1"},
	}
	for _, tc := range cases {
		p := NewParser()
		events := p.Feed([]byte(tc.raw))
		if len(events) != 1 {
			t.Fatalf("%q produced %+v", tc.raw, events)
		}
		if got := Name(events[0]); got != tc.want {
			t.Fatalf("%q = %q, want %q", tc.raw, got, tc.want)
		}
	}
	p := NewParser()
	events := p.Feed([]byte("\x1b[1;5C"))
	if events[0].Mods.Ctrl != true {
		t.Fatalf("ctrl-right mods = %+v", events[0].Mods)
	}
}

func TestParserMouseAndWheel(t *testing.T) {
	p := NewParser()
	events := p.Feed([]byte("\x1b[<0;10;5M\x1b[<32;12;5M\x1b[<35;12;5M\x1b[<3;12;5m\x1b[<0;12;5m\x1b[<64;3;4M\x1b[<65;3;4M"))
	if len(events) != 7 {
		t.Fatalf("events = %+v", events)
	}
	press, drag, motion, genericRelease, release, wheelUp, wheelDown := events[0], events[1], events[2], events[3], events[4], events[5], events[6]
	if press.Kind != KindMouse || press.Action != ActionPress || press.Button != ButtonLeft || press.X != 10 || press.Y != 5 {
		t.Fatalf("press = %+v", press)
	}
	if drag.Action != ActionDrag || drag.X != 12 {
		t.Fatalf("drag = %+v", drag)
	}
	if motion.Action != ActionDrag || motion.Button != ButtonNone {
		t.Fatalf("motion = %+v", motion)
	}
	if genericRelease.Action != ActionRelease || genericRelease.Button != ButtonNone {
		t.Fatalf("generic release = %+v", genericRelease)
	}
	if release.Action != ActionRelease || release.Button != ButtonLeft {
		t.Fatalf("release = %+v", release)
	}
	if wheelUp.Kind != KindWheel || wheelUp.Delta != 1 || wheelUp.X != 3 || wheelUp.Y != 4 {
		t.Fatalf("wheel up = %+v", wheelUp)
	}
	if wheelDown.Kind != KindWheel || wheelDown.Delta != -1 {
		t.Fatalf("wheel down = %+v", wheelDown)
	}
}

// TestParserDropsHorizontalWheel pins the Ghostty bottom-bounce root cause:
// SGR codes 66/67 are horizontal wheel (left/right), not vertical up/down.
// Treating 66 as "up" makes a mouse-tracking child scroll its viewport up one
// line and back on every tilted/trackpad scroll.
func TestParserDropsHorizontalWheel(t *testing.T) {
	p := NewParser()
	events := p.Feed([]byte("\x1b[<66;52;31M\x1b[<67;52;31M\x1b[<70;52;31M\x1b[<65;52;31M"))
	if len(events) != 1 {
		t.Fatalf("horizontal wheel must be dropped, events = %+v", events)
	}
	if events[0].Kind != KindWheel || events[0].Delta != -1 {
		t.Fatalf("only the vertical wheel-down must survive: %+v", events[0])
	}
}

func TestParserBracketedPaste(t *testing.T) {
	p := NewParser()
	first := p.Feed([]byte("\x1b[200~echo one\necho two"))
	if len(first) != 0 {
		t.Fatalf("incomplete paste produced %+v", first)
	}
	events := p.Feed([]byte("\x1b[201~"))
	if len(events) != 1 || events[0].Kind != KindPaste || events[0].Text != "echo one\necho two" {
		t.Fatalf("paste = %+v", events)
	}
}

func TestParserAltAndOSC(t *testing.T) {
	p := NewParser()
	events := p.Feed([]byte("\x1bx\x1b]11;rgb:00/00/00\x07"))
	if len(events) != 1 {
		t.Fatalf("events = %+v", events)
	}
	if events[0].Char != "x" || !events[0].Mods.Alt {
		t.Fatalf("alt-x = %+v", events[0])
	}
	if p.Pending() != 0 {
		t.Fatalf("OSC must be consumed, pending=%d", p.Pending())
	}
}

// TestParser_UnterminatedBracketedPasteDoesNotBlockInput pins both safety
// valves for a paste whose ESC[201~ never arrives: the 1 MiB overflow cap in
// Feed and the 200ms deadline in Flush. Either way the next key must parse.
func TestParser_UnterminatedBracketedPasteDoesNotBlockInput(t *testing.T) {
	p := NewParser()
	p.Feed([]byte(bracketedPasteStart + strings.Repeat("x", maxPendingBytes)))
	if got := p.Pending(); got > maxPendingBytes {
		t.Fatalf("pending after overflow = %d, want <= %d", got, maxPendingBytes)
	}
	if events := p.Feed([]byte("a")); len(events) != 1 || Name(events[0]) != "a" {
		t.Fatalf("key after overflow = %+v", events)
	}

	p = NewParser()
	p.Feed([]byte(bracketedPasteStart + "never terminated"))
	if p.Pending() == 0 {
		t.Fatal("unterminated paste must stay buffered until the deadline")
	}
	p.since = time.Now().Add(-incompleteSequenceTimeout - time.Millisecond)
	if events := p.Flush(0); len(events) != 0 {
		t.Fatalf("timeout flush = %+v, want the abandoned paste dropped", events)
	}
	if p.Pending() != 0 {
		t.Fatalf("pending after timeout flush = %d, want 0", p.Pending())
	}
	if p.droppedSequences == 0 || p.droppedBytes < len(bracketedPasteStart) {
		t.Fatalf("drop counters = seq %d bytes %d", p.droppedSequences, p.droppedBytes)
	}
	if events := p.Feed([]byte("a")); len(events) != 1 || Name(events[0]) != "a" {
		t.Fatalf("key after timeout = %+v", events)
	}
}

// TestParser_UnterminatedOSC pins the same deadline for a terminal-control
// reply that never ends with BEL or ST: the host drops it instead of letting
// the incomplete sequence swallow every later key.
func TestParser_UnterminatedOSC(t *testing.T) {
	p := NewParser()
	if events := p.Feed([]byte("\x1b]0;unterminated")); len(events) != 0 {
		t.Fatalf("incomplete OSC produced %+v", events)
	}
	p.since = time.Now().Add(-incompleteSequenceTimeout - time.Millisecond)
	if events := p.Flush(0); len(events) != 0 {
		t.Fatalf("timeout flush = %+v, want the abandoned OSC dropped", events)
	}
	if p.Pending() != 0 {
		t.Fatalf("pending after timeout flush = %d, want 0", p.Pending())
	}
	if events := p.Feed([]byte("a")); len(events) != 1 || Name(events[0]) != "a" {
		t.Fatalf("key after timeout = %+v", events)
	}
}

func TestParserFlushEscape(t *testing.T) {
	p := NewParser()
	p.Feed([]byte("\x1b"))
	if events := p.Flush(time.Hour); len(events) != 0 {
		t.Fatalf("early flush = %+v", events)
	}
	events := p.Flush(0)
	if len(events) != 1 || Name(events[0]) != "esc" {
		t.Fatalf("flush = %+v", events)
	}
	if p.Pending() != 0 {
		t.Fatalf("pending after flush = %d", p.Pending())
	}

	p = NewParser()
	events = p.Feed([]byte("\x1bA"))
	if len(events) != 1 || events[0].Char != "A" || !events[0].Mods.Alt {
		t.Fatalf("alt-a = %+v", events)
	}
	if events = p.Flush(0); len(events) != 0 {
		t.Fatalf("flush after alt = %+v", events)
	}
}
