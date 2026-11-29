package main

import (
	"fmt"
	"strings"
)

// ---------------------------------------------------- content layout geometry
//
// The following ports the legacy render/content_viewport.go + state
// terminal_view.go content-layout model. A terminal source has ONE
// authoritative extent (its PTY cols/rows); a pane's view-local layout
// positions that extent inside the pane's content rect.

// alignedContentOrigin ports render.alignedContentOrigin: the extent origin on
// one axis. "center" and "base" round the slack half-up, "end" pins the
// trailing edge, anything else ("start") pins the leading edge.
func alignedContentOrigin(align string, viewport, size int) int {
	switch align {
	case alignCenter, alignBase:
		return centeredContentOrigin(viewport - size)
	case alignEnd:
		return viewport - size
	default:
		return 0
	}
}

// centeredContentOrigin ports render.centeredContentOrigin: integer, half-up
// rounding of the slack (delta >= 0 rounds up, negative rounds toward zero).
func centeredContentOrigin(delta int) int {
	if delta >= 0 {
		return (delta + 1) / 2
	}
	return -((-delta + 1) / 2)
}

// contentLayoutExtent ports render.applyContentLayoutToExtent for one pane's
// layout: it returns the extent origin relative to the pane content rect
// (possibly negative / overflowing) and the extent size. mode=fit fills the
// content rect; mode=center aligns both axes center; otherwise the per-axis
// align decides. The pan offset is applied last (X -= PanX, Y -= PanY),
// exactly the legacy order.
func contentLayoutExtent(layout contentLayout, extentCols, extentRows int, content rect) (x, y, cols, rows int) {
	layout = layout.normalized()
	cols, rows = maxInt(0, extentCols), maxInt(0, extentRows)
	if layout.mode == layoutModeFit {
		x, y = 0, 0
		cols, rows = maxInt(0, content.w), maxInt(0, content.h)
	} else {
		alignX, alignY := layout.alignX, layout.alignY
		if layout.mode == layoutModeCenter {
			alignX, alignY = alignCenter, alignCenter
		}
		x = alignedContentOrigin(alignX, maxInt(0, content.w), cols)
		y = alignedContentOrigin(alignY, maxInt(0, content.h), rows)
	}
	x -= layout.panX
	y -= layout.panY
	return x, y, cols, rows
}

// paneExtentBase is a source's authoritative extent BEFORE the pane layout is
// applied: the owner pane's box is the PTY truth (its extent is exactly the
// content rect it drives), while a follower mirrors the source's reported PTY
// cols/rows, falling back to the content rect while the size is unknown (legacy
// normalizeContentExtent).
func (m *model) paneExtentBase(p *pane, content rect) (int, int) {
	src := m.paneSource(p)
	if src == nil {
		return maxInt(0, content.w), maxInt(0, content.h)
	}
	if m.paneOwnsSource(p) && m.paneHoldsResizeLease(p) {
		// 本视图真的持有 daemon 的 resize lease：PTY 尺寸跟着面板走，
		// 面板和 extent 一样大，不需要 placeholder。
		return maxInt(0, content.w), maxInt(0, content.h)
	}
	// 另一个客户端（例如手机）持有 resize lease：PTY 是它的大小，这里只画
	// 它的 extent，剩余区域交给组件的 `·` placeholder。
	return m.sourceExtent(src, content)
}

// paneHoldsResizeLease 报告本视图是否持有该 source 的 daemon resize lease。
// 和 paneOwner 的 owner 判定保持同一条件：源里有 resize_owner，且等于本视图。
func (m *model) paneHoldsResizeLease(p *pane) bool {
	src := m.paneSource(p)
	if src == nil {
		return false
	}
	owner := strings.TrimSpace(src.GetResizeOwner())
	if owner == "" {
		return false
	}
	if m.demo {
		return true
	}
	return owner == m.viewID
}

// paneContentExtent returns the applied extent of a source-bound pane: origin
// relative to the pane content rect (negative means clipped on that side) and
// size, using the exact legacy formula. The owner's base extent is its content
// rect (align/center on an equal-size owner are naturally no-ops; pan shifts the
// drawn screen and reveals the placeholder on the vacated side). There is no
// box shrinking: the terminal box stays full-bleed and only the drawn content
// moves, so the PTY size is never affected by the layout.
func (m *model) paneContentExtent(p *pane, content rect) (x, y, cols, rows int) {
	baseCols, baseRows := m.paneExtentBase(p, content)
	x, y, cols, rows = contentLayoutExtent(p.layout, baseCols, baseRows, content)
	// auto/start 的竖直原点本来是 0（从顶行画）。全屏应用的输入框在最后一行，
	// 屏比面板高时改成底部对齐，pan 仍然叠在这个原点上。水平方向不动：
	// 提示符在最左边，右对齐会把它推出面板。fit/center/显式 align 走原来的公式。
	layout := p.layout.normalized()
	if layout.mode == layoutModeAuto && layout.alignY == alignStart && rows > content.h {
		y = content.h - rows - layout.panY
	}
	return x, y, cols, rows
}

// contentOffsetProp encodes the pane's content.offset prop ("x,y"): the extent
// origin relative to the pane content rect. It is always declared so the
// component can place the screen; a default layout is "0,0".
func (m *model) contentOffsetProp(p *pane, content rect) string {
	x, y, _, _ := m.paneContentExtent(p, content)
	return fmt.Sprintf("%d,%d", x, y)
}

// contentSizeProp encodes the pane's content.size prop ("cols,rows"): the
// extent footprint inside the content area. mode=fit returns the content size so
// the footprint covers the area (no placeholder dots).
func (m *model) contentSizeProp(p *pane, content rect) string {
	_, _, cols, rows := m.paneContentExtent(p, content)
	return fmt.Sprintf("%d,%d", cols, rows)
}

// contentLayoutToast ports app.terminalViewLayoutToast: "<lock> <mode>
// pan:X,Y align:X/Y" with the legacy default normalization.
func contentLayoutToast(locked bool, layout contentLayout) string {
	layout = layout.normalized()
	lock := "unlocked"
	if locked {
		lock = "locked"
	}
	return fmt.Sprintf("%s %s pan:%d,%d align:%s/%s",
		lock, layout.mode, layout.panX, layout.panY, layout.alignX, layout.alignY)
}
