//go:build darwin && cgo

package endpointhost

/*
#cgo LDFLAGS: -framework ApplicationServices
#include <ApplicationServices/ApplicationServices.h>
#include <stdint.h>
#include <stddef.h>

static int anytty_input_trusted(void) {
  return CGPreflightPostEventAccess() ? 1 : 0;
}

static int anytty_request_input_access(void) {
  return CGRequestPostEventAccess() ? 1 : 0;
}

static double anytty_screen_width(void) {
  return CGDisplayBounds(CGMainDisplayID()).size.width;
}

static double anytty_screen_height(void) {
  return CGDisplayBounds(CGMainDisplayID()).size.height;
}

static void anytty_post(CGEventRef event) {
  if (event != NULL) {
    CGEventPost(kCGHIDEventTap, event);
    CFRelease(event);
  }
}

static void anytty_mouse_move(double x, double y) {
  anytty_post(CGEventCreateMouseEvent(NULL, kCGEventMouseMoved, CGPointMake(x, y), kCGMouseButtonLeft));
}

static void anytty_mouse_drag(double x, double y, int button) {
  CGEventType type = kCGEventLeftMouseDragged;
  CGMouseButton mouseButton = kCGMouseButtonLeft;
  if (button == 1) {
    type = kCGEventRightMouseDragged;
    mouseButton = kCGMouseButtonRight;
  } else if (button == 2) {
    type = kCGEventOtherMouseDragged;
    mouseButton = kCGMouseButtonCenter;
  }
  anytty_post(CGEventCreateMouseEvent(NULL, type, CGPointMake(x, y), mouseButton));
}

static void anytty_mouse_down(double x, double y, int button) {
  CGEventType type = kCGEventLeftMouseDown;
  CGMouseButton mouseButton = kCGMouseButtonLeft;
  if (button == 1) {
    type = kCGEventRightMouseDown;
    mouseButton = kCGMouseButtonRight;
  } else if (button == 2) {
    type = kCGEventOtherMouseDown;
    mouseButton = kCGMouseButtonCenter;
  }
  anytty_post(CGEventCreateMouseEvent(NULL, type, CGPointMake(x, y), mouseButton));
}

static void anytty_mouse_up(double x, double y, int button) {
  CGEventType type = kCGEventLeftMouseUp;
  CGMouseButton mouseButton = kCGMouseButtonLeft;
  if (button == 1) {
    type = kCGEventRightMouseUp;
    mouseButton = kCGMouseButtonRight;
  } else if (button == 2) {
    type = kCGEventOtherMouseUp;
    mouseButton = kCGMouseButtonCenter;
  }
  anytty_post(CGEventCreateMouseEvent(NULL, type, CGPointMake(x, y), mouseButton));
}

static void anytty_scroll(double delta) {
  anytty_post(CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitLine, 1, (int32_t)delta));
}

static void anytty_text(const uint16_t *chars, size_t length) {
  CGEventRef down = CGEventCreateKeyboardEvent(NULL, 0, true);
  if (down != NULL) {
    CGEventKeyboardSetUnicodeString(down, (UniCharCount)length, (const UniChar *)chars);
    anytty_post(down);
  }
  CGEventRef up = CGEventCreateKeyboardEvent(NULL, 0, false);
  if (up != NULL) {
    anytty_post(up);
  }
}
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"unicode/utf16"
	"unsafe"
)

type desktopInputEvent struct {
	Type   string  `json:"type"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Delta  float64 `json:"delta"`
	Button string  `json:"button"`
	Down   bool    `json:"down"`
	Move   bool    `json:"move"`
	Text   string  `json:"text"`
}

type pointerState struct {
	down   bool
	button int
}

var currentPointer pointerState

// ScreenDisplaySize returns the main display bounds in points.
func ScreenDisplaySize() (int, int) {
	return int(C.anytty_screen_width()), int(C.anytty_screen_height())
}

// EnsureInputAccess asks macOS for Accessibility permission when needed.
func EnsureInputAccess() bool {
	if C.anytty_input_trusted() == 1 {
		return true
	}
	return C.anytty_request_input_access() == 1
}

// ApplyInput maps one normalized pointer/key/text message to CGEvent.
func ApplyInput(message []byte) error {
	var event desktopInputEvent
	if err := json.Unmarshal(message, &event); err != nil {
		return fmt.Errorf("parse input: %w", err)
	}
	switch event.Type {
	case "pointer":
		x := clamp01(event.X) * float64(C.anytty_screen_width())
		y := clamp01(event.Y) * float64(C.anytty_screen_height())
		button := pointerButton(event.Button)
		switch {
		case event.Down:
			currentPointer = pointerState{down: true, button: button}
			C.anytty_mouse_down(C.double(x), C.double(y), C.int(button))
		case event.Move && currentPointer.down:
			C.anytty_mouse_drag(C.double(x), C.double(y), C.int(currentPointer.button))
		case event.Move:
			C.anytty_mouse_move(C.double(x), C.double(y))
		default:
			currentPointer = pointerState{}
			C.anytty_mouse_up(C.double(x), C.double(y), C.int(button))
		}
	case "wheel":
		C.anytty_scroll(C.double(-event.Delta / 10))
	case "text":
		postUnicodeText(event.Text)
	case "key":
		// The Flutter keyboard currently emits text events. Key-code mapping is
		// added when the host needs shortcuts/gamepad input.
		return nil
	default:
		return nil
	}
	return nil
}

func clamp01(value float64) float64 {
	if value < 0 {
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

func postUnicodeText(text string) {
	units := utf16.Encode([]rune(text))
	for len(units) > 0 {
		count := len(units)
		if count > 20 {
			count = 20
		}
		C.anytty_text(
			(*C.uint16_t)(unsafe.Pointer(&units[0])),
			C.size_t(count),
		)
		units = units[count:]
	}
}
