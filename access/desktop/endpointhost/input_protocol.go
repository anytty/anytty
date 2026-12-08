package endpointhost

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
	"unicode/utf16"
)

// desktopInputEvent is the JSON wire format produced by the Flutter client.
// Coordinates are normalized 0..1; keyCode is a USB HID usage ID so the host
// can map it to the platform keyboard layout without knowing Flutter's logical
// key IDs.
type desktopInputEvent struct {
	Type    string  `json:"type"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Delta   float64 `json:"delta"`
	Button  string  `json:"button"`
	Down    bool    `json:"down"`
	Move    bool    `json:"move"`
	Text    string  `json:"text"`
	KeyCode uint32  `json:"keyCode"`
	// ClickCount is the native click state for double/triple clicks.
	ClickCount int `json:"clickCount"`
	// Trackpad gesture frames use these fields. They are separate from the
	// legacy mouse wheel so a physical wheel and a two-finger scroll can have
	// different native phases.
	Gesture       string  `json:"gesture"`
	Phase         string  `json:"phase"`
	DX            float64 `json:"dx"`
	DY            float64 `json:"dy"`
	Magnification float64 `json:"magnification"`
	Rotation      float64 `json:"rotation"`
	Axis          string  `json:"axis"`
	Progress      float64 `json:"progress"`
	// SentAt is the client wall-clock time in Unix milliseconds. Input that
	// has been stuck behind a network stall must be discarded and any held
	// buttons/keys released, otherwise the host replays old movement.
	SentAt int64 `json:"sentAt"`
}

// GATE: input older than this is discarded and held buttons/keys are released
// instead of being replayed. Replaying a backlog after a Wi-Fi stall makes the
// pointer jump and re-clicks stale targets once video recovers. This is an
// outer staleness bound, not a latency target; do not raise it to "keep"
// input through a stall.
const inputMaxAge = 2500 * time.Millisecond

// inputIsStale reports whether an input event should be discarded because it
// is too old. The clock-skew guard deliberately ignores implausible clocks:
// freshness is a latency optimization, not a reason to break a device whose
// wall clock is wrong.
func inputIsStale(message []byte, now time.Time) bool {
	var event desktopInputEvent
	if json.Unmarshal(message, &event) != nil || event.SentAt <= 0 {
		return false
	}
	sentAt := time.UnixMilli(event.SentAt)
	if sentAt.Before(now.Add(-10*time.Minute)) || sentAt.After(now.Add(time.Minute)) {
		return false
	}
	return now.Sub(sentAt) > inputMaxAge
}

// inputStalenessFilter tracks the minimum observed (hostNow - clientSentAt)
// baseline for a session so wall-clock skew (for example a Windows host whose
// clock is 3-30 seconds ahead of an Android client) or steady high RTT never
// drops live input, while a genuine network stall burst (> inputMaxAge above
// baseline) is still discarded.
type inputStalenessFilter struct {
	initialized bool
	minDelta    time.Duration
}

func (filter *inputStalenessFilter) isStale(message []byte, now time.Time) bool {
	var event desktopInputEvent
	if json.Unmarshal(message, &event) != nil || event.SentAt <= 0 {
		return false
	}
	delta := now.Sub(time.UnixMilli(event.SentAt))
	if !filter.initialized {
		filter.initialized = true
		filter.minDelta = delta
		return false
	}
	if delta < filter.minDelta {
		// Faster delivery (or NTP adjustment) lowers the true baseline skew+RTT.
		filter.minDelta = delta
		return false
	}
	// If the baseline shifted massively (e.g. host clock jumped), recalibrate
	// instead of locking out input for the rest of the session.
	if delta-filter.minDelta > 10*time.Minute {
		filter.minDelta = delta
		return false
	}
	return delta-filter.minDelta > inputMaxAge
}

// DisplayBounds is one display's point rectangle in CoreGraphics global
// coordinates. The origin can be negative or non-zero; normalizing against the
// main display (0,0,W,H) is only correct when the captured display is primary.
type DisplayBounds struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

func (bounds DisplayBounds) valid() bool {
	return bounds.Width > 0 && bounds.Height > 0
}

// mapNormalizedPoint converts a 0..1 video coordinate to a global host point.
// INVARIANT: x/y are scaled by the captured display's width/height and then
// offset by its origin. Do not simplify this to width*x/height*y; secondary
// displays commonly start at a non-zero origin.
func mapNormalizedPoint(bounds DisplayBounds, x, y float64) (float64, float64) {
	return bounds.X + clamp01(x)*bounds.Width,
		bounds.Y + clamp01(y)*bounds.Height
}

type pointerState struct {
	down       bool
	button     int
	x, y       float64
	clickCount int
}

type pointerAction int

const (
	pointerMove pointerAction = iota
	pointerDrag
	pointerDown
	pointerUp
)

func parseDesktopInput(message []byte) (desktopInputEvent, error) {
	var event desktopInputEvent
	if err := json.Unmarshal(message, &event); err != nil {
		return desktopInputEvent{}, fmt.Errorf("parse input: %w", err)
	}
	return event, nil
}

func clamp01(value float64) float64 {
	if math.IsNaN(value) || value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func pointerButton(name string) int {
	switch name {
	case "right":
		return 1
	case "middle":
		return 2
	default:
		return 0
	}
}

func clickState(value int) int {
	if value < 1 {
		return 1
	}
	return value
}

// CoreGraphics IOHIDEventPhaseBits.
const (
	gesturePhaseBegan     = 1
	gesturePhaseChanged   = 2
	gesturePhaseEnded     = 4
	gesturePhaseCancelled = 8
)

// scrollPhase returns the kCGScrollWheelEventScrollPhase value and the
// kCGScrollWheelEventMomentumPhase value for a client phase. Momentum phases
// are deliberately distinct: using the normal "ended" bit for momentum leaves
// apps with an open momentum session.
func scrollPhase(name string) (phase, momentum int) {
	switch name {
	case "began":
		return gesturePhaseBegan, 0
	case "changed":
		return gesturePhaseChanged, 0
	case "ended":
		return gesturePhaseEnded, 0
	case "cancelled":
		return gesturePhaseCancelled, 0
	case "momentumBegan":
		return 0, 1
	case "momentumChanged":
		return 0, 2
	case "momentumEnded":
		return 0, 3
	default:
		return 0, 0
	}
}

func gesturePhase(name string) int {
	switch name {
	case "began":
		return gesturePhaseBegan
	case "changed":
		return gesturePhaseChanged
	case "ended":
		return gesturePhaseEnded
	case "cancelled":
		return gesturePhaseCancelled
	default:
		return 0
	}
}

// dockSwipeAxis matches MFDockSwipeType: 1 horizontal, 2 vertical, 3 pinch.
func dockSwipeAxis(name string) int {
	switch name {
	case "horizontal":
		return 1
	case "vertical":
		return 2
	case "pinch":
		return 3
	default:
		return 0
	}
}

// pointerTransition decides which macOS mouse event a pointer message produces.
// An up event releases the button that is actually held, not the button field
// of the release message: a client that only reports the default button on up
// must not leave a right/middle button stuck.
func pointerTransition(event desktopInputEvent, current pointerState) (pointerAction, int) {
	button := pointerButton(event.Button)
	switch {
	case event.Down:
		return pointerDown, button
	case event.Move && current.down:
		return pointerDrag, current.button
	case event.Move:
		return pointerMove, button
	default:
		if current.down {
			return pointerUp, current.button
		}
		return pointerUp, button
	}
}

// scrollPixels converts the Flutter pixel delta into a macOS pixel-unit wheel
// event. Flutter reports positive dy when content should move up/away; macOS
// uses the opposite sign for a scroll wheel.
func scrollPixels(delta float64) int32 {
	if math.IsNaN(delta) || delta == 0 {
		return 0
	}
	value := math.Round(-delta)
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}

// utf16Chunks splits text into CGEventKeyboardSetUnicodeString batches without
// splitting a surrogate pair. macOS accepts at most 20 UTF-16 units per event.
func utf16Chunks(text string, max int) [][]uint16 {
	if text == "" || max <= 0 {
		return nil
	}
	units := utf16.Encode([]rune(text))
	chunks := make([][]uint16, 0, len(units)/max+1)
	for len(units) > 0 {
		count := max
		if count > len(units) {
			count = len(units)
		}
		// Do not end a chunk between a high surrogate and its low surrogate.
		if count < len(units) &&
			units[count-1] >= 0xD800 && units[count-1] <= 0xDBFF &&
			units[count] >= 0xDC00 && units[count] <= 0xDFFF {
			if count > 1 {
				count--
			} else {
				count++
			}
		}
		chunks = append(chunks, units[:count])
		units = units[count:]
	}
	return chunks
}

// CoreGraphics event flag masks. Keeping these as pure Go constants lets the
// key mapping and modifier state be unit-tested on any host.
const (
	cgEventFlagMaskShift     uint64 = 0x00020000
	cgEventFlagMaskControl   uint64 = 0x00040000
	cgEventFlagMaskAlternate uint64 = 0x00080000
	cgEventFlagMaskCommand   uint64 = 0x00100000
)

// USB HID usages for the modifier keys.
const (
	hidLeftControl  uint32 = 0xE0
	hidLeftShift    uint32 = 0xE1
	hidLeftAlt      uint32 = 0xE2
	hidLeftGUI      uint32 = 0xE3
	hidRightControl uint32 = 0xE4
	hidRightShift   uint32 = 0xE5
	hidRightAlt     uint32 = 0xE6
	hidRightGUI     uint32 = 0xE7
)

func modifierFlag(usage uint32) uint64 {
	switch usage {
	case hidLeftShift, hidRightShift:
		return cgEventFlagMaskShift
	case hidLeftControl, hidRightControl:
		return cgEventFlagMaskControl
	case hidLeftAlt, hidRightAlt:
		return cgEventFlagMaskAlternate
	case hidLeftGUI, hidRightGUI:
		return cgEventFlagMaskCommand
	default:
		return 0
	}
}

// modifierState tracks left/right presses independently so releasing one shift
// key does not clear the flag while the other is still held.
type modifierState struct {
	shift, control, alternate, command int
}

func (m *modifierState) apply(flag uint64, down bool) {
	delta := -1
	if down {
		delta = 1
	}
	switch flag {
	case cgEventFlagMaskShift:
		m.shift = max(0, m.shift+delta)
	case cgEventFlagMaskControl:
		m.control = max(0, m.control+delta)
	case cgEventFlagMaskAlternate:
		m.alternate = max(0, m.alternate+delta)
	case cgEventFlagMaskCommand:
		m.command = max(0, m.command+delta)
	}
}

func (m *modifierState) flags() uint64 {
	var flags uint64
	if m.shift > 0 {
		flags |= cgEventFlagMaskShift
	}
	if m.control > 0 {
		flags |= cgEventFlagMaskControl
	}
	if m.alternate > 0 {
		flags |= cgEventFlagMaskAlternate
	}
	if m.command > 0 {
		flags |= cgEventFlagMaskCommand
	}
	return flags
}

func (m *modifierState) hasShortcut() bool {
	return m.control > 0 || m.alternate > 0 || m.command > 0
}

// macVirtualKeycodes maps USB HID usages (the value Flutter exposes as
// PhysicalKeyboardKey.usbHidUsage) to macOS virtual key codes (CGKeyCode).
// Letters, digits, punctuation, modifiers, navigation, F1-F20 and the keypad
// are covered; unmapped media/browser keys are ignored.
var macVirtualKeycodes = map[uint32]uint16{
	0x04: 0x00, // A
	0x05: 0x0B, // B
	0x06: 0x08, // C
	0x07: 0x02, // D
	0x08: 0x0E, // E
	0x09: 0x03, // F
	0x0A: 0x05, // G
	0x0B: 0x04, // H
	0x0C: 0x22, // I
	0x0D: 0x26, // J
	0x0E: 0x28, // K
	0x0F: 0x25, // L
	0x10: 0x2E, // M
	0x11: 0x2D, // N
	0x12: 0x1F, // O
	0x13: 0x23, // P
	0x14: 0x0C, // Q
	0x15: 0x0F, // R
	0x16: 0x01, // S
	0x17: 0x11, // T
	0x18: 0x20, // U
	0x19: 0x09, // V
	0x1A: 0x0D, // W
	0x1B: 0x07, // X
	0x1C: 0x10, // Y
	0x1D: 0x06, // Z
	0x1E: 0x12, // 1
	0x1F: 0x13, // 2
	0x20: 0x14, // 3
	0x21: 0x15, // 4
	0x22: 0x17, // 5
	0x23: 0x16, // 6
	0x24: 0x1A, // 7
	0x25: 0x1C, // 8
	0x26: 0x19, // 9
	0x27: 0x1D, // 0
	0x28: 0x24, // Return
	0x29: 0x35, // Escape
	0x2A: 0x33, // Backspace
	0x2B: 0x30, // Tab
	0x2C: 0x31, // Space
	0x2D: 0x1B, // -
	0x2E: 0x18, // =
	0x2F: 0x21, // [
	0x30: 0x1E, // ]
	0x31: 0x2A, // backslash
	0x33: 0x29, // ;
	0x34: 0x27, // '
	0x35: 0x32, // `
	0x36: 0x2B, // ,
	0x37: 0x2F, // .
	0x38: 0x2C, // /
	0x39: 0x39, // Caps Lock
	0x3A: 0x7A, // F1
	0x3B: 0x78, // F2
	0x3C: 0x63, // F3
	0x3D: 0x76, // F4
	0x3E: 0x60, // F5
	0x3F: 0x61, // F6
	0x40: 0x62, // F7
	0x41: 0x64, // F8
	0x42: 0x65, // F9
	0x43: 0x6D, // F10
	0x44: 0x67, // F11
	0x45: 0x6F, // F12
	0x49: 0x72, // Insert/Help
	0x4A: 0x73, // Home
	0x4B: 0x74, // Page Up
	0x4C: 0x75, // Forward Delete
	0x4D: 0x77, // End
	0x4E: 0x79, // Page Down
	0x4F: 0x7C, // Right
	0x50: 0x7B, // Left
	0x51: 0x7D, // Down
	0x52: 0x7E, // Up
	0x54: 0x4B, // Keypad /
	0x55: 0x43, // Keypad *
	0x56: 0x4E, // Keypad -
	0x57: 0x45, // Keypad +
	0x58: 0x4C, // Keypad Enter
	0x59: 0x53, // Keypad 1
	0x5A: 0x54, // Keypad 2
	0x5B: 0x55, // Keypad 3
	0x5C: 0x56, // Keypad 4
	0x5D: 0x57, // Keypad 5
	0x5E: 0x58, // Keypad 6
	0x5F: 0x59, // Keypad 7
	0x60: 0x5B, // Keypad 8
	0x61: 0x5C, // Keypad 9
	0x62: 0x52, // Keypad 0
	0x63: 0x41, // Keypad .
	0x64: 0x46, // Non-US backslash (approximate)
	0x68: 0x69, // F13
	0x69: 0x6B, // F14
	0x6A: 0x71, // F15
	0x6B: 0x6A, // F16
	0x6C: 0x40, // F17
	0x6D: 0x4F, // F18
	0x6E: 0x50, // F19
	0x6F: 0x5A, // F20
	0xE0: 0x3B, // Left Control
	0xE1: 0x38, // Left Shift
	0xE2: 0x3A, // Left Option
	0xE3: 0x37, // Left Command
	0xE4: 0x3E, // Right Control
	0xE5: 0x3C, // Right Shift
	0xE6: 0x3D, // Right Option
	0xE7: 0x36, // Right Command
}

func macVirtualKeycode(usage uint32) (uint16, bool) {
	code, ok := macVirtualKeycodes[usage]
	return code, ok
}

// isPrintableText reports whether a key's produced character should be typed as
// unicode instead of a virtual key. Control characters (Return, Tab, Backspace,
// Escape) must use their key code so the host application sees the actual key.
func isPrintableText(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < 0x20 || r == 0x7F {
			return false
		}
	}
	return true
}

// keyPlan is the platform-neutral result of a key event: either post a virtual
// key with modifier flags or type unicode text. Exactly one is set.
type keyPlan struct {
	post    bool
	text    string
	keyCode uint16
	down    bool
	flags   uint64
}

// keyInjector converts USB HID key events into macOS events while tracking
// modifiers and which key codes are currently down. Printable keys are sent as
// unicode text unless a shortcut modifier is held, so host layouts and IMEs get
// the intended character while Command/Control/Option combinations still use
// real key codes.
type keyInjector struct {
	modifiers       modifierState
	pressed         map[uint32]uint16
	pressedModifier map[uint32]uint16
	typedText       map[uint32]bool
}

func newKeyInjector() *keyInjector {
	return &keyInjector{
		pressed:         make(map[uint32]uint16),
		pressedModifier: make(map[uint32]uint16),
		typedText:       make(map[uint32]bool),
	}
}

// releaseAll produces key-up plans for every key this injector pressed,
// including modifiers. It is used when control is revoked or a session ends so
// the host keyboard cannot stay latched.
func (k *keyInjector) releaseAll() []keyPlan {
	plans := make([]keyPlan, 0, len(k.pressed)+len(k.pressedModifier))
	for usage, code := range k.pressed {
		plans = append(plans, keyPlan{post: true, keyCode: code, down: false})
		delete(k.pressed, usage)
	}
	for usage, code := range k.pressedModifier {
		plans = append(plans, keyPlan{post: true, keyCode: code, down: false})
		delete(k.pressedModifier, usage)
	}
	clear(k.typedText)
	k.modifiers = modifierState{}
	return plans
}

func (k *keyInjector) plan(event desktopInputEvent) keyPlan {
	usage := event.KeyCode
	if flag := modifierFlag(usage); flag != 0 {
		k.modifiers.apply(flag, event.Down)
		code, ok := macVirtualKeycode(usage)
		if !ok {
			return keyPlan{}
		}
		if event.Down {
			k.pressedModifier[usage] = code
		} else {
			delete(k.pressedModifier, usage)
		}
		return keyPlan{
			post:    true,
			keyCode: code,
			down:    event.Down,
			flags:   k.modifiers.flags(),
		}
	}
	if event.Down {
		if !k.modifiers.hasShortcut() && isPrintableText(event.Text) {
			k.typedText[usage] = true
			return keyPlan{text: event.Text}
		}
		if k.typedText[usage] {
			// A repeat without a character must not fall back to a key code:
			// the initial down was inserted as unicode text.
			return keyPlan{}
		}
		if code, ok := macVirtualKeycode(usage); ok {
			k.pressed[usage] = code
			return keyPlan{
				post:    true,
				keyCode: code,
				down:    true,
				flags:   k.modifiers.flags(),
			}
		}
		if event.Text != "" {
			return keyPlan{text: event.Text}
		}
		return keyPlan{}
	}
	if code, ok := k.pressed[usage]; ok {
		delete(k.pressed, usage)
		delete(k.typedText, usage)
		return keyPlan{
			post:    true,
			keyCode: code,
			down:    false,
			flags:   k.modifiers.flags(),
		}
	}
	// The down was sent as unicode text; there is no virtual key to release.
	delete(k.typedText, usage)
	return keyPlan{}
}

type textInjectionSegment struct {
	text       string
	macKeyCode uint16 // non-zero for real control keys (Return=0x24, Tab=0x30)
}

// splitTextForInjection splits arbitrary IME / voice-dictation text into
// printable Unicode runs separated by real Return (\r\n, \n, \r) and Tab (\t)
// virtual key presses so terminals, editors, and chat apps handle newlines and
// tabs reliably alongside CJK/emoji text.
func splitTextForInjection(text string) []textInjectionSegment {
	if text == "" {
		return nil
	}
	var out []textInjectionSegment
	start := 0
	flush := func(end int) {
		if end > start {
			out = append(out, textInjectionSegment{text: text[start:end]})
		}
	}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\r':
			flush(i)
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			out = append(out, textInjectionSegment{macKeyCode: 0x24}) // kVK_Return
			start = i + 1
		case '\n':
			flush(i)
			out = append(out, textInjectionSegment{macKeyCode: 0x24}) // kVK_Return
			start = i + 1
		case '\t':
			flush(i)
			out = append(out, textInjectionSegment{macKeyCode: 0x30}) // kVK_Tab
			start = i + 1
		}
	}
	flush(len(text))
	return out
}
