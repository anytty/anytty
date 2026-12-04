//go:build windows

package endpointhost

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// Windows input injection is deliberately small and dependency-free. The
// client speaks the same normalized pointer/keyboard protocol as the macOS
// adapter; this file maps it to SendInput and the primary display.
var (
	winUser32                        = syscall.NewLazyDLL("user32.dll")
	winProcSendInput                 = winUser32.NewProc("SendInput")
	winProcGetSystemMetrics          = winUser32.NewProc("GetSystemMetrics")
	winProcSetProcessDPIAware        = winUser32.NewProc("SetProcessDPIAware")
	winProcSetProcessDpiAwarenessCtx = winUser32.NewProc("SetProcessDpiAwarenessContext")
)

const (
	winInputMouse    = 0
	winInputKeyboard = 1

	winMouseMove       = 0x0001
	winMouseLeftDown   = 0x0002
	winMouseLeftUp     = 0x0004
	winMouseRightDown  = 0x0008
	winMouseRightUp    = 0x0010
	winMouseMiddleDown = 0x0020
	winMouseMiddleUp   = 0x0040
	winMouseWheel      = 0x0800
	winMouseHWheel     = 0x1000
	winMouseAbsolute   = 0x8000

	winKeyExtended = 0x0001
	winKeyUp       = 0x0002
	winKeyUnicode  = 0x0004
)

type winMouseInput struct {
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

type winKeyboardInput struct {
	vk        uint16
	scan      uint16
	flags     uint32
	time      uint32
	extraInfo uintptr
}

// winInput is the 64-bit INPUT layout (40 bytes): a DWORD type followed by a
// 32-byte union. Windows arm64 and amd64 share this layout.
type winInput struct {
	typ  uint32
	_    uint32
	data [32]byte
}

var (
	inputMu        sync.Mutex
	currentPointer pointerState
	keyboard       = newWindowsKeyboard()
)

func init() {
	// WGC/ffmpeg and GetSystemMetrics should agree on physical pixels. Use
	// per-monitor v2 when available, falling back to system DPI awareness.
	if result, _, _ := winProcSetProcessDpiAwarenessCtx.Call(^uintptr(3)); result != 0 {
		return
	}
	_, _, _ = winProcSetProcessDPIAware.Call()
}

func newMouseInput(flags uint32, x, y int32, data uint32) winInput {
	input := winInput{typ: winInputMouse}
	mouse := (*winMouseInput)(unsafe.Pointer(&input.data[0]))
	mouse.dx = x
	mouse.dy = y
	mouse.mouseData = data
	mouse.flags = flags
	return input
}

func newKeyboardInput(vk, scan uint16, flags uint32) winInput {
	input := winInput{typ: winInputKeyboard}
	key := (*winKeyboardInput)(unsafe.Pointer(&input.data[0]))
	key.vk = vk
	key.scan = scan
	key.flags = flags
	return input
}

func sendWinInput(inputs []winInput) error {
	if len(inputs) == 0 {
		return nil
	}
	result, _, err := winProcSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(winInput{}),
	)
	runtime.KeepAlive(inputs)
	if result == 0 {
		if err != nil && err != syscall.Errno(0) {
			return fmt.Errorf("SendInput: %w", err)
		}
		return fmt.Errorf("SendInput returned 0")
	}
	return nil
}

func winSystemMetric(index uint32) int {
	value, _, _ := winProcGetSystemMetrics.Call(uintptr(index))
	return int(value)
}

// ScreenDisplaySize returns the primary display size in physical pixels.
func ScreenDisplaySize() (int, int) {
	const (
		smCXScreen = 0
		smCYScreen = 1
	)
	return winSystemMetric(smCXScreen), winSystemMetric(smCYScreen)
}

// MainDisplayBounds is the primary display rectangle. Desktop Duplication/
// gdigrab capture the primary display in the first Windows slice.
func MainDisplayBounds() DisplayBounds {
	width, height := ScreenDisplaySize()
	return DisplayBounds{Width: float64(width), Height: float64(height)}
}

// LookupDisplayBounds is primary-display-only in the first slice.
func LookupDisplayBounds(displayID uint32) (DisplayBounds, bool) {
	if displayID == 0 {
		return MainDisplayBounds(), true
	}
	return DisplayBounds{}, false
}

// EnsureInputAccess is always true on Windows; send input does not require a
// macOS-style Accessibility grant. Elevated foreground windows may still
// reject synthetic input.
func EnsureInputAccess() bool { return true }

// ApplyInput maps one normalized pointer/key/text message to SendInput using
// the primary display.
func ApplyInput(message []byte) error {
	return ApplyInputAt(message, MainDisplayBounds())
}

func applyInputAt(message []byte, bounds DisplayBounds) error {
	event, err := parseDesktopInput(message)
	if err != nil {
		return err
	}
	if !bounds.valid() {
		bounds = MainDisplayBounds()
	}

	inputMu.Lock()
	defer inputMu.Unlock()

	switch event.Type {
	case "pointer":
		x, y := mapNormalizedPoint(bounds, event.X, event.Y)
		action, button := pointerTransition(event, currentPointer)
		switch action {
		case pointerDown:
			currentPointer = pointerState{
				down:       true,
				button:     button,
				x:          x,
				y:          y,
				clickCount: clickState(event.ClickCount),
			}
			return sendWinInput([]winInput{
				newMouseInput(winMouseMove|winMouseAbsolute, winAbsoluteX(bounds, x), winAbsoluteY(bounds, y), 0),
				newMouseInput(winMouseButtonDown(button)|winMouseAbsolute, winAbsoluteX(bounds, x), winAbsoluteY(bounds, y), 0),
			})
		case pointerDrag:
			currentPointer.x, currentPointer.y = x, y
			return sendWinInput([]winInput{
				newMouseInput(winMouseMove|winMouseAbsolute, winAbsoluteX(bounds, x), winAbsoluteY(bounds, y), 0),
			})
		case pointerMove:
			currentPointer.x, currentPointer.y = x, y
			return sendWinInput([]winInput{
				newMouseInput(winMouseMove|winMouseAbsolute, winAbsoluteX(bounds, x), winAbsoluteY(bounds, y), 0),
			})
		case pointerUp:
			button := currentPointer.button
			if currentPointer.down {
				button = currentPointer.button
			}
			currentPointer = pointerState{}
			return sendWinInput([]winInput{
				newMouseInput(winMouseMove|winMouseAbsolute, winAbsoluteX(bounds, x), winAbsoluteY(bounds, y), 0),
				newMouseInput(winMouseButtonUp(button)|winMouseAbsolute, winAbsoluteX(bounds, x), winAbsoluteY(bounds, y), 0),
			})
		}
	case "wheel":
		x, y := mapNormalizedPoint(bounds, event.X, event.Y)
		return sendWindowsWheel(bounds, x, y, event.Delta, 0)
	case "trackpad":
		switch event.Gesture {
		case "scroll":
			// Native trackpad pixel deltas need a larger unit than one wheel
			// notch. Keep the sign consistent with Flutter: positive dy moves
			// content up/away, Windows positive wheel moves content up.
			return sendWindowsWheel(bounds, currentPointer.x, currentPointer.y, event.DY*8, event.DX*8)
		}
	case "text":
		return sendWindowsText(event.Text)
	case "key":
		plan := keyboard.plan(event)
		if plan.text != "" {
			return sendWindowsText(plan.text)
		}
		if plan.send {
			flags := uint32(0)
			if !plan.down {
				flags |= winKeyUp
			}
			return sendWinInput([]winInput{newKeyboardInput(plan.vk, 0, flags)})
		}
	}
	return nil
}

// ApplyInputAt is the display-aware entry point used by the endpoint host.
func ApplyInputAt(message []byte, bounds DisplayBounds) error {
	return applyInputAt(message, bounds)
}

func winAbsoluteX(bounds DisplayBounds, x float64) int32 {
	width := bounds.Width
	if width <= 0 {
		width = 1
	}
	return int32(math.Round(clamp01((x-bounds.X)/width) * 65535))
}

func winAbsoluteY(bounds DisplayBounds, y float64) int32 {
	height := bounds.Height
	if height <= 0 {
		height = 1
	}
	return int32(math.Round(clamp01((y-bounds.Y)/height) * 65535))
}

func winMouseButtonDown(button int) uint32 {
	switch button {
	case 1:
		return winMouseRightDown
	case 2:
		return winMouseMiddleDown
	default:
		return winMouseLeftDown
	}
}

func winMouseButtonUp(button int) uint32 {
	switch button {
	case 1:
		return winMouseRightUp
	case 2:
		return winMouseMiddleUp
	default:
		return winMouseLeftUp
	}
}

func sendWindowsWheel(bounds DisplayBounds, x, y, vertical, horizontal float64) error {
	inputs := []winInput{
		newMouseInput(winMouseMove|winMouseAbsolute, winAbsoluteX(bounds, x), winAbsoluteY(bounds, y), 0),
	}
	if v := int32(math.Round(-vertical)); v != 0 {
		inputs = append(inputs, newMouseInput(winMouseWheel, 0, 0, uint32(v)))
	}
	if h := int32(math.Round(-horizontal)); h != 0 {
		inputs = append(inputs, newMouseInput(winMouseHWheel, 0, 0, uint32(h)))
	}
	return sendWinInput(inputs)
}

func sendWindowsText(text string) error {
	if text == "" {
		return nil
	}
	units := utf16.Encode([]rune(text))
	inputs := make([]winInput, 0, len(units)*2)
	for _, unit := range units {
		if unit == '\n' {
			inputs = append(inputs,
				newKeyboardInput(0x0D, 0, 0),
				newKeyboardInput(0x0D, 0, winKeyUp),
			)
			continue
		}
		if unit == '\t' {
			inputs = append(inputs,
				newKeyboardInput(0x09, 0, 0),
				newKeyboardInput(0x09, 0, winKeyUp),
			)
			continue
		}
		inputs = append(inputs,
			newKeyboardInput(0, unit, winKeyUnicode),
			newKeyboardInput(0, unit, winKeyUnicode|winKeyUp),
		)
	}
	return sendWinInput(inputs)
}

// ReleaseHeldInput releases the synthetic mouse button and keys a session may
// have left down.
func ReleaseHeldInput() { releaseHeldInput() }

func releaseHeldInput() {
	inputMu.Lock()
	defer inputMu.Unlock()
	if currentPointer.down {
		_ = sendWinInput([]winInput{
			newMouseInput(winMouseButtonUp(currentPointer.button)|winMouseAbsolute,
				winAbsoluteX(MainDisplayBounds(), currentPointer.x),
				winAbsoluteY(MainDisplayBounds(), currentPointer.y), 0),
		})
		currentPointer = pointerState{}
	}
	for _, plan := range keyboard.releaseAll() {
		flags := uint32(0)
		if !plan.down {
			flags |= winKeyUp
		}
		_ = sendWinInput([]winInput{newKeyboardInput(plan.vk, 0, flags)})
	}
}

type windowsModifiers struct {
	shift, control, alt, win int
}

func (m *windowsModifiers) apply(usage uint32, down bool) {
	delta := -1
	if down {
		delta = 1
	}
	switch usage {
	case hidLeftShift, hidRightShift:
		m.shift = max(0, m.shift+delta)
	case hidLeftControl, hidRightControl:
		m.control = max(0, m.control+delta)
	case hidLeftAlt, hidRightAlt:
		m.alt = max(0, m.alt+delta)
	case hidLeftGUI, hidRightGUI:
		m.win = max(0, m.win+delta)
	}
}

func (m *windowsModifiers) hasShortcut() bool {
	return m.control > 0 || m.alt > 0 || m.win > 0
}

type windowsKeyPlan struct {
	text string
	vk   uint16
	down bool
	send bool
}

type windowsKeyboard struct {
	modifiers windowsModifiers
	pressed   map[uint32]uint16
	typed     map[uint32]bool
}

func newWindowsKeyboard() *windowsKeyboard {
	return &windowsKeyboard{
		pressed: make(map[uint32]uint16),
		typed:   make(map[uint32]bool),
	}
}

func (k *windowsKeyboard) plan(event desktopInputEvent) windowsKeyPlan {
	usage := event.KeyCode
	if isWindowsModifier(usage) {
		k.modifiers.apply(usage, event.Down)
		vk, ok := windowsVirtualKeycode(usage)
		if !ok {
			return windowsKeyPlan{}
		}
		if event.Down {
			k.pressed[usage] = vk
		} else {
			delete(k.pressed, usage)
		}
		return windowsKeyPlan{vk: vk, down: event.Down, send: true}
	}
	if event.Down {
		if !k.modifiers.hasShortcut() && isPrintableText(event.Text) {
			k.typed[usage] = true
			return windowsKeyPlan{text: event.Text}
		}
		vk, ok := windowsVirtualKeycode(usage)
		if !ok {
			return windowsKeyPlan{}
		}
		k.pressed[usage] = vk
		return windowsKeyPlan{vk: vk, down: true, send: true}
	}
	if k.typed[usage] {
		delete(k.typed, usage)
		return windowsKeyPlan{}
	}
	vk, ok := windowsVirtualKeycode(usage)
	if !ok {
		return windowsKeyPlan{}
	}
	delete(k.pressed, usage)
	return windowsKeyPlan{vk: vk, down: false, send: true}
}

func (k *windowsKeyboard) releaseAll() []windowsKeyPlan {
	plans := make([]windowsKeyPlan, 0, len(k.pressed))
	for _, vk := range k.pressed {
		plans = append(plans, windowsKeyPlan{vk: vk, down: false, send: true})
	}
	clear(k.pressed)
	clear(k.typed)
	k.modifiers = windowsModifiers{}
	return plans
}

func isWindowsModifier(usage uint32) bool {
	switch usage {
	case hidLeftControl, hidLeftShift, hidLeftAlt, hidLeftGUI,
		hidRightControl, hidRightShift, hidRightAlt, hidRightGUI:
		return true
	default:
		return false
	}
}

// windowsVirtualKeys maps USB HID usages to Windows virtual-key codes. This is
// the layout-neutral subset needed for shortcuts and non-text keys; printable
// text is injected as Unicode unless a shortcut modifier is held.
var windowsVirtualKeys = map[uint32]uint16{
	0x04: 0x41, 0x05: 0x42, 0x06: 0x43, 0x07: 0x44, 0x08: 0x45,
	0x09: 0x46, 0x0A: 0x47, 0x0B: 0x48, 0x0C: 0x49, 0x0D: 0x4A,
	0x0E: 0x4B, 0x0F: 0x4C, 0x10: 0x4D, 0x11: 0x4E, 0x12: 0x4F,
	0x13: 0x50, 0x14: 0x51, 0x15: 0x52, 0x16: 0x53, 0x17: 0x54,
	0x18: 0x55, 0x19: 0x56, 0x1A: 0x57, 0x1B: 0x58, 0x1C: 0x59,
	0x1D: 0x5A,
	0x1E: 0x31, 0x1F: 0x32, 0x20: 0x33, 0x21: 0x34, 0x22: 0x35,
	0x23: 0x36, 0x24: 0x37, 0x25: 0x38, 0x26: 0x39, 0x27: 0x30,
	0x28: 0x0D, 0x29: 0x1B, 0x2A: 0x08, 0x2B: 0x09, 0x2C: 0x20,
	0x2D: 0xBD, 0x2E: 0xBB, 0x2F: 0xDB, 0x30: 0xDD, 0x31: 0xDC,
	0x33: 0xBA, 0x34: 0xDE, 0x35: 0xC0, 0x36: 0xBC, 0x37: 0xBE,
	0x38: 0xBF, 0x39: 0x14,
	0x3A: 0x70, 0x3B: 0x71, 0x3C: 0x72, 0x3D: 0x73, 0x3E: 0x74,
	0x3F: 0x75, 0x40: 0x76, 0x41: 0x77, 0x42: 0x78, 0x43: 0x79,
	0x44: 0x7A, 0x45: 0x7B,
	0x49: 0x2D, 0x4A: 0x24, 0x4B: 0x21, 0x4C: 0x2E, 0x4D: 0x23,
	0x4E: 0x22, 0x4F: 0x27, 0x50: 0x25, 0x51: 0x28, 0x52: 0x26,
	0x54: 0x6F, 0x55: 0x6A, 0x56: 0x6D, 0x57: 0x6B, 0x58: 0x0D,
	0x59: 0x61, 0x5A: 0x62, 0x5B: 0x63, 0x5C: 0x64, 0x5D: 0x65,
	0x5E: 0x66, 0x5F: 0x67, 0x60: 0x68, 0x61: 0x69, 0x62: 0x60,
	0x63: 0x6E, 0x64: 0xE2,
	0x68: 0x7C, 0x69: 0x7D, 0x6A: 0x7E, 0x6B: 0x7F, 0x6C: 0x80,
	0x6D: 0x81, 0x6E: 0x82, 0x6F: 0x83,
	0xE0: 0xA2, 0xE1: 0xA0, 0xE2: 0xA4, 0xE3: 0x5B,
	0xE4: 0xA3, 0xE5: 0xA1, 0xE6: 0xA5, 0xE7: 0x5C,
}

func windowsVirtualKeycode(usage uint32) (uint16, bool) {
	code, ok := windowsVirtualKeys[usage]
	return code, ok
}
