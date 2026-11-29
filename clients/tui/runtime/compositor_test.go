package runtime

import (
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/render"

	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

func cellFrame(x, y int, text string) kernel.Frame {
	return kernel.Frame{
		Lines: []kernel.Line{{X: x, Y: y, Text: text}},
	}
}

func textPlacement(rect kernel.Rect, text string) Placement {
	return Placement{
		Rect:  rect,
		Lines: []render.Line{{X: 0, Y: 0, Text: text, Style: render.TokenDefault}},
	}
}

func TestCompositorZOrder(t *testing.T) {
	comp := NewCompositor(8, 2)
	base := cellFrame(0, 0, "program")
	program := base
	program.OverlayFrames = []kernel.Frame{cellFrame(0, 0, "overlay")}
	placements := []Placement{textPlacement(kernel.Rect{Width: 7, Height: 1}, "component")}
	notice := cellFrame(0, 0, "notice")
	core := cellFrame(0, 0, "core")

	steps := []struct {
		name       string
		program    kernel.Frame
		placements []Placement
		notice     *kernel.Frame
		core       *kernel.Frame
		want       string
	}{
		{"core wins", program, placements, &notice, &core, "c"},
		{"notice over overlay", program, placements, &notice, nil, "n"},
		{"overlay over component", program, placements, nil, nil, "o"},
		{"component covers program", base, placements, nil, nil, "c"},
	}
	for _, step := range steps {
		frame := comp.Compose(step.program, step.placements, step.notice, step.core)
		if got := frame.CellAt(0, 0).Text; got != step.want {
			t.Fatalf("%s: cell = %q, want %q", step.name, got, step.want)
		}
	}
	component := comp.Compose(base, placements, nil, nil)
	if got := component.CellAt(0, 0).Text; got != "c" || component.CellAt(1, 0).Text != "o" {
		t.Fatalf("component layer = %q%q, want component text", got, component.CellAt(1, 0).Text)
	}
}

func TestCompositorComponentInsideOverlaySurvives(t *testing.T) {
	comp := NewCompositor(10, 3)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "term", Pos: &kernel.Pos{X: 2, Y: 1},
			Size:    kernel.Size{Width: 6, Height: 2},
			Content: &kernel.Content{Self: "terminal:local:t"}},
		{ID: "hint", Pos: &kernel.Pos{X: 2, Y: 1},
			Size:    kernel.Size{Width: 4, Height: 1},
			Content: &kernel.Content{Text: "MASK"}},
	}}
	program := kernel.Layout(root, 10, 3)
	placement := textPlacement(kernel.Rect{X: 2, Y: 1, Width: 6, Height: 2}, "hello")
	frame := comp.Compose(program, []Placement{placement}, nil, nil)
	// The terminal's own pos overlay must not erase its component frame...
	if got := frame.CellAt(6, 1).Text; got != "o" {
		t.Fatalf("cell(6,1) = %q, want the component line to survive its overlay", got)
	}
	// ...while a sibling overlay declared later still paints above it.
	if got := frame.CellAt(2, 1).Text; got != "M" {
		t.Fatalf("cell(2,1) = %q, want the hint overlay on top", got)
	}
}

func TestCompositorComponentInsideNestedOverlay(t *testing.T) {
	comp := NewCompositor(12, 3)
	card := kernel.Node{ID: "card", Pos: &kernel.Pos{X: 0, Y: 0},
		Size: kernel.Size{Width: 12, Height: 3}, Flow: kernel.FlowStack}
	card.Children = []kernel.Node{
		{ID: "card-title", Pos: &kernel.Pos{X: 0, Y: 0},
			Size: kernel.Size{Width: 12, Height: 1}, Content: &kernel.Content{Text: "CARD"}},
		{ID: "card-term", Pos: &kernel.Pos{X: 1, Y: 1},
			Size:    kernel.Size{Width: 10, Height: 1},
			Content: &kernel.Content{Self: "terminal:local:t"}},
	}
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{card}}
	program := kernel.Layout(root, 12, 3)
	placement := textPlacement(kernel.Rect{X: 1, Y: 1, Width: 10, Height: 1}, "content")
	frame := comp.Compose(program, []Placement{placement}, nil, nil)
	if got := frame.CellAt(0, 0).Text; got != "C" {
		t.Fatalf("cell(0,0) = %q, want the card title line", got)
	}
	if got := frame.CellAt(1, 1).Text; got != "c" {
		t.Fatalf("cell(1,1) = %q, want the nested component inside the card", got)
	}
}

func TestCompositorPlacementFollowsTopmostOverlappingOverlay(t *testing.T) {
	comp := NewCompositor(12, 5)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "card-term", Pos: &kernel.Pos{X: 0, Y: 0},
			Size:    kernel.Size{Width: 12, Height: 5},
			Content: &kernel.Content{Self: "terminal:local:card"}},
		{ID: "float-term", Pos: &kernel.Pos{X: 2, Y: 1},
			Size:    kernel.Size{Width: 6, Height: 2},
			Content: &kernel.Content{Self: "terminal:local:float"}},
	}}
	program := kernel.Layout(root, 12, 5)
	placements := []Placement{
		textPlacement(kernel.Rect{X: 0, Y: 0, Width: 12, Height: 5}, "under"),
		textPlacement(kernel.Rect{X: 2, Y: 1, Width: 6, Height: 2}, "float"),
	}
	frame := comp.Compose(program, placements, nil, nil)
	// The later (topmost) overlapping overlay must own the float placement:
	// the earlier card-sized overlay blit would otherwise erase it, and the
	// float's own opaque fill would blank it with nothing to redraw.
	if got := frame.CellAt(2, 1).Text; got != "f" {
		t.Fatalf("cell(2,1) = %q, want the float component inside the card overlay", got)
	}
	if got := frame.CellAt(0, 0).Text; got != "u" {
		t.Fatalf("cell(0,0) = %q, want the card component outside the float", got)
	}
}

func TestCompositorClipsAndStaysTransparent(t *testing.T) {
	comp := NewCompositor(6, 1)
	base := cellFrame(0, 0, "abcd")
	frame := comp.Compose(base, []Placement{textPlacement(kernel.Rect{X: 2, Width: 2, Height: 1}, "WXYZ")}, nil, nil)
	if got := frame.CellAt(2, 0).Text; got != "W" {
		t.Fatalf("cell 2 = %q, want W", got)
	}
	if got := frame.CellAt(3, 0).Text; got != "X" {
		t.Fatalf("cell 3 = %q, want X", got)
	}

	// A placement that only paints its first cell leaves the rest of its rect
	// transparent: components are overlays and the background shows through.
	frame = comp.Compose(base, []Placement{textPlacement(kernel.Rect{X: 1, Width: 2, Height: 1}, "Q")}, nil, nil)
	if got := frame.CellAt(1, 0).Text; got != "Q" {
		t.Fatalf("cell 1 = %q, want Q", got)
	}
	if got := frame.CellAt(2, 0).Text; got != "c" {
		t.Fatalf("cell 2 = %q, want the base 'c' through the transparent overlay", got)
	}
}

// TestBlitPlacementClipsLeftEdge locks the left-edge clip: a line whose X is
// negative relative to the placement must be trimmed at the rect's left edge,
// not given a wider budget that paints over the neighbouring cells.
func TestBlitPlacementClipsLeftEdge(t *testing.T) {
	comp := NewCompositor(10, 1)
	rect := kernel.Rect{X: 2, Y: 0, Width: 4, Height: 1}

	frame := comp.Compose(kernel.Frame{}, []Placement{{
		Rect:  rect,
		Lines: []render.Line{{X: -1, Y: 0, Text: "abcdef", Style: render.TokenDefault}},
	}}, nil, nil)
	if cell := frame.CellAt(1, 0); !cell.Blank() {
		t.Fatalf("cell(1,0) = %+v, want the left neighbour untouched", cell)
	}
	for i, want := range []string{"b", "c", "d", "e"} {
		if got := frame.CellAt(rect.X+i, 0).Text; got != want {
			t.Fatalf("cell(%d,0) = %q, want %q", rect.X+i, got, want)
		}
	}
	if got := frame.CellAt(rect.X+rect.Width, 0).Text; got != "" {
		t.Fatalf("cell(%d,0) = %q, want the right neighbour untouched", rect.X+rect.Width, got)
	}

	// A wide cluster straddling the left edge is dropped whole; it must not
	// leave half a grapheme at the seam nor shift the rest of the run left.
	frame = comp.Compose(kernel.Frame{}, []Placement{{
		Rect:  rect,
		Lines: []render.Line{{X: -2, Y: 0, Text: "你ab", Style: render.TokenDefault}},
	}}, nil, nil)
	if cell := frame.CellAt(1, 0); !cell.Blank() {
		t.Fatalf("cell(1,0) = %+v, want the straddling wide cluster dropped", cell)
	}
	if got := frame.CellAt(rect.X, 0).Text; got != "a" {
		t.Fatalf("cell(%d,0) = %q, want %q", rect.X, got, "a")
	}

	// Rows above and below the rect stay untouched too.
	frame = comp.Compose(kernel.Frame{}, []Placement{{
		Rect:  kernel.Rect{X: 0, Y: 1, Width: 3, Height: 1},
		Lines: []render.Line{{X: 0, Y: -1, Text: "top"}, {X: 0, Y: 1, Text: "below"}},
	}}, nil, nil)
	for _, y := range []int{0, 2} {
		if cell := frame.CellAt(0, y); !cell.Blank() {
			t.Fatalf("cell(0,%d) = %+v, want the row outside the rect untouched", y, cell)
		}
	}
}

// TestComposeCoreOverlayKeepsBackground proves the overlay background layer is
// painted under the overlay's lines: a core (or notice) frame carrying
// chrome.background used to blit only its text, so the opaque fill vanished.
func TestComposeCoreOverlayKeepsBackground(t *testing.T) {
	comp := NewCompositor(4, 1)
	program := cellFrame(0, 0, "abcd")
	overlay := kernel.Frame{
		Backgrounds: []kernel.Line{{X: 0, Y: 0, Text: "....", Style: "overlay-bg"}},
		Lines:       []kernel.Line{{X: 0, Y: 0, Text: "X", Style: "fg"}},
	}
	for _, tc := range []struct {
		name   string
		notice *kernel.Frame
		core   *kernel.Frame
	}{
		{"core", nil, &overlay},
		{"notice", &overlay, nil},
	} {
		frame := comp.Compose(program, nil, tc.notice, tc.core)
		if cell := frame.CellAt(0, 0); cell.Text != "X" || cell.Style != render.Token("fg") {
			t.Fatalf("%s: cell(0,0) = %+v, want the overlay line over its background", tc.name, cell)
		}
		for x := 1; x < 4; x++ {
			cell := frame.CellAt(x, 0)
			if cell.Text != "." || cell.Style != render.Token("overlay-bg") {
				t.Fatalf("%s: cell(%d,0) = %+v, want the overlay background", tc.name, x, cell)
			}
		}
	}
}

func TestCompositorWideClusterAcrossFrames(t *testing.T) {
	comp := NewCompositor(8, 1)
	base := cellFrame(0, 0, "abcdef")
	frame := comp.Compose(base, []Placement{textPlacement(kernel.Rect{X: 1, Width: 4, Height: 1}, "你x")}, nil, nil)
	if cell := frame.CellAt(1, 0); cell.Text != "你" || cell.Width != 2 {
		t.Fatalf("wide head = %+v, want 你 width 2", cell)
	}
	if !frame.CellAt(2, 0).Continuation {
		t.Fatalf("wide continuation missing: %+v", frame.CellAt(2, 0))
	}
	if got := frame.CellAt(3, 0).Text; got != "x" {
		t.Fatalf("cell 3 = %q, want x", got)
	}

	// A wide grapheme that cannot fit at the destination edge is dropped
	// whole, and overwriting the head of a base wide cluster through
	// BlitFrame clears the orphan continuation.
	baseFrame := render.NewFrame(4, 1)
	baseFrame.Blit(render.Line{X: 0, Y: 0, Text: "abcd", Style: render.TokenDefault})
	head := render.NewFrame(2, 1)
	head.Blit(render.Line{X: 0, Y: 0, Text: "你", Style: render.TokenDefault})
	baseFrame.BlitFrame(head, 3, 0)
	if cell := baseFrame.CellAt(3, 0); !cell.Blank() {
		t.Fatalf("wide grapheme split at the edge: %+v", cell)
	}

	wideBase := render.NewFrame(4, 1)
	wideBase.Blit(render.Line{X: 0, Y: 0, Text: "你x", Style: render.TokenDefault})
	overlay := render.NewFrame(1, 1)
	overlay.Blit(render.Line{X: 0, Y: 0, Text: "y", Style: render.TokenDefault})
	wideBase.BlitFrame(overlay, 0, 0)
	if !wideBase.CellAt(1, 0).Blank() {
		t.Fatalf("orphan continuation survived: %+v", wideBase.CellAt(1, 0))
	}
	if got := wideBase.CellAt(2, 0).Text; got != "x" {
		t.Fatalf("cell 2 = %q, want x kept", got)
	}
}

func TestCompositorCursorPriority(t *testing.T) {
	comp := NewCompositor(8, 2)
	program := cellFrame(0, 0, "p")
	program.HasCursor = true
	program.CursorRect = kernel.Rect{X: 1, Y: 0, Width: 1, Height: 1}
	placement := Placement{
		Rect:          kernel.Rect{X: 4, Y: 1, Width: 3, Height: 1},
		Focused:       true,
		CursorVisible: true,
		CursorX:       1,
		CursorY:       0,
		CursorShape:   "bar",
	}
	core := cellFrame(0, 0, "core")
	core.HasCursor = true
	core.CursorRect = kernel.Rect{X: 2, Y: 1, Width: 1, Height: 1}

	frame := comp.Compose(program, []Placement{placement}, nil, &core)
	if x, y, visible := frame.Cursor(); !visible || x != 2 || y != 1 {
		t.Fatalf("core cursor = (%d,%d,%v), want (2,1,true)", x, y, visible)
	}

	frame = comp.Compose(program, []Placement{placement}, nil, nil)
	if x, y, visible := frame.Cursor(); !visible || x != 1 || y != 0 {
		t.Fatalf("program cursor = (%d,%d,%v), want (1,0,true)", x, y, visible)
	}

	noCursor := cellFrame(0, 0, "p")
	frame = comp.Compose(noCursor, []Placement{placement}, nil, nil)
	if x, y, visible := frame.Cursor(); !visible || x != 5 || y != 1 {
		t.Fatalf("terminal cursor = (%d,%d,%v), want (5,1,true)", x, y, visible)
	}
	if got := frame.CursorShape(); got != "bar" {
		t.Fatalf("terminal cursor shape = %q, want bar", got)
	}

	coreNoCursor := cellFrame(0, 0, "core")
	frame = comp.Compose(program, []Placement{placement}, nil, &coreNoCursor)
	if _, _, visible := frame.Cursor(); visible {
		t.Fatal("open core overlay without a cursor must hide the hardware cursor")
	}

	frame = comp.Compose(noCursor, nil, nil, nil)
	if _, _, visible := frame.Cursor(); visible {
		t.Fatal("no cursor source must keep the hardware cursor hidden")
	}
}

func TestSessionFrameBytesAreNotDuplicated(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 24, Rows: 4})
	h.sendView(view(1, 1, nil, false, textBox("body", "hello")))

	first := h.s.FrameBytes(nil, nil)
	if len(first) == 0 || !strings.Contains(string(first), "hello") {
		t.Fatalf("first frame bytes = %q, want the view text", first)
	}
	if second := h.s.FrameBytes(nil, nil); second != nil {
		t.Fatalf("unchanged frame emitted %q, want no bytes", second)
	}

	notice := cellFrame(0, 3, "!")
	if third := h.s.FrameBytes(nil, &notice); len(third) == 0 {
		t.Fatal("notice change must emit bytes")
	}
	if again := h.s.FrameBytes(nil, &notice); again != nil {
		t.Fatalf("stable notice emitted again: %q", again)
	}
}

func TestSessionFrameBytesReusesDoubleBuffer(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 24, Rows: 4})
	h.sendView(view(1, 1, nil, false, textBox("body", "hello")))
	h.s.FrameBytes(nil, nil)
	first := h.s.lastFrame
	h.s.FrameBytes(nil, nil)
	second := h.s.lastFrame
	if first == nil || second == nil || first == second {
		t.Fatal("successive frames should use two buffers")
	}
	if h.s.frameBuffer != first {
		t.Fatal("previous frame should become the reusable buffer")
	}
	h.s.FrameBytes(nil, nil)
	if h.s.lastFrame != first {
		t.Fatal("third frame should reuse the first buffer")
	}
}

func TestSessionFrameBytesTrackCursorOnlyChanges(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 24, Rows: 4})
	h.sendView(view(1, 1, nil, false, textBox("body", "hello")))

	placement := Placement{
		Rect:          kernel.Rect{X: 1, Y: 1, Width: 6, Height: 2},
		Lines:         []render.Line{{X: 0, Y: 0, Text: "term", Style: render.TokenDefault}},
		Focused:       true,
		CursorVisible: true,
		CursorX:       2,
		CursorY:       1,
	}
	if bytes := h.s.FrameBytes([]Placement{placement}, nil); len(bytes) == 0 {
		t.Fatal("initial component frame must emit bytes")
	}
	placement.CursorX = 3
	if bytes := h.s.FrameBytes([]Placement{placement}, nil); len(bytes) == 0 {
		t.Fatal("cursor move must emit bytes")
	}
	placement.CursorVisible = false
	if bytes := h.s.FrameBytes([]Placement{placement}, nil); len(bytes) == 0 {
		t.Fatal("cursor hide must emit bytes")
	}
	if bytes := h.s.FrameBytes([]Placement{placement}, nil); bytes != nil {
		t.Fatalf("stable hidden cursor emitted again: %q", bytes)
	}
}

func TestSessionFrameBytesSynchronizesComponentScroll(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 8, Rows: 4})
	h.sendView(view(1, 1, nil, false, textBox("body", "")))
	placement := Placement{
		Rect: kernel.Rect{Width: 8, Height: 4},
		Lines: []render.Line{
			{Y: 0, Text: "one"}, {Y: 1, Text: "two"},
			{Y: 2, Text: "three"}, {Y: 3, Text: "four"},
		},
	}
	if bytes := h.s.FrameBytes([]Placement{placement}, nil); len(bytes) == 0 {
		t.Fatal("initial component frame must emit bytes")
	}
	placement.Lines = []render.Line{
		{Y: 0, Text: "two"}, {Y: 1, Text: "three"},
		{Y: 2, Text: "four"}, {Y: 3, Text: "five"},
	}
	got := string(h.s.FrameBytes([]Placement{placement}, nil))
	begin, end := strings.Index(got, render.BeginSynchronizedOutput), strings.Index(got, render.EndSynchronizedOutput)
	if begin < 0 || end <= begin {
		t.Fatalf("component scroll frame = %q, want synchronized physical scroll", got)
	}
}

func TestSessionFrameBytesDoesNotPhysicallyScrollLiveTerminal(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 4, Rows: 4})
	h.sendView(view(1, 1, nil, false, textBox("body", "")))
	placement := Placement{
		Rect:        kernel.Rect{Width: 4, Height: 4},
		ContentRect: kernel.Rect{Width: 4, Height: 4},
		Lines: []render.Line{
			{Y: 0, Text: "row0", Style: render.TokenMuted},
			{Y: 1, Text: "row1", Style: render.TokenMuted},
			{Y: 2, Text: "row2", Style: render.TokenMuted},
			{Y: 3, Text: "row3", Style: render.TokenMuted},
		},
		DisableScrollOptimization: true,
	}
	if bytes := h.s.FrameBytes([]Placement{placement}, nil); len(bytes) == 0 {
		t.Fatal("initial live terminal frame must emit bytes")
	} else {
		initial := string(bytes)
		begin, end := strings.Index(initial, render.BeginSynchronizedOutput), strings.Index(initial, render.EndSynchronizedOutput)
		if begin < 0 || end <= begin {
			t.Fatalf("initial live terminal redraw was not emitted atomically: %q", initial)
		}
	}
	placement.Lines = []render.Line{
		{Y: 0, Text: "row1", Style: render.TokenMuted},
		{Y: 1, Text: "row2", Style: render.TokenMuted},
		{Y: 2, Text: "row3", Style: render.TokenMuted},
		{Y: 3, Text: "new!", Style: render.TokenMuted},
	}
	got := string(h.s.FrameBytes([]Placement{placement}, nil))
	if strings.Contains(got, render.ScrollRegion(0, 3)) || strings.Contains(got, render.ScrollUp) || strings.Contains(got, render.ScrollDown) {
		t.Fatalf("live terminal redraw used physical scroll: %q", got)
	}
	begin, end := strings.Index(got, render.BeginSynchronizedOutput), strings.Index(got, render.EndSynchronizedOutput)
	if begin < 0 || end <= begin {
		t.Fatalf("live terminal redraw was not emitted atomically: %q", got)
	}
	if !strings.Contains(got, "new!") {
		t.Fatalf("live terminal redraw omitted changed row: %q", got)
	}
}

func TestSessionFrameBytesKeepsPanelScrollLocal(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 12, Rows: 5})
	h.sendView(view(1, 1, nil, false, textBox("body", "")))
	placement := Placement{
		Rect:        kernel.Rect{X: 1, Y: 1, Width: 8, Height: 3},
		ContentRect: kernel.Rect{X: 2, Y: 1, Width: 4, Height: 3},
		Lines: []render.Line{
			{X: 1, Y: 0, Text: "abcd"}, {X: 1, Y: 1, Text: "efgh"}, {X: 1, Y: 2, Text: "ijkl"},
		},
	}
	if bytes := h.s.FrameBytes([]Placement{placement}, nil); len(bytes) == 0 {
		t.Fatal("initial component frame must emit bytes")
	}
	placement.Lines = []render.Line{
		{X: 1, Y: 0, Text: "efgh"}, {X: 1, Y: 1, Text: "ijkl"}, {X: 1, Y: 2, Text: "mnop"},
	}
	got := string(h.s.FrameBytes([]Placement{placement}, nil))
	if strings.Contains(got, render.ScrollRegion(1, 3)) {
		t.Fatalf("partial panel unexpectedly used full-width scroll region: %q", got)
	}
	if !strings.Contains(got, "mnop") {
		t.Fatalf("partial panel update omitted exposed row: %q", got)
	}
}

func TestSessionComposeFrameCoreNeverCovered(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 24, Rows: 4})
	h.sendView(view(1, 1, nil, false, textBox("body", "hello")))

	placement := textPlacement(kernel.Rect{Width: 8, Height: 2}, "terminal")
	core := cellFrame(0, 0, "confirm")
	h.s.OpenCoreOverlay(core)

	frame := h.s.ComposeFrame([]Placement{placement}, nil)
	if got := frame.CellAt(0, 0).Text; got != "c" {
		t.Fatalf("cell 0 = %q, want the core overlay on top", got)
	}
}

func TestSessionResizeReflowsAndRepaints(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 24, Rows: 4})
	h.sendView(view(1, 1, nil, false, textBox("body", "hello")))
	if bytes := h.s.FrameBytes(nil, nil); len(bytes) == 0 {
		t.Fatal("initial frame must emit bytes")
	}
	h.s.Resize(12, 2)
	if cols, rows := h.s.compositor.Size(); cols != 12 || rows != 2 {
		t.Fatalf("compositor size = %d×%d, want 12×2", cols, rows)
	}
	if bytes := h.s.FrameBytes(nil, nil); len(bytes) == 0 {
		t.Fatal("resize must force a repaint")
	}
}

// TestSessionResizeEmitsResizeEvent pins the SIGWINCH contract: a real
// viewport change must reach the program as a resize event (PROTOCOL §3, the
// program is the only one who can reflow its boxes), and an unchanged
// viewport must not emit anything.
func TestSessionResizeEmitsResizeEvent(t *testing.T) {
	h := newHarness(t, Options{ViewID: "v", Cols: 24, Rows: 4})
	h.sendView(view(1, 1, nil, false, textBox("body", "hello")))

	h.s.Resize(12, 2)
	var got *pb.ResizeEvent
	for _, m := range h.drain() {
		if ev, ok := m.(*pb.Event); ok && ev.GetResize() != nil {
			got = ev.GetResize()
		}
	}
	if got == nil {
		t.Fatal("Session.Resize must deliver a resize event to the program")
	}
	if got.GetCols() != 12 || got.GetRows() != 2 {
		t.Fatalf("resize event = %dx%d, want 12x2", got.GetCols(), got.GetRows())
	}

	h.s.Resize(12, 2)
	if msgs := h.drain(); len(msgs) != 0 {
		t.Fatalf("unchanged viewport emitted %d frames, want none", len(msgs))
	}
}

// TestComposeFillCoversEarlierSiblingText is the paint-order contract that the
// old two-pass renderer could not express: a stack child declared later fills
// its rectangle and covers the text of the earlier sibling. Backgrounds used to
// be painted as one global layer below every line, so the earlier text bled
// through.
func TestComposeFillCoversEarlierSiblingText(t *testing.T) {
	comp := NewCompositor(4, 1)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "label", Content: &kernel.Content{Text: "AAAA"}},
		{ID: "fill", Content: &kernel.Content{Props: map[string]string{
			"chrome.fill": "bg:#101010", "chrome.fill.glyph": "space",
		}}},
	}}
	program := kernel.Layout(root, 4, 1)
	if len(program.Paints) != 2 ||
		program.Paints[0].Op != kernel.OpText || program.Paints[1].Op != kernel.OpFill {
		t.Fatalf("paints = %+v, want earlier text then later fill", program.Paints)
	}
	frame := comp.Compose(program, nil, nil, nil)
	for x := 0; x < 4; x++ {
		cell := frame.CellAt(x, 0)
		if cell.Text != " " || cell.Style != render.Token("bg:#101010") {
			t.Fatalf("cell(%d,0) = %+v, want the later fill to cover the earlier text", x, cell)
		}
	}
}

// TestComposeOverlayDoesNotStealPlacement pins node-based ownership: a
// full-screen dialog `pos` overlay is declared after a regular-flow terminal
// pane. The terminal placement's NodeID is in the regular flow, so it is drawn
// below the dialog instead of being pulled into the dialog layer by the old
// bounding-box guess (which made the dialog's second row show terminal text).
func TestComposeOverlayDoesNotStealPlacement(t *testing.T) {
	comp := NewCompositor(12, 4)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "term", Content: &kernel.Content{Self: "terminal:local:t"}},
		{ID: "dialog", Pos: &kernel.Pos{}, Size: kernel.Size{Width: 12, Height: 4},
			Content: &kernel.Content{
				Lines: []string{"DIALOG0", "DIALOG1", "DIALOG2", "DIALOG3"},
				Props: map[string]string{"chrome.fill": "dialog-bg", "chrome.fill.glyph": "space"},
			}},
	}}
	program := kernel.Layout(root, 12, 4)
	term := textPlacement(kernel.Rect{Width: 12, Height: 4}, "TERM0")
	term.NodeID = "term"
	term.Lines = []render.Line{
		{X: 0, Y: 0, Text: "TERM0", Style: render.TokenDefault},
		{X: 0, Y: 1, Text: "TERM1", Style: render.TokenDefault},
	}

	frame := comp.Compose(program, []Placement{term}, nil, nil)
	for y, want := range []string{"DIALOG0", "DIALOG1", "DIALOG2", "DIALOG3"} {
		if got := frame.CellAt(0, y).Text; got != string(want[0]) {
			t.Fatalf("cell(0,%d) = %q, want %q: the dialog must cover the terminal", y, got, want[:1])
		}
	}
	if got := frame.CellAt(0, 0).Text; got != "D" {
		t.Fatalf("cell(0,0) = %q, want the dialog, the terminal placement must stay below it", got)
	}
}

// TestPlacementRoutedByNodeID pins group routing over geometry: the placement
// rect overflows the overlay bounds, but its NodeID belongs to the overlay, so
// it is drawn in that overlay layer (above the overlay's own fill).
func TestPlacementRoutedByNodeID(t *testing.T) {
	comp := NewCompositor(10, 4)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "overlay", Pos: &kernel.Pos{X: 2, Y: 1}, Size: kernel.Size{Width: 4, Height: 2},
			Content: &kernel.Content{Props: map[string]string{
				"chrome.fill": "card-bg", "chrome.fill.glyph": "space",
			}},
			Children: []kernel.Node{{ID: "pane"}}},
	}}
	program := kernel.Layout(root, 10, 4)
	placement := Placement{
		Rect:   kernel.Rect{Width: 10, Height: 4},
		NodeID: "pane",
		Lines: []render.Line{
			{X: 0, Y: 0, Text: "Q", Style: render.TokenDefault},
			{X: 2, Y: 1, Text: "Z", Style: render.TokenDefault},
		},
	}
	frame := comp.Compose(program, []Placement{placement}, nil, nil)
	if got := frame.CellAt(2, 1).Text; got != "Z" {
		t.Fatalf("cell(2,1) = %q, want Z drawn in the overlay layer above its fill", got)
	}
	if got := frame.CellAt(0, 0).Text; got != "Q" {
		t.Fatalf("cell(0,0) = %q, want the overflowing placement cell still drawn", got)
	}
}

// TestPlacementWithoutNodeIDKeepsLegacyGeometry keeps the compatibility path:
// a placement with no NodeID is still assigned by the old bounding-box rule, so
// hand-built frames and old callers render as before.
func TestPlacementWithoutNodeIDKeepsLegacyGeometry(t *testing.T) {
	comp := NewCompositor(6, 3)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "overlay", Pos: &kernel.Pos{}, Size: kernel.Size{Width: 6, Height: 3},
			Content: &kernel.Content{Props: map[string]string{
				"chrome.fill": "card-bg", "chrome.fill.glyph": "space",
			}}},
	}}
	program := kernel.Layout(root, 6, 3)
	// The rect lies inside the overlay; without a NodeID the legacy geometry
	// still places it in the overlay layer, above the fill.
	frame := comp.Compose(program, []Placement{textPlacement(kernel.Rect{Width: 6, Height: 3}, "LEG")}, nil, nil)
	if got := frame.CellAt(0, 0).Text; got != "L" {
		t.Fatalf("cell(0,0) = %q, want the legacy geometry placement above the overlay fill", got)
	}
}

// TestComposeCoreOverlayKeepsPaintFill proves notice/core frames are drawn
// through their ordered paints: the overlay's OpFill covers the program and its
// own OpText lands on top.
func TestComposeCoreOverlayKeepsPaintFill(t *testing.T) {
	comp := NewCompositor(4, 1)
	program := cellFrame(0, 0, "abcd")
	clip := kernel.Rect{Width: 4, Height: 1}
	overlay := kernel.Frame{Paints: []kernel.Paint{
		{Clip: clip, Op: kernel.OpFill, Glyph: " ", Style: "core-bg"},
		{Clip: clip, Op: kernel.OpText, X: 0, Y: 0, Text: "X", Style: "fg"},
	}}
	for _, tc := range []struct {
		name   string
		notice *kernel.Frame
		core   *kernel.Frame
	}{
		{"core", nil, &overlay},
		{"notice", &overlay, nil},
	} {
		frame := comp.Compose(program, nil, tc.notice, tc.core)
		if cell := frame.CellAt(0, 0); cell.Text != "X" || cell.Style != render.Token("fg") {
			t.Fatalf("%s: cell(0,0) = %+v, want the paint text over its fill", tc.name, cell)
		}
		for x := 1; x < 4; x++ {
			cell := frame.CellAt(x, 0)
			if cell.Text != " " || cell.Style != render.Token("core-bg") {
				t.Fatalf("%s: cell(%d,0) = %+v, want the paint fill", tc.name, x, cell)
			}
		}
	}
}

// TestComposeCursorHiddenWhenCovered pins the overlay rule: a focused pane's
// cursor must stop flashing when a later-declared `pos` overlay paints over its
// cell. The placement itself only covers its emitted cells; the overlay fill is
// the higher writer that wins.
func TestComposeCursorHiddenWhenCovered(t *testing.T) {
	comp := NewCompositor(12, 4)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "term", Content: &kernel.Content{Self: "terminal:local:t"}},
		{ID: "dialog", Pos: &kernel.Pos{}, Size: kernel.Size{Width: 12, Height: 4},
			Content: &kernel.Content{Props: map[string]string{
				"chrome.fill": "dialog-bg", "chrome.fill.glyph": "space",
			}}},
	}}
	program := kernel.Layout(root, 12, 4)
	placement := Placement{
		Rect:          kernel.Rect{Width: 12, Height: 4},
		NodeID:        "term",
		Focused:       true,
		CursorVisible: true,
		CursorX:       3,
		CursorY:       1,
	}
	frame := comp.Compose(program, []Placement{placement}, nil, nil)
	if x, y, visible := frame.Cursor(); visible {
		t.Fatalf("cursor = (%d,%d,%v), want hidden under the dialog fill", x, y, visible)
	}
	// The coverage helper must agree with the resolved policy.
	if rank, inside := comp.cursorCoverage(program, []Placement{placement}, nil, nil, 3, 1); !inside || rank < 0 {
		t.Fatalf("cursorCoverage = (%d,%v), want a writer inside the viewport", rank, inside)
	}
}

// TestComposeCursorVisibleWhenNotCovered is the other half: an overlay that does
// not write the cursor cell leaves the focused cursor visible.
func TestComposeCursorVisibleWhenNotCovered(t *testing.T) {
	comp := NewCompositor(12, 4)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "term", Content: &kernel.Content{Self: "terminal:local:t"}},
		{ID: "dialog", Pos: &kernel.Pos{}, Size: kernel.Size{Width: 4, Height: 1},
			Content: &kernel.Content{Props: map[string]string{
				"chrome.fill": "dialog-bg", "chrome.fill.glyph": "space",
			}}},
	}}
	program := kernel.Layout(root, 12, 4)
	placement := Placement{
		Rect:          kernel.Rect{Width: 12, Height: 4},
		NodeID:        "term",
		Focused:       true,
		CursorVisible: true,
		CursorX:       8,
		CursorY:       2,
		CursorShape:   "bar",
	}
	frame := comp.Compose(program, []Placement{placement}, nil, nil)
	if x, y, visible := frame.Cursor(); !visible || x != 8 || y != 2 {
		t.Fatalf("cursor = (%d,%d,%v), want (8,2,true)", x, y, visible)
	}
}

// TestComposeCursorOutsideViewportHides pins the viewport clip: a cursor whose
// cell is at x >= cols is hidden, never clamped to the last column.
func TestComposeCursorOutsideViewportHides(t *testing.T) {
	comp := NewCompositor(8, 2)
	for _, tc := range []struct {
		name string
		x, y int
	}{
		{"past right edge", 9, 0},
		{"past bottom edge", 0, 3},
		{"negative column", -1, 0},
	} {
		placement := Placement{
			Rect:          kernel.Rect{Width: 8, Height: 2},
			Focused:       true,
			CursorVisible: true,
			CursorX:       tc.x,
			CursorY:       tc.y,
		}
		frame := comp.Compose(kernel.Frame{}, []Placement{placement}, nil, nil)
		if x, y, visible := frame.Cursor(); visible {
			t.Fatalf("%s: cursor = (%d,%d,%v), want hidden, not clamped", tc.name, x, y, visible)
		}
	}
}

// TestComposeCursorPrefersCoreOverlay keeps the top priority: the core overlay's
// own cursor wins over the program and every placement.
func TestComposeCursorPrefersCoreOverlay(t *testing.T) {
	comp := NewCompositor(8, 2)
	program := cellFrame(0, 0, "p")
	program.HasCursor = true
	program.CursorRect = kernel.Rect{X: 1, Y: 0, Width: 1, Height: 1}
	placement := Placement{
		Rect:          kernel.Rect{X: 4, Y: 1, Width: 3, Height: 1},
		Focused:       true,
		CursorVisible: true,
		CursorX:       1,
		CursorY:       0,
	}
	core := cellFrame(0, 0, "core")
	core.HasCursor = true
	core.CursorRect = kernel.Rect{X: 2, Y: 1, Width: 1, Height: 1}
	core.CursorShape = "bar"

	frame := comp.Compose(program, []Placement{placement}, nil, &core)
	if x, y, visible := frame.Cursor(); !visible || x != 2 || y != 1 {
		t.Fatalf("cursor = (%d,%d,%v), want the core cursor at (2,1)", x, y, visible)
	}
	if got := frame.CursorShape(); got != "bar" {
		t.Fatalf("cursor shape = %q, want bar", got)
	}
}

// TestComposeCoreOverlayWithoutCursorHides keeps the existing modal rule: an open
// core overlay without a cursor suppresses every lower cursor source.
func TestComposeCoreOverlayWithoutCursorHides(t *testing.T) {
	comp := NewCompositor(8, 2)
	program := cellFrame(0, 0, "p")
	program.HasCursor = true
	program.CursorRect = kernel.Rect{X: 1, Y: 0, Width: 1, Height: 1}
	placement := Placement{
		Rect:          kernel.Rect{X: 4, Y: 1, Width: 3, Height: 1},
		Focused:       true,
		CursorVisible: true,
		CursorX:       1,
		CursorY:       0,
	}
	core := cellFrame(0, 0, "core")

	frame := comp.Compose(program, []Placement{placement}, nil, &core)
	if _, _, visible := frame.Cursor(); visible {
		t.Fatal("open core overlay without a cursor must hide the hardware cursor")
	}
}

// TestComposeProgramCursorSurvivesOwnPlacement locks the copy-mode contract: a
// program cursor declared on a terminal box is drawn from the program frame, and
// its own component placement (which paints the same cells) must not hide it.
// A program `pos` overlay that actually covers the cell still does.
func TestComposeProgramCursorSurvivesOwnPlacement(t *testing.T) {
	comp := NewCompositor(12, 4)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "term", Content: &kernel.Content{Self: "terminal:local:t"}},
	}}
	program := kernel.Layout(root, 12, 4)
	program.HasCursor = true
	program.CursorRect = kernel.Rect{X: 7, Y: 2, Width: 1, Height: 1}
	placement := Placement{
		Rect:          kernel.Rect{Width: 12, Height: 4},
		NodeID:        "term",
		Focused:       true,
		CursorVisible: true,
		CursorX:       1,
		CursorY:       1,
	}
	frame := comp.Compose(program, []Placement{placement}, nil, nil)
	if x, y, visible := frame.Cursor(); !visible || x != 7 || y != 2 {
		t.Fatalf("cursor = (%d,%d,%v), want the copy cursor at (7,2)", x, y, visible)
	}

	// A higher host layer (the notice) that writes the cell does hide it.
	notice := kernel.Frame{Paints: []kernel.Paint{{
		Clip: kernel.Rect{Width: 12, Height: 4}, Op: kernel.OpFill, Glyph: " ", Style: "notice-bg",
	}}}
	frame = comp.Compose(program, []Placement{placement}, &notice, nil)
	if _, _, visible := frame.Cursor(); visible {
		t.Fatal("program cursor under an opaque notice must hide")
	}
}

// TestComposeProgramCursorInsideOverlayTextStaysVisible locks the caret case the
// v3shell uses for prompt/copy cursors: the cursor is declared on a `pos` text
// run, so the run's own glyphs are drawn after the program flow layer. They are
// still the program's own layer and must not hide its caret.
func TestComposeProgramCursorInsideOverlayTextStaysVisible(t *testing.T) {
	comp := NewCompositor(10, 2)
	root := &kernel.Node{ID: "root", Flow: kernel.FlowStack, Children: []kernel.Node{
		{ID: "prompt", Pos: &kernel.Pos{}, Size: kernel.Size{Width: 5, Height: 1},
			Content: &kernel.Content{Text: "hello"},
			Cursor:  &kernel.Cursor{Row: 0, Col: 1, Shape: "bar"}},
	}}
	program := kernel.Layout(root, 10, 2)
	if !program.HasCursor || program.CursorRect.X != 1 || program.CursorRect.Y != 0 {
		t.Fatalf("program cursor = %+v, want (1,0)", program.CursorRect)
	}
	frame := comp.Compose(program, nil, nil, nil)
	if x, y, visible := frame.Cursor(); !visible || x != 1 || y != 0 {
		t.Fatalf("cursor = (%d,%d,%v), want the caret inside its own text run at (1,0)", x, y, visible)
	}
}
