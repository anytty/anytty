//go:build windows

package endpointhost

import (
	"testing"
	"unsafe"
)

func TestWindowsInputLayout(t *testing.T) {
	if size := unsafe.Sizeof(winInput{}); size != 40 {
		t.Fatalf("INPUT size = %d, want 40 on 64-bit Windows", size)
	}
	if size := unsafe.Sizeof(winMouseInput{}); size != 32 {
		t.Fatalf("MOUSEINPUT size = %d, want 32", size)
	}
	if size := unsafe.Sizeof(winKeyboardInput{}); size != 24 {
		t.Fatalf("KEYBDINPUT size = %d, want 24", size)
	}
}

func TestWindowsVirtualKeyMap(t *testing.T) {
	cases := map[uint32]uint16{
		0x04: 0x41, // A
		0x28: 0x0D, // Return
		0x4F: 0x27, // Right
		0xE0: 0xA2, // Left Control
		0xE3: 0x5B, // Left GUI
	}
	for usage, want := range cases {
		got, ok := windowsVirtualKeycode(usage)
		if !ok || got != want {
			t.Fatalf("usage %#x -> %#x, %t; want %#x", usage, got, ok, want)
		}
	}
}

func TestWindowsShortcutPlan(t *testing.T) {
	injector := newWindowsKeyboard()
	ctrl := injector.plan(desktopInputEvent{
		Type:    "key",
		KeyCode: hidLeftControl,
		Down:    true,
	})
	if !ctrl.send || ctrl.vk != 0xA2 {
		t.Fatalf("ctrl plan = %+v", ctrl)
	}
	c := injector.plan(desktopInputEvent{
		Type:    "key",
		KeyCode: 0x06,
		Down:    true,
		Text:    "c",
	})
	if !c.send || c.vk != 0x43 {
		t.Fatalf("ctrl+c plan = %+v", c)
	}
	released := injector.releaseAll()
	if len(released) != 2 {
		t.Fatalf("releaseAll returned %d keys, want 2", len(released))
	}
}
