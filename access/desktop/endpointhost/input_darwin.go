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

static int anytty_bounds_for_display(uint32_t display_id, double *x, double *y,
                                     double *width, double *height) {
  CGDirectDisplayID id = (CGDirectDisplayID)display_id;
  if (id == 0 || CGDisplayIsOnline(id) == 0) {
    return 0;
  }
  CGRect bounds = CGDisplayBounds(id);
  if (bounds.size.width <= 0 || bounds.size.height <= 0) {
    return 0;
  }
  *x = bounds.origin.x;
  *y = bounds.origin.y;
  *width = bounds.size.width;
  *height = bounds.size.height;
  return 1;
}

static int anytty_main_display_bounds(double *x, double *y, double *width,
                                      double *height) {
  return anytty_bounds_for_display((uint32_t)CGMainDisplayID(), x, y, width,
                                   height);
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
	bounds := MainDisplayBounds()
	return int(bounds.Width), int(bounds.Height)
}

// MainDisplayBounds returns the main display's point rectangle. This is the
// legacy single-display input target.
func MainDisplayBounds() DisplayBounds {
	bounds, _ := cDisplayBounds(0, true)
	return bounds
}

// LookupDisplayBounds returns one online display's point rectangle. The
// endpoint stores this at offer time so input follows the selected display even
// if the main display changes.
func LookupDisplayBounds(displayID uint32) (DisplayBounds, bool) {
	return cDisplayBounds(C.uint32_t(displayID), false)
}

func cDisplayBounds(displayID C.uint32_t, main bool) (DisplayBounds, bool) {
	var x, y, width, height C.double
	var ok C.int
	if main {
		ok = C.anytty_main_display_bounds(&x, &y, &width, &height)
	} else {
		ok = C.anytty_bounds_for_display(displayID, &x, &y, &width, &height)
	}
	if ok == 0 {
		return DisplayBounds{}, false
	}
	return DisplayBounds{
		X:      float64(x),
		Y:      float64(y),
		Width:  float64(width),
		Height: float64(height),
	}, true
}

// EnsureInputAccess asks macOS for Accessibility permission when needed.
func EnsureInputAccess() bool {
	if C.anytty_input_trusted() == 1 {
		return true
	}
	return C.anytty_request_input_access() == 1
}

// ApplyInput maps one normalized pointer/key/text message to CGEvent using the
// main display, preserving the legacy single-display contract.
func ApplyInput(message []byte) error {
	return ApplyInputAt(message, MainDisplayBounds())
}

// ApplyInputAt maps normalized pointer/wheel coordinates into the captured
// display's point bounds, then posts the event globally.
//
// INVARIANT: every normalized coordinate is display-relative. A secondary
// display may start at a non-zero global origin, so input must add that origin
// and use that display's size. Mapping to CGMainDisplayID looks correct in the
// client video but lands the pointer on the wrong physical screen.
func ApplyInputAt(message []byte, bounds DisplayBounds) error {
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
		x, y := mapNormalizedPoint(bounds, event.X, event.Y)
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
