package runtime

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/render"

	"github.com/rivo/uniseg"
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
//
// Drawing and cursor resolution share one draw plan, so "who is on top" is
// decided by exactly the same ordered stream that paints the cells.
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
	plan := c.drawPlan(program, placements, notice, core)
	for i := range plan {
		plan[i].blit(c, frame)
	}
	if x, y, ok, shape := c.resolveCursor(plan, program, core); ok {
		frame.SetCursor(x, y)
		frame.SetCursorShape(shape)
	}
	return frame
}

// drawKind distinguishes the three things a draw plan item can paint.
type drawKind uint8

const (
	// drawPaint is one ordered kernel Paint (OpFill or OpText).
	drawPaint drawKind = iota
	// drawLegacyLine is a Line from a hand-built frame that predates Paints.
	drawLegacyLine
	// drawPlacement is one builtin component placement.
	drawPlacement
)

// drawItem is one entry in the flattened draw order. It is also the unit of
// cursor coverage: an item's rank is its slice index, which is the z order.
type drawItem struct {
	kind      drawKind
	paint     kernel.Paint
	line      kernel.Line
	placement Placement
	// program marks an item produced by the layout program (its regular flow
	// or one of its `pos` subtrees), as opposed to the host notice/core overlay.
	// The program cursor belongs to the program's own drawing, so only a
	// non-program kernel layer below can hide it.
	program bool
}

// drawPlan flattens the composite into the exact ordered stream ComposeInto
// paints: program flow, global placements, program `pos` subtrees (each with
// its own placements and nested subtrees), notice, then core. The returned
// slice order is the z order; a later item covers an earlier one.
func (c *Compositor) drawPlan(program kernel.Frame, placements []Placement, notice, core *kernel.Frame) []drawItem {
	plan := make([]drawItem, 0, len(program.Paints)+len(placements))
	appendKernelItems(&plan, &program, true)
	// A placement whose NodeID belongs to a pos subtree is drawn inside that
	// subtree (after its paints, before nested overlays), so an opaque overlay
	// never steals a component that lives below it. Placements without a
	// NodeID keep the legacy geometric grouping.
	var byGroup map[*kernel.OverlayGroup][]Placement
	var legacy []Placement
	for i := range placements {
		placement := placements[i]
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
		plan = append(plan, drawItem{kind: drawPlacement, placement: placement})
	}
	groups, rest := assignOverlayPlacements(program.OverlayFrames, legacy)
	for _, placement := range rest {
		plan = append(plan, drawItem{kind: drawPlacement, placement: placement})
	}
	for i := range program.OverlayFrames {
		appendOverlayItems(&plan, &program.OverlayFrames[i], byGroup, groups[i])
	}
	appendKernelFrameItems(&plan, notice)
	appendKernelFrameItems(&plan, core)
	return plan
}

// appendKernelItems appends one kernel frame's own drawing instructions. Paints
// is the authoritative ordered stream. A frame without Paints but with the
// legacy derived layers (hand-built frames in tests or old callers) falls back
// to the pre-Paint two-pass order: backgrounds before lines. program marks the
// items as belonging to the layout program rather than the host overlays.
func appendKernelItems(plan *[]drawItem, k *kernel.Frame, program bool) {
	if k == nil {
		return
	}
	if len(k.Paints) > 0 {
		for _, paint := range k.Paints {
			*plan = append(*plan, drawItem{kind: drawPaint, paint: paint, program: program})
		}
		return
	}
	for _, line := range k.Backgrounds {
		*plan = append(*plan, drawItem{kind: drawLegacyLine, line: line, program: program})
	}
	for _, line := range k.Lines {
		*plan = append(*plan, drawItem{kind: drawLegacyLine, line: line, program: program})
	}
}

// appendKernelFrameItems appends a notice/core frame including its nested
// overlays. Those frames are drawn after the program's own overlay grouping,
// so their contents are always on top.
func appendKernelFrameItems(plan *[]drawItem, k *kernel.Frame) {
	if k == nil {
		return
	}
	appendKernelItems(plan, k, false)
	for i := range k.OverlayFrames {
		appendKernelFrameItems(plan, &k.OverlayFrames[i])
	}
}

// appendOverlayItems appends one program `pos` subtree: its ordered paints, the
// placements whose NodeID belongs to this exact group, and nested overlays.
// Legacy placements without a NodeID are still grouped geometrically.
func appendOverlayItems(plan *[]drawItem, k *kernel.Frame, byGroup map[*kernel.OverlayGroup][]Placement, legacy []Placement) {
	if k == nil {
		return
	}
	appendKernelItems(plan, k, true)
	for _, placement := range byGroup[k.Group()] {
		*plan = append(*plan, drawItem{kind: drawPlacement, placement: placement})
	}
	groups, remaining := assignOverlayPlacements(k.OverlayFrames, legacy)
	for _, placement := range remaining {
		*plan = append(*plan, drawItem{kind: drawPlacement, placement: placement})
	}
	for i := range k.OverlayFrames {
		appendOverlayItems(plan, &k.OverlayFrames[i], byGroup, groups[i])
	}
}

// blit paints one draw item into frame.
func (it *drawItem) blit(c *Compositor, frame *render.Frame) {
	switch it.kind {
	case drawPaint:
		blitPaint(frame, it.paint)
	case drawLegacyLine:
		frame.BlitLine(render.Line{X: it.line.X, Y: it.line.Y, Text: it.line.Text, Style: render.Token(it.line.Style)})
	case drawPlacement:
		c.blitPlacement(frame, it.placement)
	}
}

// covers reports whether this item writes the cell (x, y). It is the last-writer
// query used by cursor resolution; it mirrors exactly what blit emits.
func (it *drawItem) covers(x, y int) bool {
	switch it.kind {
	case drawPaint:
		return paintCovers(it.paint, x, y)
	case drawLegacyLine:
		if y != it.line.Y {
			return false
		}
		width := render.DisplayWidth(it.line.Text)
		return textCovers(it.line.Text, it.line.X, it.line.X, it.line.X+width, x)
	case drawPlacement:
		// A placement is opaque: its whole rect hides anything below it. This is
		// conservative but correct for the direction that matters (a terminal
		// under a dialog must stop flashing its cursor).
		return it.placement.Rect.Contains(x, y)
	}
	return false
}

// paintCovers reports whether a kernel paint writes (x, y).
func paintCovers(paint kernel.Paint, x, y int) bool {
	clip := paint.Clip
	if clip.Empty() || y < clip.Y || y >= clip.Y+clip.Height {
		return false
	}
	switch paint.Op {
	case kernel.OpFill:
		return x >= clip.X && x < clip.X+clip.Width
	case kernel.OpText:
		if y != paint.Y || x < clip.X || x >= clip.X+clip.Width {
			return false
		}
		return textCovers(paint.Text, paint.X, clip.X, clip.X+clip.Width, x)
	}
	return false
}

// textCovers reports whether the display column x is written by text starting
// at startX inside the half-open column range [minX, maxX). Clusters are
// advanced by display width, never by bytes, and a wide cluster straddling
// minX is dropped whole exactly like clipLineLeft.
func textCovers(text string, startX, minX, maxX, x int) bool {
	if text == "" || maxX <= minX {
		return false
	}
	col := startX
	g := uniseg.NewGraphemes(text)
	for g.Next() {
		width := render.DisplayWidth(g.Str())
		if width <= 0 {
			continue
		}
		if col >= maxX {
			break
		}
		if x >= col && x < col+width {
			return col >= minX
		}
		col += width
	}
	return false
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

// parseScrimStyle parses a scrim fill value ("scrim:#rrggbb:82") into the base
// style and the alpha in 0..1. The scrim is a colour-only fill: it never
// replaces glyphs, only dims them toward the base surface.
func parseScrimStyle(value string) (base string, alpha float64, ok bool) {
	rest, found := strings.CutPrefix(value, "scrim:")
	if !found {
		return "", 0, false
	}
	color, percent, found := strings.Cut(rest, ":")
	if !found || color == "" {
		return "", 0, false
	}
	n, err := strconv.Atoi(percent)
	if err != nil || n < 0 || n > 100 {
		return "", 0, false
	}
	return "bg:" + color, float64(n) / 100, true
}

// blitPaint draws one ordered paint. OpFill fills its Clip (intersected with
// the viewport) row by row with one Glyph per cell; OpText draws its text
// clipped to its Clip, dropping a wide cluster whole rather than splitting it.
func blitPaint(frame *render.Frame, paint kernel.Paint) {
	view := kernel.Rect{Width: frame.Cols(), Height: frame.Rows()}
	clip := paint.Clip.Intersect(view)
	if clip.Empty() {
		return
	}
	style := render.Token(paint.Style)
	if paint.Style == "" {
		style = render.TokenDefault
	}
	switch paint.Op {
	case kernel.OpFill:
		if base, alpha, ok := parseScrimStyle(paint.Style); ok {
			// A dim scrim is a colour-only layer: it blends the cells beneath it
			// but keeps their glyphs, so the app behind a modal/float stays
			// readable instead of disappearing into a solid block.
			frame.ScrimRect(clip.X, clip.Y, clip.Width, clip.Height, render.Token(base), alpha)
			return
		}
		if paint.Style == "keep" {
			// Hide the glyphs without painting a colour: the panel keeps the
			// background of whatever is beneath it (the app's own surface).
			frame.ClearKeep(clip.X, clip.Y, clip.Width, clip.Height)
			return
		}
		glyph := paint.Glyph
		if glyph == "" {
			glyph = kernel.DefaultFillGlyph
		}
		if glyph == " " {
			// A surface fill replaces the cell background. BlitLine would
			// inherit the destination bg and let the app's coloured blocks
			// show through the panel.
			frame.FillRect(clip.X, clip.Y, clip.Width, clip.Height, style)
			return
		}
		text := strings.Repeat(glyph, clip.Width)
		for y := clip.Y; y < clip.Y+clip.Height; y++ {
			frame.BlitLine(render.Line{X: clip.X, Y: y, Text: text, Style: style})
		}
	case kernel.OpText:
		if paint.Text == "" || paint.Y < clip.Y || paint.Y >= clip.Y+clip.Height {
			return
		}
		x := paint.X
		text := paint.Text
		if x < clip.X {
			text, x = clipLineLeft(text, x, clip.X)
		}
		maxWidth := clip.X + clip.Width - x
		if maxWidth <= 0 || text == "" {
			return
		}
		if render.DisplayWidth(text) > maxWidth {
			text = render.Truncate(text, maxWidth)
		}
		if text == "" {
			return
		}
		frame.BlitLine(render.Line{X: x, Y: paint.Y, Text: text, Style: style})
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

// inViewport reports whether (x, y) is a visible cell.
func (c *Compositor) inViewport(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.cols && y < c.rows
}

// coverageIn returns the rank of the topmost item in plan that writes (x, y),
// the topmost kernel-paint rank (placements ignored), and whether (x, y) is
// inside the viewport. rank is -1 when nothing paints the cell.
func (c *Compositor) coverageIn(plan []drawItem, x, y int) (rank, kernelRank int, inside bool) {
	rank, kernelRank = -1, -1
	inside = c.inViewport(x, y)
	for i := range plan {
		if !plan[i].covers(x, y) {
			continue
		}
		rank = i
		if plan[i].kind != drawPlacement {
			kernelRank = i
		}
	}
	return rank, kernelRank, inside
}

// cursorCoverage returns the draw rank of the topmost element that writes
// (x, y) and whether that cell is inside the viewport. It is the single-cell
// last-writer query the cursor policy is built on.
func (c *Compositor) cursorCoverage(program kernel.Frame, placements []Placement, notice, core *kernel.Frame, x, y int) (rank int, inside bool) {
	plan := c.drawPlan(program, placements, notice, core)
	rank, _, inside = c.coverageIn(plan, x, y)
	return rank, inside
}

// resolveCursor applies the cursor priority: core overlay > program cursor >
// focused placement cursor. A claim is visible only while no higher layer
// writes its cell, and only when the cell is inside the viewport (an
// out-of-viewport cursor is hidden, never clamped to the edge). While the core
// overlay is open it owns the cursor, so a core overlay without its own cursor
// hides the hardware cursor.
func (c *Compositor) resolveCursor(plan []drawItem, program kernel.Frame, core *kernel.Frame) (int, int, bool, string) {
	if core != nil {
		if !core.HasCursor {
			return 0, 0, false, ""
		}
		x, y := core.CursorRect.X, core.CursorRect.Y
		if !c.inViewport(x, y) {
			return 0, 0, false, ""
		}
		return x, y, true, core.CursorShape
	}
	if program.HasCursor {
		x, y := program.CursorRect.X, program.CursorRect.Y
		_, kernelRank, inside := c.coverageIn(plan, x, y)
		// Placements are the program's own declared surfaces, so they never
		// hide the program's caret (the copy-mode block cursor sits on top of
		// the terminal placement it belongs to). Program overlays are part of
		// the same program layer, so a prompt/copy caret inside its own text
		// run stays visible; only a later host layer (the notice) can hide it.
		if inside && kernelRank <= programLayerRank(plan) {
			return x, y, true, program.CursorShape
		}
		return 0, 0, false, ""
	}
	// The topmost focused placement owns the terminal cursor when several
	// panes declare one.
	claimIndex := -1
	for i := range plan {
		if plan[i].kind != drawPlacement {
			continue
		}
		placement := &plan[i].placement
		if placement.Focused && placement.CursorVisible {
			claimIndex = i
		}
	}
	if claimIndex < 0 {
		return 0, 0, false, ""
	}
	claim := &plan[claimIndex].placement
	x := claim.Rect.X + claim.CursorX
	y := claim.Rect.Y + claim.CursorY
	if !claim.Rect.Contains(x, y) {
		return 0, 0, false, ""
	}
	rank, _, inside := c.coverageIn(plan, x, y)
	if inside && rank <= claimIndex {
		return x, y, true, claim.CursorShape
	}
	return 0, 0, false, ""
}

// programLayerRank is the rank of the last kernel item the layout program
// paints (regular flow or any `pos` subtree). It is -1 when the program paints
// nothing. Placements and the host notice/core are not part of this layer.
func programLayerRank(plan []drawItem) int {
	rank := -1
	for i := range plan {
		if plan[i].program && plan[i].kind != drawPlacement {
			rank = i
		}
	}
	return rank
}
