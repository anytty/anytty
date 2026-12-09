package enginehost

import "testing"

func TestEnqueueDesktopFrameDropSignalsDamage(t *testing.T) {
	frames := make(chan []byte, 2)
	frames <- []byte("old-1")
	frames <- []byte("old-2")
	if enqueueDesktopFrame(frames, []byte("newest")) {
		t.Fatal("enqueue should report the drop")
	}
	if got := string(<-frames); got != desktopVideoDamageMarker {
		t.Fatalf("first frame after drop = %q, want damage marker", got)
	}
	if got := string(<-frames); got != "newest" {
		t.Fatalf("newest frame = %q, want newest", got)
	}
}
