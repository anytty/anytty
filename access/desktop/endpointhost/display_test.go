package endpointhost

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
)

func testDisplays() []desktop.DisplayInfo {
	return []desktop.DisplayInfo{
		{
			ID: 2, Name: "DELL S2722QC",
			X: -224, Y: -1296, Width: 2304, Height: 1296,
			PixelWidth: 2304, PixelHeight: 1296, Scale: 2,
		},
		{
			ID: 1, Name: "Built-in Retina Display",
			X: 0, Y: 0, Width: 1710, Height: 1112,
			PixelWidth: 1710, PixelHeight: 1112, Primary: true, Scale: 2,
		},
	}
}

func TestParseDisplayListAcceptsEnvelopeAndNormalizes(t *testing.T) {
	displays, err := parseDisplayList([]byte(`{"displays":[
		{"id":7,"name":"","x":-100,"y":20,"width":1600,"height":900,"pixelWidth":0,"pixelHeight":0,"primary":false,"scale":0}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(displays) != 1 {
		t.Fatalf("displays = %d, want 1", len(displays))
	}
	display := displays[0]
	if display.Name != "Display 7" {
		t.Fatalf("name = %q, want fallback", display.Name)
	}
	if display.PixelWidth != 1600 || display.PixelHeight != 900 {
		t.Fatalf("pixel size = %dx%d, want point fallback", display.PixelWidth, display.PixelHeight)
	}
	if display.Scale != 1 {
		t.Fatalf("scale = %v, want 1", display.Scale)
	}
}

func TestParseDisplayListAcceptsBareArray(t *testing.T) {
	displays, err := parseDisplayList([]byte(`[{"id":1,"name":"Main","width":1280,"height":720,"primary":true}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(displays) != 1 || displays[0].ID != 1 {
		t.Fatalf("displays = %+v, want one id=1", displays)
	}
}

func TestSelectDisplayFallsBackToPrimary(t *testing.T) {
	selected, ok := SelectDisplay(testDisplays(), 2)
	if !ok || selected.ID != 2 {
		t.Fatalf("requested display = %+v/%t, want id 2", selected, ok)
	}
	selected, ok = SelectDisplay(testDisplays(), 99)
	if !ok || selected.ID != 1 {
		t.Fatalf("stale display = %+v/%t, want primary fallback", selected, ok)
	}
	selected, ok = SelectDisplay(testDisplays(), 0)
	if !ok || selected.ID != 1 {
		t.Fatalf("default display = %+v/%t, want primary fallback", selected, ok)
	}
}

func TestScreenVideoSizeForSecondaryDisplayPreservesAspect(t *testing.T) {
	width, height := ScreenVideoSizeForDisplay(1280, testDisplays()[0])
	if width != 1280 || height != 720 {
		t.Fatalf("secondary video size = %dx%d, want 1280x720", width, height)
	}
	portrait := desktop.DisplayInfo{Width: 1080, Height: 1920, PixelWidth: 2160, PixelHeight: 3840}
	width, height = ScreenVideoSizeForDisplay(1280, portrait)
	if width != 1280 || height != 2276 {
		t.Fatalf("portrait video size = %dx%d, want 1280x2276", width, height)
	}
}

func TestNativeScreenCaptureCommandIncludesDisplayID(t *testing.T) {
	cmd := NativeScreenCaptureCommandForDisplay(
		"anytty-screen-capture", 1280, 720, 30, 8000, "h265", 42,
	)
	args := strings.Join(cmd.Args, " ")
	for _, want := range []string{
		"-display-id 42", "-width 1280", "-height 720", "-codec hevc", "-framed",
	} {
		if !strings.Contains(args, want) {
			t.Fatalf("command args %q missing %q", args, want)
		}
	}
	legacy := NativeScreenCaptureCommand("anytty-screen-capture", 1280, 720, 30, 8000, "h264")
	if strings.Contains(strings.Join(legacy.Args, " "), "-display-id") {
		t.Fatalf("legacy command unexpectedly selected a display: %v", legacy.Args)
	}
}

func TestListDisplaysRunsHelperMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is unavailable on Windows")
	}
	helper := filepath.Join(t.TempDir(), "helper")
	script := "#!/bin/sh\n" +
		`[ "$1" = "-list-displays" ] || exit 2` + "\n" +
		`printf '%s' '{"displays":[{"id":3,"name":"Side","width":1600,"height":900,"pixelWidth":3200,"pixelHeight":1800,"primary":true,"scale":2}]}'` + "\n"
	if err := os.WriteFile(helper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	displays, err := ListDisplays(helper)
	if err != nil {
		t.Fatal(err)
	}
	if len(displays) != 1 || displays[0].ID != 3 || displays[0].Name != "Side" {
		t.Fatalf("displays = %+v", displays)
	}
}

func TestHostOfferCarriesDisplayCatalogAndSelection(t *testing.T) {
	var capturedDisplayID uint32
	host, err := New(Config{
		Source: "screen",
		DisplayLister: func() ([]desktop.DisplayInfo, error) {
			return testDisplays(), nil
		},
		CaptureCommandForDisplay: func(_, _, _, _ int, _ string, displayID uint32) *exec.Cmd {
			capturedDisplayID = displayID
			return exec.Command("true")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	endpoint, offer, err := host.Open(ctx, desktop.OpenRequest{
		DisplayID: 2,
		Width:     1280,
	}, newFakeMediaSink())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = endpoint.Close() }()
	session, ok := endpoint.(*Session)
	if !ok {
		t.Fatalf("endpoint type = %T", endpoint)
	}
	if offer.SelectedDisplayID != 2 || len(offer.Displays) != 2 {
		t.Fatalf("offer display metadata = %+v", offer)
	}
	if offer.Width != 1280 || offer.Height != 720 {
		t.Fatalf("offer video size = %dx%d, want 1280x720", offer.Width, offer.Height)
	}
	if session.inputBounds != (DisplayBounds{X: -224, Y: -1296, Width: 2304, Height: 1296}) {
		t.Fatalf("session input bounds = %+v", session.inputBounds)
	}
	if capturedDisplayID != 0 {
		// Capture only starts after Start; this test is about the open result.
		t.Fatalf("capture started before answer with display %d", capturedDisplayID)
	}
}

func TestHostOfferFallsBackWhenRequestedDisplayIsGone(t *testing.T) {
	host, err := New(Config{
		Source: "screen",
		DisplayLister: func() ([]desktop.DisplayInfo, error) {
			return testDisplays(), nil
		},
		CaptureCommandForDisplay: func(_, _, _, _ int, _ string, _ uint32) *exec.Cmd {
			return exec.Command("true")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	endpoint, offer, err := host.Open(ctx, desktop.OpenRequest{DisplayID: 99}, newFakeMediaSink())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = endpoint.Close() }()
	if offer.SelectedDisplayID != 1 {
		t.Fatalf("selected display = %d, want primary fallback 1", offer.SelectedDisplayID)
	}
}

func TestNormalizedInputMapsToDisplayOrigin(t *testing.T) {
	bounds := DisplayBounds{X: -224, Y: -1296, Width: 2304, Height: 1296}
	x, y := mapNormalizedPoint(bounds, 0.25, 0.5)
	if x != 352 || y != -648 {
		t.Fatalf("normalized point = %v,%v, want 352,-648", x, y)
	}
	x, y = mapNormalizedPoint(bounds, -1, 2)
	if x != bounds.X || y != bounds.Y+bounds.Height {
		t.Fatalf("clamped point = %v,%v, want display corners", x, y)
	}
}
