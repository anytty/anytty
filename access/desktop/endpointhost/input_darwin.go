//go:build darwin && cgo

package endpointhost

/*
#cgo LDFLAGS: -framework ApplicationServices
#include <ApplicationServices/ApplicationServices.h>
#include <stdint.h>
#include <stddef.h>
#include <string.h>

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

static void anytty_mouse_down(double x, double y, int button, int click_count) {
  CGEventType type = kCGEventLeftMouseDown;
  CGMouseButton mouseButton = kCGMouseButtonLeft;
  if (button == 1) {
    type = kCGEventRightMouseDown;
    mouseButton = kCGMouseButtonRight;
  } else if (button == 2) {
    type = kCGEventOtherMouseDown;
    mouseButton = kCGMouseButtonCenter;
  }
  CGEventRef event = CGEventCreateMouseEvent(NULL, type, CGPointMake(x, y), mouseButton);
  if (event != NULL && click_count > 0) {
    CGEventSetIntegerValueField(event, kCGMouseEventClickState, click_count);
  }
  anytty_post(event);
}

static void anytty_mouse_up(double x, double y, int button, int click_count) {
  CGEventType type = kCGEventLeftMouseUp;
  CGMouseButton mouseButton = kCGMouseButtonLeft;
  if (button == 1) {
    type = kCGEventRightMouseUp;
    mouseButton = kCGMouseButtonRight;
  } else if (button == 2) {
    type = kCGEventOtherMouseUp;
    mouseButton = kCGMouseButtonCenter;
  }
  CGEventRef event = CGEventCreateMouseEvent(NULL, type, CGPointMake(x, y), mouseButton);
  if (event != NULL && click_count > 0) {
    CGEventSetIntegerValueField(event, kCGMouseEventClickState, click_count);
  }
  anytty_post(event);
}

static void anytty_scroll_at(double x, double y, int32_t delta) {
  anytty_mouse_move(x, y);
  anytty_post(CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitPixel, 1, delta));
}

// Native trackpad scroll. dx/dy are pixel deltas with the same direction as a
// real trackpad (natural scrolling means content follows the fingers).
static CGPoint anytty_cursor_point(void) {
  CGPoint point = CGPointMake(0, 0);
  CGEventRef current = CGEventCreate(NULL);
  if (current != NULL) {
    point = CGEventGetLocation(current);
    CFRelease(current);
  }
  return point;
}

static void anytty_set_cursor_location(CGEventRef event) {
  CGEventSetLocation(event, anytty_cursor_point());
}

static int64_t anytty_float_bits(double value) {
  float f = (float)value;
  uint32_t bits = 0;
  memcpy(&bits, &f, sizeof(bits));
  return (int64_t)bits;
}

static double anytty_bits_as_double(uint32_t bits) {
  float f = 0;
  memcpy(&f, &bits, sizeof(f));
  return (double)f;
}

static int anytty_scroll_gesture_active = 0;

// The gesture stream a real trackpad sends alongside two-finger scrolling.
// AppKit's page-swipe tracking (Safari back/forward) reads this, not just the
// scroll wheel events.
static void anytty_scroll_gesture_event(int subtype, double dx, double dy,
                                        int phase) {
  const uint32_t scroll_subtype = 6;
  CGEventRef event = CGEventCreate(NULL);
  if (event == NULL) {
    return;
  }
  anytty_set_cursor_location(event);
  CGEventSetIntegerValueField(event, (CGEventField)55, 29);
  CGEventSetIntegerValueField(event, (CGEventField)110, subtype);
  if (subtype == 61 || subtype == 62) {
    const double constant = anytty_bits_as_double(scroll_subtype);
    for (int n = 113; n <= 118; n++) {
      if (n == 113 || n == 114 || n == 116 || n == 118) {
        CGEventSetDoubleValueField(event, (CGEventField)n, constant);
      } else {
        CGEventSetIntegerValueField(event, (CGEventField)n, scroll_subtype);
      }
    }
    CGEventSetIntegerValueField(event, (CGEventField)164, scroll_subtype);
  } else {
    for (int n = 113; n <= 118; n++) {
      if (n == 113 || n == 114 || n == 116 || n == 118) {
        CGEventSetDoubleValueField(event, (CGEventField)n, dx);
      } else {
        CGEventSetIntegerValueField(event, (CGEventField)n, anytty_float_bits(dx));
      }
    }
    CGEventSetIntegerValueField(event, (CGEventField)164, anytty_float_bits(dx));
    CGEventSetDoubleValueField(event, (CGEventField)119, dy);
    CGEventSetDoubleValueField(event, (CGEventField)139, dy);
    CGEventSetIntegerValueField(event, (CGEventField)123, anytty_float_bits(dy));
    CGEventSetIntegerValueField(event, (CGEventField)165, anytty_float_bits(dy));
    CGEventSetDoubleValueField(event, (CGEventField)124, anytty_bits_as_double(1));
    CGEventSetIntegerValueField(event, (CGEventField)135, 1);
    CGEventSetIntegerValueField(event, (CGEventField)132, phase);
  }
  CGEventPost(kCGHIDEventTap, event);
  CFRelease(event);
}

static void anytty_trackpad_scroll(double dx, double dy, int phase,
                                   int momentum) {
  CGEventRef event = CGEventCreateScrollWheelEvent(
      NULL, kCGScrollEventUnitPixel, 2, (int32_t)dy, (int32_t)dx);
  if (event == NULL) {
    return;
  }
  anytty_set_cursor_location(event);
  CGEventSetIntegerValueField(event, kCGScrollWheelEventIsContinuous, 1);
  CGEventSetIntegerValueField(event, (CGEventField)99, phase);
  CGEventSetIntegerValueField(event, (CGEventField)123, momentum);
  CGEventSetDoubleValueField(event, (CGEventField)96, dy);
  CGEventSetDoubleValueField(event, (CGEventField)97, dx);
  CGEventSetDoubleValueField(event, (CGEventField)93, dy);
  CGEventSetDoubleValueField(event, (CGEventField)94, dx);
  CGEventPost(kCGHIDEventTap, event);
  CFRelease(event);

  if (momentum != 0) {
    return;
  }
  if (phase == 1) {
    anytty_scroll_gesture_active = 1;
    anytty_scroll_gesture_event(61, 0, 0, 0);
  } else if (phase == 2 && anytty_scroll_gesture_active) {
    anytty_scroll_gesture_event(6, dx, dy, 2);
  } else if ((phase == 4 || phase == 8) && anytty_scroll_gesture_active) {
    anytty_scroll_gesture_event(6, 0, 0, 4);
    anytty_scroll_gesture_event(62, 0, 0, 0);
    anytty_scroll_gesture_active = 0;
  }
}

// Private NSEventTypeGesture event used by a real trackpad for pinch/rotate.
// value_field is 113 for magnification and 114 for rotation; setting both on
// one event makes some apps receive a phantom rotate/zoom.
static void anytty_trackpad_gesture(int hid_type, int value_field, double value,
                                    int phase) {
  CGEventRef event = CGEventCreate(NULL);
  if (event == NULL) {
    return;
  }
  anytty_set_cursor_location(event);
  CGEventSetIntegerValueField(event, (CGEventField)55, 29);
  CGEventSetIntegerValueField(event, (CGEventField)110, hid_type);
  CGEventSetDoubleValueField(event, (CGEventField)value_field, value);
  CGEventSetIntegerValueField(event, (CGEventField)132, phase);
  CGEventPost(kCGHIDEventTap, event);
  CFRelease(event);
}

static double anytty_axis_float(int axis) {
  uint32_t bits = (uint32_t)axis;
  float value = 0;
  memcpy(&value, &bits, sizeof(value));
  return (double)value;
}

static double anytty_dock_origin = 0;
static double anytty_dock_last = 0;
static CGEventRef anytty_dock_resend_e30 = NULL;
static CGEventRef anytty_dock_resend_e29 = NULL;

static void anytty_dock_cache_resend(CGEventRef e30, CGEventRef e29) {
  if (anytty_dock_resend_e30 != NULL) {
    CFRelease(anytty_dock_resend_e30);
    anytty_dock_resend_e30 = NULL;
  }
  if (anytty_dock_resend_e29 != NULL) {
    CFRelease(anytty_dock_resend_e29);
    anytty_dock_resend_e29 = NULL;
  }
  if (e30 != NULL) anytty_dock_resend_e30 = (CGEventRef)CFRetain(e30);
  if (e29 != NULL) anytty_dock_resend_e29 = (CGEventRef)CFRetain(e29);
}

static void anytty_dock_swipe_resend(void) {
  if (anytty_dock_resend_e30 != NULL) {
    CGEventPost(kCGSessionEventTap, anytty_dock_resend_e30);
  }
  if (anytty_dock_resend_e29 != NULL) {
    CGEventPost(kCGSessionEventTap, anytty_dock_resend_e29);
  }
}

static void anytty_dock_swipe_clear_resend(void) {
  if (anytty_dock_resend_e30 != NULL) {
    CFRelease(anytty_dock_resend_e30);
    anytty_dock_resend_e30 = NULL;
  }
  if (anytty_dock_resend_e29 != NULL) {
    CFRelease(anytty_dock_resend_e29);
    anytty_dock_resend_e29 = NULL;
  }
}

// Synthesize the private DockControl + companion gesture event pair used by
// macOS trackpad system gestures. delta is an incremental progress value;
// positive means Mission Control / next Space / Launchpad depending on axis.
static void anytty_dock_swipe(double delta, int axis, int phase, int inverted) {
  if (phase == 1) {
    anytty_dock_origin = delta;
  } else if (phase == 2) {
    if (delta == 0) {
      return;
    }
    anytty_dock_origin += delta;
  }
  double exit_speed = 0;
  if (phase == 4 || phase == 8) {
    exit_speed = anytty_dock_last * 100.0;
  }
  if (phase == 4) {
    int last_sign = (anytty_dock_last > 0) - (anytty_dock_last < 0);
    int origin_sign = (anytty_dock_origin > 0) - (anytty_dock_origin < 0);
    if (last_sign != origin_sign) {
      phase = 8;
    }
  }

  const int marker = 33231;
  CGEventRef companion = CGEventCreate(NULL);
  if (companion != NULL) {
    CGEventSetDoubleValueField(companion, (CGEventField)55, 29);
    CGEventSetDoubleValueField(companion, (CGEventField)41, marker);
  }

  CGEventRef event = CGEventCreate(NULL);
  if (event != NULL) {
    CGEventSetDoubleValueField(event, (CGEventField)55, 30);
    CGEventSetDoubleValueField(event, (CGEventField)110, 23); // DockSwipe
    CGEventSetDoubleValueField(event, (CGEventField)132, phase);
    CGEventSetDoubleValueField(event, (CGEventField)134, phase);
    CGEventSetDoubleValueField(event, (CGEventField)124, anytty_dock_origin);
    float origin_float = (float)anytty_dock_origin;
    uint32_t origin_bits = 0;
    memcpy(&origin_bits, &origin_float, sizeof(origin_bits));
    CGEventSetIntegerValueField(event, (CGEventField)135, (int64_t)origin_bits);
    CGEventSetDoubleValueField(event, (CGEventField)41, marker);
    double axis_value = anytty_axis_float(axis);
    CGEventSetDoubleValueField(event, (CGEventField)119, axis_value);
    CGEventSetDoubleValueField(event, (CGEventField)139, axis_value);
    CGEventSetDoubleValueField(event, (CGEventField)123, (double)axis);
    CGEventSetDoubleValueField(event, (CGEventField)165, (double)axis);
    CGEventSetIntegerValueField(event, (CGEventField)136, inverted ? 1 : 0);
    if (phase == 4 || phase == 8) {
      CGEventSetDoubleValueField(event, (CGEventField)129, exit_speed);
      CGEventSetDoubleValueField(event, (CGEventField)130, exit_speed);
    }
    CGEventPost(kCGSessionEventTap, event);
  }
  if (companion != NULL) {
    CGEventPost(kCGSessionEventTap, companion);
  }
  if (phase == 4 || phase == 8) {
    anytty_dock_cache_resend(event, companion);
  }
  if (event != NULL) {
    CFRelease(event);
  }
  if (companion != NULL) {
    CFRelease(companion);
  }
  anytty_dock_last = delta;
}

static void anytty_notification_center(double x, double y) {
  const CGPoint saved = anytty_cursor_point();
  anytty_mouse_move(x, y);
  anytty_post(CGEventCreateMouseEvent(NULL, kCGEventLeftMouseDown,
                                      CGPointMake(x, y), kCGMouseButtonLeft));
  anytty_post(CGEventCreateMouseEvent(NULL, kCGEventLeftMouseUp,
                                      CGPointMake(x, y), kCGMouseButtonLeft));
  // The click location is fixed in the posted events; put the pointer back so
  // opening Notification Center does not teleport the remote cursor.
  anytty_mouse_move(saved.x, saved.y);
}

static void anytty_look_up(void) {
  const CGEventFlags flags = kCGEventFlagMaskCommand | kCGEventFlagMaskControl;
  CGEventRef down = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)0x02, true);
  if (down != NULL) {
    CGEventSetFlags(down, flags);
    anytty_post(down);
  }
  CGEventRef up = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)0x02, false);
  if (up != NULL) {
    CGEventSetFlags(up, flags);
    anytty_post(up);
  }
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
	"time"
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
			count := clickState(event.ClickCount)
			currentPointer = pointerState{down: true, button: button, x: x, y: y, clickCount: count}
			C.anytty_mouse_down(C.double(x), C.double(y), C.int(button), C.int(count))
		case pointerDrag:
			currentPointer.x, currentPointer.y = x, y
			C.anytty_mouse_drag(C.double(x), C.double(y), C.int(button))
		case pointerMove:
			currentPointer.x, currentPointer.y = x, y
			C.anytty_mouse_move(C.double(x), C.double(y))
		case pointerUp:
			count := clickState(currentPointer.clickCount)
			currentPointer = pointerState{}
			C.anytty_mouse_up(C.double(x), C.double(y), C.int(button), C.int(count))
		}
	case "trackpad":
		applyTrackpad(event, bounds)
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

var dockSwipeResendGeneration uint64

func scheduleDockSwipeResend() {
	dockSwipeResendGeneration++
	generation := dockSwipeResendGeneration
	for _, delay := range []time.Duration{200 * time.Millisecond, 500 * time.Millisecond} {
		time.AfterFunc(delay, func() {
			inputMu.Lock()
			defer inputMu.Unlock()
			if generation != dockSwipeResendGeneration {
				return
			}
			C.anytty_dock_swipe_resend()
		})
	}
}

func applyTrackpad(event desktopInputEvent, bounds DisplayBounds) {
	switch event.Gesture {
	case "scroll":
		phase, momentum := scrollPhase(event.Phase)
		C.anytty_trackpad_scroll(
			C.double(event.DX),
			C.double(event.DY),
			C.int(phase),
			C.int(momentum),
		)
	case "magnify":
		C.anytty_trackpad_gesture(
			C.int(8),
			C.int(113),
			C.double(event.Magnification),
			C.int(gesturePhase(event.Phase)),
		)
	case "rotate":
		C.anytty_trackpad_gesture(
			C.int(5),
			C.int(114),
			C.double(event.Rotation),
			C.int(gesturePhase(event.Phase)),
		)
	case "dockSwipe":
		axis := dockSwipeAxis(event.Axis)
		if axis == 0 {
			return
		}
		phase := gesturePhase(event.Phase)
		if phase == 1 {
			// A new system swipe invalidates any delayed end re-send.
			dockSwipeResendGeneration++
		}
		inverted := 0
		if axis == 3 {
			inverted = 1
		}
		C.anytty_dock_swipe(
			C.double(event.Progress),
			C.int(axis),
			C.int(phase),
			C.int(inverted),
		)
		if phase == 4 || phase == 8 {
			scheduleDockSwipeResend()
		}
	case "notificationCenter":
		// Notification Center lives in the menu bar on the main display even
		// when the captured display is a secondary screen.
		ncBounds := MainDisplayBounds()
		if !ncBounds.valid() {
			ncBounds = bounds
		}
		x, y := mapNormalizedPoint(ncBounds, 0.985, 0.012)
		C.anytty_notification_center(C.double(x), C.double(y))
	case "lookUp":
		C.anytty_look_up()
	}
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
	dockSwipeResendGeneration++
	C.anytty_dock_swipe_clear_resend()
	if currentPointer.down {
		C.anytty_mouse_up(
			C.double(currentPointer.x),
			C.double(currentPointer.y),
			C.int(currentPointer.button),
			C.int(clickState(currentPointer.clickCount)),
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
	for _, seg := range splitTextForInjection(text) {
		if seg.macKeyCode != 0 {
			C.anytty_key(C.uint16_t(seg.macKeyCode), 1, 0)
			C.anytty_key(C.uint16_t(seg.macKeyCode), 0, 0)
			continue
		}
		for _, chunk := range utf16Chunks(seg.text, 20) {
			if len(chunk) == 0 {
				continue
			}
			C.anytty_text(
				(*C.uint16_t)(unsafe.Pointer(&chunk[0])),
				C.size_t(len(chunk)),
			)
		}
	}
}
