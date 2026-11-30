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

static void anytty_scroll_at(double x, double y, int32_t delta) {
  anytty_mouse_move(x, y);
  anytty_post(CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitPixel, 1, delta));
}

static void anytty_key(uint16_t keycode, int down, uint64_t flags) {
  CGEventRef event = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)keycode, down != 0);
  if (event != NULL) {
    CGEventSetFlags(event, (CGEventFlags)flags);
    anytty_post(event);
  }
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
	"sync"
	"unsafe"
)

var (
	inputMu        sync.Mutex
	currentPointer pointerState
	keyboard       = newKeyInjector()
)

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
	event, err := parseDesktopInput(message)
	if err != nil {
		return err
	}
	inputMu.Lock()
	defer inputMu.Unlock()

	switch event.Type {
	case "pointer":
		x := clamp01(event.X) * float64(C.anytty_screen_width())
		y := clamp01(event.Y) * float64(C.anytty_screen_height())
		action, button := pointerTransition(event, currentPointer)
		switch action {
		case pointerDown:
			currentPointer = pointerState{down: true, button: button, x: x, y: y}
			C.anytty_mouse_down(C.double(x), C.double(y), C.int(button))
		case pointerDrag:
			currentPointer.x, currentPointer.y = x, y
			C.anytty_mouse_drag(C.double(x), C.double(y), C.int(button))
		case pointerMove:
			currentPointer.x, currentPointer.y = x, y
			C.anytty_mouse_move(C.double(x), C.double(y))
		case pointerUp:
			currentPointer = pointerState{}
			C.anytty_mouse_up(C.double(x), C.double(y), C.int(button))
		}
	case "wheel":
		x := clamp01(event.X) * float64(C.anytty_screen_width())
		y := clamp01(event.Y) * float64(C.anytty_screen_height())
		if delta := scrollPixels(event.Delta); delta != 0 {
			C.anytty_scroll_at(C.double(x), C.double(y), C.int32_t(delta))
		}
	case "text":
		postUnicodeText(event.Text)
	case "key":
		plan := keyboard.plan(event)
		switch {
		case plan.text != "":
			postUnicodeText(plan.text)
		case plan.post:
			C.anytty_key(
				C.uint16_t(plan.keyCode),
				C.int(boolInt(plan.down)),
				C.uint64_t(plan.flags),
			)
		}
	default:
		return nil
	}
	return nil
}

// releaseHeldInput releases any mouse button and key the client left down.
// View-only and session teardown call it so macOS never keeps a synthetic
// button or modifier latched.
// ReleaseHeldInput is the exported teardown hook used by the dev signaling host.
func ReleaseHeldInput() {
	releaseHeldInput()
}

func releaseHeldInput() {
	inputMu.Lock()
	defer inputMu.Unlock()
	if currentPointer.down {
		C.anytty_mouse_up(
			C.double(currentPointer.x),
			C.double(currentPointer.y),
			C.int(currentPointer.button),
		)
		currentPointer = pointerState{}
	}
	for _, plan := range keyboard.releaseAll() {
		if !plan.post {
			continue
		}
		C.anytty_key(
			C.uint16_t(plan.keyCode),
			C.int(0),
			C.uint64_t(plan.flags),
		)
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func postUnicodeText(text string) {
	for _, chunk := range utf16Chunks(text, 20) {
		if len(chunk) == 0 {
			continue
		}
		C.anytty_text(
			(*C.uint16_t)(unsafe.Pointer(&chunk[0])),
			C.size_t(len(chunk)),
		)
	}
}
