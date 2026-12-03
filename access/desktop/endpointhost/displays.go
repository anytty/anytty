package endpointhost

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"github.com/anytty/anytty/access/desktop"
)

// displayListTimeout bounds a helper probe. Offer creation must not hang when
// the ScreenCaptureKit helper is wedged; a failed probe falls back to the
// legacy single-display path.
const displayListTimeout = 5 * time.Second

// ListDisplays asks the native capture helper for the current display catalog.
// The helper emits JSON on stdout and exits without starting capture, so this
// works at offer creation time and does not need Screen Recording permission.
func ListDisplays(helper string) ([]desktop.DisplayInfo, error) {
	if helper == "" {
		return nil, fmt.Errorf("desktop: display helper path is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), displayListTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, helper, "-list-displays")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("desktop: display probe timed out: %w", ctx.Err())
		}
		return nil, fmt.Errorf(
			"desktop: display probe failed: %w: %s",
			err,
			bytes.TrimSpace(stderr.Bytes()),
		)
	}
	return parseDisplayList(stdout.Bytes())
}

// parseDisplayList accepts the helper's {"displays":[...]} envelope and the
// bare array form used by older or third-party helpers.
func parseDisplayList(data []byte) ([]desktop.DisplayInfo, error) {
	var envelope struct {
		Displays []desktop.DisplayInfo `json:"displays"`
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("desktop: display probe returned empty output")
	}
	var displays []desktop.DisplayInfo
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &displays); err != nil {
			return nil, fmt.Errorf("desktop: parse display list: %w", err)
		}
	} else {
		if err := json.Unmarshal(trimmed, &envelope); err != nil {
			return nil, fmt.Errorf("desktop: parse display list: %w", err)
		}
		displays = envelope.Displays
	}
	valid := displays[:0]
	for _, display := range displays {
		if display.Width <= 0 || display.Height <= 0 {
			continue
		}
		if display.PixelWidth <= 0 {
			display.PixelWidth = display.Width
		}
		if display.PixelHeight <= 0 {
			display.PixelHeight = display.Height
		}
		if display.Scale <= 0 {
			display.Scale = 1
		}
		if display.Name == "" {
			display.Name = fmt.Sprintf("Display %d", display.ID)
		}
		valid = append(valid, display)
	}
	return valid, nil
}

// selectDisplay resolves the client request against the offer-time catalog.
// Zero and stale ids both fall back to the primary display so a display that
// was disconnected between the offer and answer still produces a usable
// session instead of failing the whole open.
func selectDisplay(displays []desktop.DisplayInfo, requested uint32) (desktop.DisplayInfo, bool) {
	if len(displays) == 0 {
		return desktop.DisplayInfo{}, false
	}
	if requested != 0 {
		for _, display := range displays {
			if display.ID == requested {
				return display, true
			}
		}
	}
	for _, display := range displays {
		if display.Primary {
			return display, true
		}
	}
	return displays[0], true
}

// SelectDisplay resolves a client display id against a catalog. Zero and stale
// ids fall back to the primary display.
func SelectDisplay(displays []desktop.DisplayInfo, requested uint32) (desktop.DisplayInfo, bool) {
	return selectDisplay(displays, requested)
}

// DisplayInputBounds reports the point rectangle input should map into for a
// display descriptor.
func DisplayInputBounds(display desktop.DisplayInfo) DisplayBounds {
	return displayInputBounds(display)
}

// displayInputBounds converts point bounds from a display descriptor into the
// coordinate space CGEvent uses: global points with the main display's top-left
// origin. A zero-size display falls back to the main display.
func displayInputBounds(display desktop.DisplayInfo) DisplayBounds {
	if display.Width <= 0 || display.Height <= 0 {
		return MainDisplayBounds()
	}
	return DisplayBounds{
		X:      float64(display.X),
		Y:      float64(display.Y),
		Width:  float64(display.Width),
		Height: float64(display.Height),
	}
}

func defaultDisplayLister(source, helper string) func() ([]desktop.DisplayInfo, error) {
	if source != "screen" {
		return nil
	}
	return func() ([]desktop.DisplayInfo, error) {
		return ListDisplays(helper)
	}
}
