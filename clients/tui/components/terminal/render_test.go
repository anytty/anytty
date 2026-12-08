package terminal

import (
	"reflect"
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/render"
)

func lineAt(t *testing.T, lines []render.Line, x, y int) render.Line {
	t.Helper()
	for _, line := range lines {
		if line.X == x && line.Y == y {
			return line
		}
	}
	t.Fatalf("no line at (%d,%d) in %+v", x, y, lines)
	return render.Line{}
}

func TestRenderUnfocusedGolden(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Title: "main", Inset: 1})
	component.SetScreen(ScreenFromText([]string{"hi", "yo"}, render.TokenDefault))

	lines := component.Render(12, 4)
	if len(lines) != 10 {
		t.Fatalf("lines = %+v, want 10 runs", lines)
	}
	top := lineAt(t, lines, 0, 0)
	if top.Text != "┌" || top.Style != render.TokenBorder {
		t.Fatalf("top left = %+v", top)
	}
	label := lineAt(t, lines, 1, 0)
	if label.Text != " main " || label.Style != render.TokenBorder {
		t.Fatalf("title = %+v, want muted ' main '", label)
	}
	rule := lineAt(t, lines, 7, 0)
	if rule.Text != "────┐" || rule.Style != render.TokenBorder {
		t.Fatalf("top rule = %+v, want '────┐'", rule)
	}
	if got := lineAt(t, lines, 1, 1); got.Text != "hi        " || got.Style != render.TokenDefault {
		t.Fatalf("content row 0 = %+v, want 'hi' plus the opaque 8-column tail", got)
	}
	if got := lineAt(t, lines, 0, 1); got.Text != "│" || got.Style != render.TokenBorder {
		t.Fatalf("left border row 0 = %+v", got)
	}
	if got := lineAt(t, lines, 11, 1); got.Text != "│" {
		t.Fatalf("right border row 0 = %+v, want x=11", got)
	}
	if got := lineAt(t, lines, 1, 2); got.Text != "yo        " {
		t.Fatalf("content row 1 = %+v, want 'yo' plus the opaque 8-column tail", got)
	}
	if got := lineAt(t, lines, 11, 2); got.Text != "│" {
		t.Fatalf("right border row 1 = %+v", got)
	}
	if got := lineAt(t, lines, 0, 3); got.Text != "└──────────┘" || got.Style != render.TokenBorder {
		t.Fatalf("bottom = %+v", got)
	}
}

func TestRenderDimmedPanelUsesMutedStyles(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Dimmed: true, Inset: 0, InsetSet: true})
	component.SetScreen(ScreenFromText([]string{"hello"}, render.TokenDefault))
	lines := component.Render(5, 1)
	if len(lines) != 1 || lines[0].Style != render.TokenMuted {
		t.Fatalf("dimmed default line = %+v, want muted style", lines)
	}
}

func TestRenderFocusedUsesAccentAndMarker(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Title: "main", Focused: true, Inset: 1})
	component.SetScreen(ScreenFromText([]string{"x"}, render.TokenDefault))

	lines := component.Render(12, 3)
	label := lineAt(t, lines, 1, 0)
	if label.Text != " ▎main " || label.Style != render.TokenBorderFocus {
		t.Fatalf("focused title = %+v, want accent ' ▎main '", label)
	}
	if got := lineAt(t, lines, 8, 0); got.Text != "───┐" || got.Style != render.TokenBorderFocus {
		t.Fatalf("focused rule = %+v, want accent '───┐'", got)
	}
	if got := lineAt(t, lines, 0, 1); got.Text != "│" || got.Style != render.TokenBorderFocus {
		t.Fatalf("focused left border = %+v", got)
	}
}

func TestRenderExitedBadge(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Title: "main", Exited: true, ExitCode: 7, Inset: 1})
	component.SetScreen(ScreenFromText([]string{"x"}, render.TokenDefault))

	lines := component.Render(12, 3)
	label := lineAt(t, lines, 1, 0)
	if label.Text != " main [ex " || label.Style != render.TokenBorderDead {
		t.Fatalf("exited title = %+v, want warning clipped ' main [ex '", label)
	}
	if got := lineAt(t, lines, 11, 0); got.Text != "┐" || got.Style != render.TokenBorderDead {
		t.Fatalf("exited top rule = %+v", got)
	}
}

func TestRenderScrolledTitle(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Title: "main", Scrolled: true, ScrollOffset: 3, Inset: 1})
	component.SetScreen(ScreenFromText([]string{"x"}, render.TokenDefault))

	lines := component.Render(20, 3)
	label := lineAt(t, lines, 1, 0)
	if label.Text != " main [↑3] " || label.Style != render.TokenBorder {
		t.Fatalf("scrolled title = %+v, want ' main [↑3] '", label)
	}
	if got := lineAt(t, lines, 12, 0); got.Text != "───────┐" {
		t.Fatalf("scrolled rule = %+v, want 7 dashes + corner", got)
	}
}

func TestRenderEmojiRowKeepsCluster(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Title: "", Inset: 1})
	component.SetScreen(ScreenFromText([]string{"a👨‍👩‍👧‍👦"}, render.TokenDefault))

	lines := component.Render(6, 3)
	content := lineAt(t, lines, 1, 1)
	if content.Text != "a👨‍👩‍👧‍👦 " {
		t.Fatalf("content = %q, want intact family cluster plus the opaque tail", content.Text)
	}
	if render.DisplayWidth(content.Text) != 4 {
		t.Fatalf("content width = %d, want 4 (3 glyph columns + 1 fill)", render.DisplayWidth(content.Text))
	}
	if got := lineAt(t, lines, 5, 1); got.Text != "│" {
		t.Fatalf("right border = %+v", got)
	}
}

// TestRenderDropsWideClusterAtContentEdge pins the opaque-edge rule: a wide
// cluster that does not fit in the remaining columns is dropped whole, and the
// columns it would have needed are fill blanks, never a hole in the extent.
func TestRenderDropsWideClusterAtContentEdge(t *testing.T) {
	component := New(nil, nil)
	component.SetScreen(ScreenFromText([]string{"a👨‍👩‍👧‍👦"}, render.TokenDefault))
	component.SetProps(Props{Inset: 1})

	lines := component.Render(4, 3)
	content := lineAt(t, lines, 1, 1)
	if content.Text != "a " {
		t.Fatalf("content = %q, want family dropped and the leftover column filled", content.Text)
	}
	// The run starts at the content inset and spans both content columns, so
	// the cell the family would have half-covered is painted, not transparent.
	if end := content.X + render.DisplayWidth(content.Text); end != 3 {
		t.Fatalf("content run ends at column %d, want 3 (both content columns)", end)
	}

	narrow := component.Render(5, 3)
	fits := lineAt(t, narrow, 1, 1)
	if fits.Text != "a👨‍👩‍👧‍👦" {
		t.Fatalf("content = %q, want family kept at 3-cell content width", fits.Text)
	}
}

func TestRenderWithoutChromeWhenTooSmall(t *testing.T) {
	component := New(nil, nil)
	component.SetScreen(ScreenFromText([]string{"ab"}, render.TokenDefault))
	lines := component.Render(2, 1)
	if len(lines) != 1 || lines[0] != (render.Line{X: 0, Y: 0, Text: "ab", Style: render.TokenDefault}) {
		t.Fatalf("lines = %+v, want raw content without chrome", lines)
	}
	if got := component.Render(0, 1); got != nil {
		t.Fatalf("zero width render = %+v, want nil", got)
	}
}

func TestRenderHonorsDeclaredInset(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Inset: 2})
	component.SetScreen(ScreenFromText([]string{"hi"}, render.TokenDefault))

	lines := component.Render(8, 5)
	content := lineAt(t, lines, 2, 2)
	if content.Text != "hi  " {
		t.Fatalf("content = %+v, want inset 2 offset and the opaque tail", content)
	}
	for _, line := range lines {
		switch line.Text {
		case "│", "┌", "┐", "└", "┘":
			t.Fatalf("inset 2 reserves chrome without drawing the 1-cell border: %+v", line)
		}
	}
}

func TestRenderVisibleRowsFeedScrollWindow(t *testing.T) {
	history := &fakeHistory{lines: []string{"h1", "h2", "h3", "h4", "h5", "h6"}}
	component := New(history, nil)
	component.SetScreen(ScreenFromText([]string{"l1", "l2"}, render.TokenDefault))
	component.Render(10, 4) // content height = 2
	if _, err := component.Scroll(1); err != nil {
		t.Fatalf("Scroll: %v", err)
	}
	if len(history.calls) != 1 || history.calls[0] != (historyCall{offset: 1, rows: 2}) {
		t.Fatalf("history calls = %+v, want [{1 2}]", history.calls)
	}
}

// TestRenderChromePropsOverrideDefaults pins the M3 contract: a
// program-declared chrome.border/border_focus/border_dead wins over the
// built-in token, while chrome.title/chrome.badge color the title and the
// badges independently.
func TestRenderChromePropsOverrideDefaults(t *testing.T) {
	chrome := map[string]string{
		PropBorder:      "fg:#565f89",
		PropTitle:       "fg:#c0caf5",
		PropBorderFocus: "fg:#7aa2f7;bold",
		PropBorderDead:  "fg:#db4b4b",
		PropBadge:       "fg:#e0af68",
	}

	unfocused := New(nil, nil)
	unfocused.SetProps(Props{Title: "main", Chrome: chrome})
	unfocused.SetScreen(ScreenFromText([]string{"hi"}, render.TokenDefault))
	lines := unfocused.Render(12, 3)
	if got := lineAt(t, lines, 0, 0); got.Text != "┌" || got.Style != "fg:#565f89" {
		t.Fatalf("prop border corner = %+v, want chrome.border", got)
	}
	if got := lineAt(t, lines, 1, 0); got.Text != " main " || got.Style != "fg:#c0caf5" {
		t.Fatalf("prop title = %+v, want chrome.title", got)
	}
	if got := lineAt(t, lines, 7, 0); got.Text != "────┐" || got.Style != "fg:#565f89" {
		t.Fatalf("prop border rule = %+v, want chrome.border", got)
	}
	if got := lineAt(t, lines, 0, 1); got.Text != "│" || got.Style != "fg:#565f89" {
		t.Fatalf("prop border side = %+v, want chrome.border", got)
	}

	focused := New(nil, nil)
	focused.SetProps(Props{Title: "main", Focused: true, Chrome: chrome})
	focused.SetScreen(ScreenFromText([]string{"hi"}, render.TokenDefault))
	lines = focused.Render(12, 3)
	if got := lineAt(t, lines, 1, 0); got.Text != " ▎main " || got.Style != "fg:#c0caf5" {
		t.Fatalf("focused title = %+v, want chrome.title", got)
	}
	if got := lineAt(t, lines, 8, 0); got.Text != "───┐" || got.Style != "fg:#7aa2f7;bold" {
		t.Fatalf("focused rule = %+v, want chrome.border_focus", got)
	}

	exited := New(nil, nil)
	exited.SetProps(Props{Title: "main", Exited: true, ExitCode: 7, Chrome: chrome})
	exited.SetScreen(ScreenFromText([]string{"hi"}, render.TokenDefault))
	lines = exited.Render(12, 3)
	if got := lineAt(t, lines, 0, 1); got.Text != "│" || got.Style != "fg:#db4b4b" {
		t.Fatalf("exited border = %+v, want chrome.border_dead", got)
	}
}

// TestRenderBadgeUsesChromeBadge checks that the badges keep the badge color
// while the base title keeps the title color (the label splits into runs).
func TestRenderBadgeUsesChromeBadge(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{
		Title:        "main",
		Exited:       true,
		ExitCode:     7,
		Scrolled:     true,
		ScrollOffset: 3,
		Chrome: map[string]string{
			PropTitle: "fg:#c0caf5",
			PropBadge: "fg:#e0af68",
		},
	})
	component.SetScreen(ScreenFromText([]string{"x"}, render.TokenDefault))

	lines := component.Render(24, 3)
	label := lineAt(t, lines, 1, 0)
	if label.Text != " main" || label.Style != "fg:#c0caf5" {
		t.Fatalf("title run = %+v, want ' main' in chrome.title", label)
	}
	badge := lineAt(t, lines, 6, 0)
	if badge.Text != " [exited 7] [↑3]" || badge.Style != "fg:#e0af68" {
		t.Fatalf("badge run = %+v, want both badges in chrome.badge", badge)
	}
}

// TestRenderBadgeTruncationStaysByteIdentical checks the M3 default shape:
// without props the label is the single v1 run, even when truncation cuts
// into the badge.
func TestRenderBadgeTruncationStaysByteIdentical(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Title: "main", Exited: true, ExitCode: 7})
	component.SetScreen(ScreenFromText([]string{"x"}, render.TokenDefault))

	lines := component.Render(12, 3)
	label := lineAt(t, lines, 1, 0)
	if label.Text != " main [ex " || label.Style != render.TokenBorderDead {
		t.Fatalf("truncated badge label = %+v, want the v1 single run", label)
	}
}

// TestRenderUnknownChromeKeysAreIgnored pins the "component interprets, host
// passes through" rule: unknown keys and junk names change nothing.
func TestRenderUnknownChromeKeysAreIgnored(t *testing.T) {
	plain := New(nil, nil)
	plain.SetProps(Props{Title: "main", Focused: true})
	plain.SetScreen(ScreenFromText([]string{"hi"}, render.TokenDefault))

	withJunk := New(nil, nil)
	withJunk.SetProps(Props{
		Title:   "main",
		Focused: true,
		Chrome:  map[string]string{"chrome.nope": "fg:#ff0000", "not-a-style": "junk"},
	})
	withJunk.SetScreen(ScreenFromText([]string{"hi"}, render.TokenDefault))

	if got, want := withJunk.Render(12, 3), plain.Render(12, 3); !reflect.DeepEqual(got, want) {
		t.Fatalf("unknown chrome keys changed the render:\n got %+v\nwant %+v", got, want)
	}
}

func TestRenderCopyOverlay(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{
		Title: "main",
		Inset: 1,
		Chrome: map[string]string{
			PropCopySelection:      "0,1,3",
			PropCopyMatch:          "1,0,1",
			PropCopyCursor:         "0,2",
			PropCopyStyleSelection: "fg:ansi:8;bg:ansi:3",
			PropCopyStyleMatch:     "fg:#fde68a;underline",
			PropCopyStyleCursor:    "reverse",
		},
	})
	component.SetScreen(ScreenFromText([]string{"abcd", "ef"}, render.TokenDefault))

	lines := component.Render(12, 4)
	// Selection paints "bcd" (cols 1..3) with the program style, and the
	// cursor cell (0,2) repaints "c" on top.
	if got := lineAt(t, lines, 2, 1); got.Text != "bcd" || got.Style != render.Token("fg:ansi:8;bg:ansi:3") {
		t.Fatalf("selection run = %+v", got)
	}
	if got := lineAt(t, lines, 3, 1); got.Text != "c" || got.Style != render.Token("reverse") {
		t.Fatalf("cursor cell = %+v", got)
	}
	// Match paints "ef" on row 1 (cols 0..1) with its own style; the overlay
	// is emitted after the content, so the last run at that cell wins.
	var match render.Line
	for _, line := range lines {
		if line.X == 1 && line.Y == 2 {
			match = line
		}
	}
	if match.Text != "ef" || match.Style != render.Token("fg:#fde68a;underline") {
		t.Fatalf("match run = %+v", match)
	}
	// No copy props: the content keeps its own style.
	plain := New(nil, nil)
	plain.SetProps(Props{Title: "main", Inset: 1})
	plain.SetScreen(ScreenFromText([]string{"abcd"}, render.TokenDefault))
	for _, line := range plain.Render(12, 3) {
		if line.Text == "abcd" && line.Style != render.TokenDefault {
			t.Fatalf("plain content restyled: %+v", line)
		}
	}
}

func TestRenderCopySelectionFillsRowTail(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{
		Title: "main",
		Inset: 1,
		Chrome: map[string]string{
			PropCopySelection:      "0,1,9",
			PropCopyStyleSelection: "fg:ansi:8;bg:ansi:3",
		},
	})
	component.SetScreen(ScreenFromText([]string{"abcd"}, render.TokenDefault))

	lines := component.Render(12, 3)
	// Text cells carry the selection style, then the blank tail up to column
	// 9 is filled with the same background (the old renderer's selection fill).
	var tail render.Line
	for _, line := range lines {
		if line.Y == 1 && line.X == 5 {
			tail = line
		}
	}
	if strings.TrimSpace(tail.Text) != "" || len(tail.Text) != 6 || tail.Style != render.Token("fg:ansi:8;bg:ansi:3") {
		t.Fatalf("selection tail fill = %+v, want 6 styled spaces at x=5", tail)
	}
	delete(component.props.Chrome, PropCopySelection)
	plain := component.Render(12, 3)
	for _, line := range plain {
		if strings.TrimSpace(line.Text) == "" && len(line.Text) > 1 && line.Y == 1 && line.X == 5 {
			t.Fatalf("fill painted without a selection: %+v", line)
		}
	}
}

// TestRenderCopyCursorShowsOverBlankShortRow pins the GAP 2 fix: the legacy
// copy cursor is an always-visible block cursor clamped to the frozen viewport
// (render.copyHistoryCursor), so copy.cursor must still emit a cursor cell when
// the target column lies beyond a short row's cells (no TailFill). Before the
// fix cellAtColumn returned ok=false and the cursor silently vanished.
func TestRenderCopyCursorShowsOverBlankShortRow(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{
		Title: "main",
		Inset: 1,
		Chrome: map[string]string{
			PropCopyCursor:      "0,7",
			PropCopyStyleCursor: "reverse",
		},
	})
	// The row has only four cells; column 7 is past the end.
	component.SetScreen(ScreenFromText([]string{"abcd"}, render.TokenDefault))

	lines := component.Render(12, 3)
	if got := lineAt(t, lines, 1+7, 1); got.Text != " " || got.Style != render.Token("reverse") {
		t.Fatalf("blank-column cursor = %+v, want a reverse space at x=8", got)
	}
}

// TestRenderContentOffsetInertByDefault pins the byte-identical contract: absent
// content.offset/content.size renders exactly as before and FramingFromProps
// reports no shift.
func TestRenderContentOffsetInertByDefault(t *testing.T) {
	plain := New(nil, nil)
	plain.SetProps(Props{Title: "main", Focused: true})
	plain.SetScreen(ScreenFromText([]string{"hello", "world"}, render.TokenDefault))

	explicit := New(nil, nil)
	explicit.SetProps(Props{
		Title:   "main",
		Focused: true,
		Chrome:  map[string]string{PropContentOffset: "0,0"},
	})
	explicit.SetScreen(ScreenFromText([]string{"hello", "world"}, render.TokenDefault))

	if got, want := explicit.Render(12, 4), plain.Render(12, 4); !reflect.DeepEqual(got, want) {
		t.Fatalf("explicit zero offset changed the render:\n got %+v\nwant %+v", got, want)
	}
	for _, chrome := range []map[string]string{nil, {PropContentOffset: "0,0"}} {
		if _, _, shifted := FramingFromProps(chrome); shifted {
			t.Fatalf("chrome %v must be unshifted", chrome)
		}
	}
	if dx, dy, shifted := FramingFromProps(map[string]string{PropContentOffset: "2,0"}); !shifted || dx != 2 || dy != 0 {
		t.Fatalf("FramingFromProps(2,0) = (%d,%d,%v), want (2,0,true)", dx, dy, shifted)
	}
}

// TestRenderContentOffsetShiftsScreenAndStaysTransparentOutside pins the
// overlay contract: the component paints only its screen rectangle. Outside the
// extent the pane background (chrome.background dot field) shows through.
func TestRenderContentOffsetShiftsScreenAndStaysTransparentOutside(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{
		Inset: 0, InsetSet: true,
		Chrome: map[string]string{
			PropContentOffset: "1,1",
			PropContentSize:   "3,2",
			PropPlaceholder:   "fg:#3b2f63",
		},
	})
	component.SetScreen(ScreenFromText([]string{"abc", "def"}, render.TokenDefault))

	lines := component.Render(5, 4)
	if hasLineAt(lines, 0, 0) {
		t.Fatalf("row above the extent must stay transparent")
	}
	if got := lineAt(t, lines, 1, 1); got.Text != "abc" {
		t.Fatalf("shifted screen row 0 = %+v, want abc", got)
	}
	if got := lineAt(t, lines, 1, 2); got.Text != "def" {
		t.Fatalf("shifted screen row 1 = %+v, want def", got)
	}
	if hasLineAt(lines, 0, 1) || hasLineAt(lines, 4, 1) || hasLineAt(lines, 0, 3) {
		t.Fatalf("margins must stay transparent")
	}
}

// TestRenderContentOffsetNegativeClipsScreen pins a negative offset.
func TestRenderContentOffsetNegativeClipsScreen(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{
		Inset: 0, InsetSet: true,
		Chrome: map[string]string{
			PropContentOffset: "-1,-1",
			PropContentSize:   "3,2",
			PropPlaceholder:   "fg:#3b2f63",
		},
	})
	component.SetScreen(ScreenFromText([]string{"abc", "def"}, render.TokenDefault))

	lines := component.Render(3, 2)
	if got := lineAt(t, lines, 0, 0); got.Text != "ef" {
		t.Fatalf("negative offset row 0 = %+v, want 'ef'", got)
	}
	if hasLineAt(lines, 2, 0) || hasLineAt(lines, 0, 1) {
		t.Fatalf("outside the extent must stay transparent")
	}
}

// TestRenderContentOffsetLargerThanPane pins a footprint larger than the pane.
func TestRenderContentOffsetLargerThanPane(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{
		Inset: 0, InsetSet: true,
		Chrome: map[string]string{
			PropContentOffset: "2,0",
			PropContentSize:   "10,3",
			PropPlaceholder:   "fg:#3b2f63",
		},
	})
	component.SetScreen(ScreenFromText([]string{"0123456789", "ABCDEFGHIJ"}, render.TokenDefault))

	lines := component.Render(6, 2)
	if hasLineAt(lines, 0, 0) {
		t.Fatalf("left margin must stay transparent")
	}
	if got := lineAt(t, lines, 2, 0); got.Text != "0123" {
		t.Fatalf("shifted row 0 = %+v, want '0123'", got)
	}
	if got := lineAt(t, lines, 2, 1); got.Text != "ABCD" {
		t.Fatalf("shifted row 1 = %+v, want 'ABCD'", got)
	}
}

// TestRenderOutsideExtentStaysTransparent pins the whole margin rectangle.
func TestRenderOutsideExtentStaysTransparent(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{
		Inset: 0, InsetSet: true,
		Chrome: map[string]string{
			PropContentOffset: "0,0",
			PropContentSize:   "20,5",
			PropPlaceholder:   "fg:#3b2f63",
		},
	})
	rows := make([]string, 5)
	for i := range rows {
		rows[i] = strings.Repeat("x", 20)
	}
	component.SetScreen(ScreenFromText(rows, render.TokenDefault))

	const paneW, paneH = 30, 10
	lines := component.Render(paneW, paneH)
	for y := 0; y < 5; y++ {
		if hasLineAt(lines, 20, y) {
			t.Fatalf("row %d right margin must stay transparent", y)
		}
	}
	for y := 5; y < paneH; y++ {
		if hasLineAt(lines, 0, y) {
			t.Fatalf("row %d must stay transparent", y)
		}
	}
}

func hasLineAt(lines []render.Line, x, y int) bool {
	for _, line := range lines {
		if line.X == x && line.Y == y {
			return true
		}
	}
	return false
}

// columnsCovered is the number of display columns painted on row y.
func columnsCovered(lines []render.Line, y int) int {
	total := 0
	for _, line := range lines {
		if line.Y == y {
			total += render.DisplayWidth(line.Text)
		}
	}
	return total
}

// TestRenderFillsExtentRowToFullWidth pins the core P0-A rule: a content row
// covers every column of the content width, even when the text is shorter.
func TestRenderFillsExtentRowToFullWidth(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Inset: 0, InsetSet: true})
	component.SetScreen(ScreenFromText([]string{"a界"}, render.TokenDefault))

	lines := component.Render(4, 1)
	if got := columnsCovered(lines, 0); got != 4 {
		t.Fatalf("row covers %d columns, want exactly 4: %+v", got, lines)
	}
	if got := lineAt(t, lines, 0, 0); got.Text != "a界 " {
		t.Fatalf("row = %q, want %q", got.Text, "a界 ")
	}
}

// TestRenderWideClusterAtEdgePadsBlanks pins that a wide cluster which does not
// fit is replaced by fill blanks: the leftover column is an explicit space, not
// a transparent hole that would let the pane background through.
func TestRenderWideClusterAtEdgePadsBlanks(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Inset: 0, InsetSet: true})
	component.SetScreen(ScreenFromText([]string{"ab界"}, render.TokenDefault))

	lines := component.Render(3, 1)
	if got := columnsCovered(lines, 0); got != 3 {
		t.Fatalf("row covers %d columns, want exactly 3: %+v", got, lines)
	}
	row := lineAt(t, lines, 0, 0)
	if row.Text != "ab " {
		t.Fatalf("row = %q, want %q", row.Text, "ab ")
	}
	if !strings.HasSuffix(row.Text, " ") {
		t.Fatalf("row = %q, want the wide-cluster column filled with a space", row.Text)
	}
}

// TestRenderEmptyRowInsideExtentIsOpaque pins that an empty screen row still
// paints its whole content width.
func TestRenderEmptyRowInsideExtentIsOpaque(t *testing.T) {
	component := New(nil, nil)
	component.SetProps(Props{Inset: 0, InsetSet: true})
	component.SetScreen(ScreenFromText([]string{""}, render.TokenDefault))

	lines := component.Render(5, 1)
	row := lineAt(t, lines, 0, 0)
	if row.Text != "     " || row.Style != render.TokenDefault {
		t.Fatalf("empty row = %+v, want five default-styled spaces", row)
	}
	if got := columnsCovered(lines, 0); got != 5 {
		t.Fatalf("row covers %d columns, want exactly 5: %+v", got, lines)
	}
}

// TestRenderFillUsesScreenDefaultStyle pins that padding uses the screen's own
// background pen (contentRowLines fill / windowCells tail), never a hard-coded
// TokenDefault.
func TestRenderFillUsesScreenDefaultStyle(t *testing.T) {
	const bg = render.Token("bg:#112233")

	// Window path: the extent is narrower than the pane, so windowCells pads
	// the short row itself.
	windowed := New(nil, nil)
	windowed.SetProps(Props{
		Inset: 0, InsetSet: true,
		Chrome: map[string]string{
			PropContentOffset: "0,0",
			PropContentSize:   "2,1",
		},
	})
	windowed.SetScreen(Screen{
		Lines:        [][]Cell{{{Text: "a", Width: 1, Style: render.TokenDefault}}},
		DefaultStyle: bg,
	})
	lines := windowed.Render(4, 1)
	if got := lineAt(t, lines, 1, 0); got.Text != " " || got.Style != bg {
		t.Fatalf("window tail = %+v, want a %q space", got, bg)
	}

	// Legacy path: the extent covers the pane, so paintRow pads the row.
	live := New(nil, nil)
	live.SetProps(Props{Inset: 0, InsetSet: true})
	live.SetScreen(Screen{
		Lines:        [][]Cell{{{Text: "a", Width: 1, Style: render.TokenDefault}}},
		DefaultStyle: bg,
	})
	lines = live.Render(4, 1)
	if got := lineAt(t, lines, 1, 0); got.Text != "   " || got.Style != bg {
		t.Fatalf("live tail = %+v, want three %q spaces", got, bg)
	}
}

// TestPaintRowInheritsRowBackgroundForUnstyledBlanks pins the fix for the black
// patches at panel edges: a full-screen app paints its background once and
// then resets SGR, so cells it did not touch in the latest frame carry no
// style. The row must be filled with the app's own background, not the
// snapshot pen (usually the terminal default).
func TestPaintRowInheritsRowBackgroundForUnstyledBlanks(t *testing.T) {
	cells := []Cell{
		{Text: "x", Width: 1, Style: "fg:#ffffff;bg:#261b44"},
		{Text: " ", Width: 1},
		{Text: " ", Width: 1},
	}
	lines := paintRow(cells, 0, 0, 5, "")
	if len(lines) == 0 {
		t.Fatal("paintRow returned no lines")
	}
	if !strings.Contains(string(lines[0].Style), "bg:#261b44") {
		t.Fatalf("style = %q, want the row background bg:#261b44", lines[0].Style)
	}
	if got := render.DisplayWidth(lines[0].Text); got != 5 {
		t.Fatalf("covered %d columns, want 5", got)
	}
}

func TestPaintRowInheritsANSIRowBackground(t *testing.T) {
	cells := []Cell{
		{Text: "x", Width: 1, Style: "ansi:37;44;1"},
		{Text: " ", Width: 1},
		{Text: " ", Width: 1},
	}
	lines := paintRow(cells, 0, 0, 5, render.TokenDefault)
	if len(lines) < 2 {
		t.Fatalf("lines = %+v, want text run + background fill run", lines)
	}
	// Trailing blanks must inherit ONLY the ANSI background ("ansi:44"), never
	// leaking bold/foreground attributes from the text cell.
	tail := lines[len(lines)-1]
	if tail.Style != "ansi:44" {
		t.Fatalf("tail fill style = %q, want ansi:44", tail.Style)
	}
}
