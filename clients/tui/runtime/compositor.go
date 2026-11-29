package runtime

import (
	"log"
	"os"
	"strings"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/render"
)

// Placement is one builtin component instance in a composite: the absolute
// rect the kernel solved for its box plus the styled lines the component
// rendered at its own origin (relative coordinates). Lines outside the rect
// are clipped; the rect is opaque, so blank cells cover whatever is beneath.
type Placement struct {
	Rect kernel.Rect
	// NodeID is the box id that produced this placement. The compositor routes
	// it to the pos subtree that contains the box (program.OverlayOf(NodeID))
	// instead of guessing ownership from the rect. Empty means the caller did
	// not supply an id and the legacy geometry fallback applies.
	NodeID string
	// ContentRect is the terminal's drawable area after component chrome. It
	// lets the framebuffer keep a scroll update inside one panel instead of
	// treating the whole viewport as a single scroll region.
	ContentRect kernel.Rect
	Lines       []render.Line
	// Scroll declares that this placement's viewport content moved by DY rows
	// since the previous frame. DY > 0 means the content moved down (the
	// terminal scrolled down / the user scrolled back one line), DY < 0 means
	// it moved up. Rect is the content rectangle that moved. A declaration is
	// authoritative: the framebuffer applies it before the cell diff instead
	// of guessing the movement from the rows.
	Scroll *Scroll
	// DisableScrollOptimization prevents the framebuffer diff from turning a
	// coincidental row translation into a physical terminal scroll. Live PTY
	// programs (Codex/OpenCode) redraw their own full-screen viewport and can
	// legitimately produce rows that look shifted; only a host-owned frozen
	// history viewport has a reliable scroll boundary.
	DisableScrollOptimization bool
	// Props are the program-declared component properties/styles of the box
	// that produced this placement (content.props), passed through unchanged
	// to the component factory. The compositor never interprets them.
	Props map[string]string
	// Focused marks the placement that owns the terminal cursor when neither
	// the core overlay nor the program draws one.
	Focused bool
	// CursorX and CursorY are the cursor cell relative to the placement's
	// rendered frame (chrome inset included); CursorVisible turns it on.
	CursorX       int
	CursorY       int
	CursorVisible bool
	// CursorShape is the optional hardware cursor shape requested by the
	// component or PTY ("bar", "underline", or "block").
	CursorShape string
	// SynchronizedOutput is true while the PTY application has an open DEC
	// 2026 redraw batch. The host must keep the previous committed frame until
	// the matching ?2026l has been parsed; sampling the parser during the batch
	// exposes the application's clear/half-painted intermediate screen.
	SynchronizedOutput bool
}

// Scroll declares that a placement's viewport content moved by DY rows since
// the previous frame: DY > 0 means the content moved DOWN (the terminal
// scrolled down / the user scrolled back one line), DY < 0 means it moved UP.
// Rect is the content rectangle that moved, in absolute cells.
type Scroll struct {
	Rect kernel.Rect
	DY   int
}

// Compositor merges the solved program frame (regular flow plus its `pos`
// overlay subtrees), the builtin component frames, a host notice and the core
// overlay into one framebuffer. The z order is fixed (PROTOCOL §6.4, §9.1):
//
//	program regular flow
//	component placements (given order)
//	program `pos` overlay subtrees (declaration order)
//	notice
//	core overlay (always last, never coverable)
//
// The Compositor is a pure renderer: it never mutates session state and is
// safe to reuse across frames of the same size. Named style tokens resolve
// through the render default palette for host-internal chrome; program
// styles are explicit and need no palette.
type Compositor struct {
	cols, rows       int
	scratch          []*render.Frame
	nextScratchIndex int
}

// NewCompositor returns a compositor for a cols×rows viewport.
func NewCompositor(cols, rows int) *Compositor {
	return &Compositor{cols: max(0, cols), rows: max(0, rows)}
}

// SetSize updates the viewport used by the next Compose.
func (c *Compositor) SetSize(cols, rows int) {
	c.cols = max(0, cols)
	c.rows = max(0, rows)
}

// Size returns the current viewport.
func (c *Compositor) Size() (cols, rows int) { return c.cols, c.rows }

// Compose draws the ordered layers into a fresh framebuffer and resolves the
// hardware cursor policy: core overlay > program cursor > focused terminal
// cursor. While the core overlay is open it owns the cursor, so a core
// overlay without its own cursor hides the hardware cursor.
//
// A component placed inside a program `pos` subtree is drawn as part of that
// subtree (after its lines, before nested overlays) instead of in the global
// component layer: the subtree is blitted opaquely, so the global layer would
// otherwise be erased by the component's own overlay bounds.
func (c *Compositor) Compose(program kernel.Frame, placements []Placement, notice, core *kernel.Frame) *render.Frame {
	return c.ComposeInto(nil, program, placements, notice, core)
}

// ComposeInto renders into dst when it has the compositor's dimensions,
// reusing its cell storage. A nil or differently sized dst is allocated.
// Callers that retain the returned frame must provide a separate destination
// on the next call; Session.FrameBytes manages that double buffering itself.
func (c *Compositor) ComposeInto(dst *render.Frame, program kernel.Frame, placements []Placement, notice, core *kernel.Frame) *render.Frame {
	c.nextScratchIndex = 0
	if dst == nil {
		dst = render.NewFrame(c.cols, c.rows)
	} else {
		dst.Reset(c.cols, c.rows)
	}
	if os.Getenv("ANYTTY_TUI_TRACE") != "" {
		log.Printf("tui2 compose paints=%d overlays=%d", len(program.Paints), len(program.OverlayFrames))
	}
	frame := dst
	blitKernelLayers(frame, &program)
	// A placement whose NodeID belongs to a pos subtree is drawn inside that
	// subtree (after its paints, before nested overlays), so an opaque overlay
	// never steals a component that lives below it. Placements without a
	// NodeID keep the legacy geometric grouping.
	var byGroup map[*kernel.OverlayGroup][]Placement
	var legacy []Placement
	for _, placement := range placements {
		if placement.NodeID == "" {
			legacy = append(legacy, placement)
			continue
		}
		if group := program.OverlayOf(placement.NodeID); group != nil {
			if byGroup == nil {
				byGroup = make(map[*kernel.OverlayGroup][]Placement)
			}
			byGroup[group] = append(byGroup[group], placement)
			continue
		}
		c.blitPlacement(frame, placement)
	}
	groups, rest := assignOverlayPlacements(program.OverlayFrames, legacy)
	for _, placement := range rest {
		c.blitPlacement(frame, placement)
	}
	for i := range program.OverlayFrames {
		c.blitOverlayFrame(frame, &program.OverlayFrames[i], byGroup, groups[i])
	}
	if notice != nil {
		blitKernelFrame(frame, notice)
	}
	if core != nil {
		blitKernelFrame(frame, core)
	}
	if x, y, ok, shape := resolveCursor(program, placements, core); ok {
		frame.SetCursor(x, y)
		frame.SetCursorShape(shape)
	}
	return frame
}

// assignOverlayPlacements groups placements by the last (topmost, deepest)
// overlay frame that fully contains them. Sibling `pos` subtrees may overlap
// (a card-sized terminal box and a floating terminal inside it); a placement
// must belong to the last declared overlay that covers it, because every
// overlay blit is opaque and an earlier owner would be erased by the later
// overlay's fill. Placements outside every frame belong to the caller's
// level and are returned in rest.
func assignOverlayPlacements(overlays []kernel.Frame, placements []Placement) ([][]Placement, []Placement) {
	if len(overlays) == 0 {
		return nil, placements
	}
	bounds := make([]kernel.Rect, len(overlays))
	for i := range overlays {
		bounds[i] = overlayBounds(&overlays[i])
	}
	groups := make([][]Placement, len(overlays))
	var rest []Placement
	for _, placement := range placements {
		target := -1
		for i := range bounds {
			if rectWithin(bounds[i], placement.Rect) {
				target = i
			}
		}
		if target >= 0 {
			groups[target] = append(groups[target], placement)
			continue
		}
		rest = append(rest, placement)
	}
	return groups, rest
}

// rectWithin reports whether inner is fully contained in outer.
func rectWithin(outer kernel.Rect, inner kernel.Rect) bool {
	if inner.Empty() || outer.Empty() {
		return false
	}
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.Width <= outer.X+outer.Width &&
		inner.Y+inner.Height <= outer.Y+outer.Height
}

// blitOverlayFrame draws one program `pos` subtree: its ordered paints, the
// placements whose NodeID belongs to this exact group, and nested overlays.
// Legacy placements without a NodeID are still grouped geometrically.
//
// It does NOT clear the subtree bounds: a Paint only covers its own Clip, so
// the subtree stays transparent outside the cells it declares. The bounds used
// to be blanked as a whole, which painted a black block over the app beneath
// when the union was larger than the visible panel.
func (c *Compositor) blitOverlayFrame(frame *render.Frame, k *kernel.Frame, byGroup map[*kernel.OverlayGroup][]Placement, legacy []Placement) {
	if k == nil {
		return
	}
	blitKernelLayers(frame, k)
	for _, placement := range byGroup[k.Group()] {
		c.blitPlacement(frame, placement)
	}
	groups, remaining := assignOverlayPlacements(k.OverlayFrames, legacy)
	for _, placement := range remaining {
		c.blitPlacement(frame, placement)
	}
	for i := range k.OverlayFrames {
		c.blitOverlayFrame(frame, &k.OverlayFrames[i], byGroup, groups[i])
	}
}

// overlayBounds is the union of every rect of an overlay subtree; the root of
// a `pos` subtree is its outer box, so the union is exactly that box.
func overlayBounds(k *kernel.Frame) kernel.Rect {
	var bounds kernel.Rect
	first := true
	k.RectsIterate(func(_ string, rect kernel.Rect) bool {
		if rect.Empty() {
			return true
		}
		if first {
			bounds, first = rect, false
			return true
		}
		right := max(bounds.X+bounds.Width, rect.X+rect.Width)
		bottom := max(bounds.Y+bounds.Height, rect.Y+rect.Height)
		bounds.X = min(bounds.X, rect.X)
		bounds.Y = min(bounds.Y, rect.Y)
		bounds.Width = right - bounds.X
		bounds.Height = bottom - bounds.Y
		return true
	})
	return bounds
}

// blitKernelFrame draws one kernel frame and its nested overlays in order.
func blitKernelFrame(frame *render.Frame, k *kernel.Frame) {
	if k == nil {
		return
	}
	blitKernelLayers(frame, k)
	for i := range k.OverlayFrames {
		blitKernelFrame(frame, &k.OverlayFrames[i])
	}
}

// blitKernelLayers draws one kernel frame's own drawing instructions. Paints
// is the authoritative ordered stream. A frame without Paints but with the
// legacy derived layers (hand-built frames in tests or old callers) falls back
// to the pre-Paint two-pass draw so existing producers keep working.
func blitKernelLayers(frame *render.Frame, k *kernel.Frame) {
	if len(k.Paints) == 0 && (len(k.Lines) > 0 || len(k.Backgrounds) > 0) {
		blitKernel(frame, k.Backgrounds)
		blitKernel(frame, k.Lines)
		return
	}
	blitPaints(frame, k.Paints)
}

// blitPaints draws an ordered paint stream into frame. Slice order is the z
// order: later paints cover earlier ones. OpFill fills its Clip (intersected
// with the viewport) row by row with one Glyph per cell; OpText draws its text
// clipped to its Clip, dropping a wide cluster whole rather than splitting it.
func blitPaints(frame *render.Frame, paints []kernel.Paint) {
	if len(paints) == 0 {
		return
	}
	view := kernel.Rect{Width: frame.Cols(), Height: frame.Rows()}
	for _, paint := range paints {
		clip := paint.Clip.Intersect(view)
		if clip.Empty() {
			continue
		}
		style := render.Token(paint.Style)
		if paint.Style == "" {
			style = render.TokenDefault
		}
		switch paint.Op {
		case kernel.OpFill:
			glyph := paint.Glyph
			if glyph == "" {
				glyph = kernel.DefaultFillGlyph
			}
			text := strings.Repeat(glyph, clip.Width)
			for y := clip.Y; y < clip.Y+clip.Height; y++ {
				frame.BlitLine(render.Line{X: clip.X, Y: y, Text: text, Style: style})
			}
		case kernel.OpText:
			if paint.Text == "" || paint.Y < clip.Y || paint.Y >= clip.Y+clip.Height {
				continue
			}
			x := paint.X
			text := paint.Text
			if x < clip.X {
				text, x = clipLineLeft(text, x, clip.X)
			}
			maxWidth := clip.X + clip.Width - x
			if maxWidth <= 0 || text == "" {
				continue
			}
			if render.DisplayWidth(text) > maxWidth {
				text = render.Truncate(text, maxWidth)
			}
			if text == "" {
				continue
			}
			frame.BlitLine(render.Line{X: x, Y: paint.Y, Text: text, Style: style})
		}
	}
}

func blitKernel(frame *render.Frame, lines []kernel.Line) {
	for _, line := range lines {
		frame.BlitLine(render.Line{X: line.X, Y: line.Y, Text: line.Text, Style: render.Token(line.Style)})
	}
}

// blitPlacement draws the component's own runs at its rect origin. The
// component is an overlay: only its emitted cells cover, and the rest of the
// rect stays transparent so the pane background (chrome.background dot field)
// shows through. Rendering into a blank scratch frame used to make the whole
// rect opaque and erase that background.
//
// Clipping is the rectangle intersection of the placement rect and the
// viewport: a line that starts left of the rect is trimmed at the rect's left
// edge instead of widening its available width and painting into the
// neighbour. A wide cluster that would straddle an edge is dropped whole, so a
// partially visible emoji/CJK run loses at most one column rather than half a
// grapheme.
func (c *Compositor) blitPlacement(frame *render.Frame, placement Placement) {
	rect := placement.Rect
	if rect.Empty() {
		return
	}
	view := rect.Intersect(kernel.Rect{Width: c.cols, Height: c.rows})
	if view.Empty() {
		return
	}
	lines := make([]render.Line, 0, len(placement.Lines))
	for _, line := range placement.Lines {
		x := line.X + rect.X
		y := line.Y + rect.Y
		if y < view.Y || y >= view.Y+view.Height {
			continue
		}
		if line.Text == "" || x >= view.X+view.Width {
			continue
		}
		text := line.Text
		if x < view.X {
			text, x = clipLineLeft(text, x, view.X)
		}
		maxWidth := view.X + view.Width - x
		if maxWidth <= 0 || text == "" {
			continue
		}
		if render.DisplayWidth(text) > maxWidth {
			text = render.Truncate(text, maxWidth)
		}
		if text == "" {
			continue
		}
		line.X, line.Y, line.Text = x, y, text
		lines = append(lines, line)
	}
	frame.Blit(lines...)
}

// clipLineLeft drops every grapheme cluster of text that ends at or before
// minX, returning the remaining text and the absolute column it starts at.
// x may advance past minX when a wide cluster straddled the edge (that cluster
// is dropped whole, so the run is never split into half a cell).
func clipLineLeft(text string, x, minX int) (string, int) {
	offset := 0
	for _, cluster := range render.Clusters(text) {
		if x >= minX {
			break
		}
		offset += len(cluster.Text)
		x += cluster.Width
	}
	return text[offset:], x
}

// resolveCursor applies the cursor priority. The boolean is false when the
// hardware cursor stays hidden.
func resolveCursor(program kernel.Frame, placements []Placement, core *kernel.Frame) (int, int, bool, string) {
	if core != nil {
		if core.HasCursor {
			return core.CursorRect.X, core.CursorRect.Y, true, core.CursorShape
		}
		return 0, 0, false, ""
	}
	if program.HasCursor {
		return program.CursorRect.X, program.CursorRect.Y, true, program.CursorShape
	}
	for i := range placements {
		placement := &placements[i]
		if placement.Focused && placement.CursorVisible {
			return placement.Rect.X + placement.CursorX, placement.Rect.Y + placement.CursorY, true, placement.CursorShape
		}
	}
	return 0, 0, false, ""
}
