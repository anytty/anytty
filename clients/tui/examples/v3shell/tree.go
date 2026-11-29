package main

// ------------------------------------------------------------- split tree

// pane is one leaf of a tab's split tree: a card plus its content state.
type pane struct {
	id               string
	title            string
	sourceID         string
	detachedSourceID string
	lines            []string
	scroll           int
	locked           bool
	pending          string
	// offline marks a pane whose bound source is missing from the latest
	// sources snapshot. It is runtime-only (never persisted) and the binding is
	// kept so a returning source rebinds without losing the workbench entry.
	offline bool
	// emptySel is this pane's highlighted empty-panel CTA. It lives on the pane
	// so selecting Close in one empty panel never leaks into another.
	emptySel int
	// layout is this pane's view-local content layout: where the source's
	// authoritative extent is positioned inside the pane content rect. It is
	// the v3shell port of state.TerminalViewLayout (mode/align/pan). It is never
	// part of the shared terminal/PTY truth, only the pane's local framing.
	layout contentLayout
}

// contentLayout is the per-VIEW content framing state (legacy
// state.TerminalViewLayout): a mode, an align per axis and a pan offset. The
// zero value is the legacy default auto/start/start/0/0.
type contentLayout struct {
	mode   string // auto | fit | center
	alignX string // start | center | end | base
	alignY string
	panX   int
	panY   int
}

// Layout mode and align tokens, copied verbatim from the legacy
// state.TerminalViewLayout constants.
const (
	layoutModeAuto   = "auto"
	layoutModeFit    = "fit"
	layoutModeCenter = "center"

	alignStart  = "start"
	alignCenter = "center"
	alignEnd    = "end"
	alignBase   = "base"
)

func (l contentLayout) normalized() contentLayout {
	if l.mode == "" {
		l.mode = layoutModeAuto
	}
	if l.alignX == "" {
		l.alignX = alignStart
	}
	if l.alignY == "" {
		l.alignY = alignStart
	}
	return l
}

// isDefault reports the legacy auto/start/start/0/0 state, the layout whose
// applied extent is a no-op.
func (l contentLayout) isDefault() bool {
	l = l.normalized()
	return l.mode == layoutModeAuto && l.alignX == alignStart && l.alignY == alignStart && l.panX == 0 && l.panY == 0
}

// withModeToggle cycles auto -> fit -> center -> auto, the legacy
// TerminalViewLayout.Apply("toggle-layout") rule.
func (l contentLayout) withModeToggle() contentLayout {
	l = l.normalized()
	switch l.mode {
	case layoutModeAuto:
		l.mode = layoutModeFit
	case layoutModeFit:
		l.mode = layoutModeCenter
	default:
		l.mode = layoutModeAuto
	}
	return l
}

func (l contentLayout) withPan(deltaX, deltaY int) contentLayout {
	l = l.normalized()
	l.panX += deltaX
	l.panY += deltaY
	return l
}

// withAlign sets the named axes and forces mode=auto: an explicit align must
// leave full-center mode or the renderer would keep overriding the axis.
func (l contentLayout) withAlign(alignX, alignY string) contentLayout {
	l = l.normalized()
	l.mode = layoutModeAuto
	if alignX != "" {
		l.alignX = normalizeContentLayoutAlign(alignX)
	}
	if alignY != "" {
		l.alignY = normalizeContentLayoutAlign(alignY)
	}
	return l
}

func (l contentLayout) withCenter() contentLayout {
	return contentLayout{mode: layoutModeCenter, alignX: alignCenter, alignY: alignCenter}
}

func (l contentLayout) withCenterX() contentLayout {
	return contentLayout{mode: layoutModeAuto, alignX: alignCenter, alignY: alignStart}
}

func (l contentLayout) withCenterY() contentLayout {
	return contentLayout{mode: layoutModeAuto, alignX: alignStart, alignY: alignCenter}
}

// withReset clears the layout back to auto/start/start/0/0.
func (l contentLayout) withReset() contentLayout {
	return contentLayout{}.normalized()
}

func normalizeContentLayoutAlign(align string) string {
	switch align {
	case alignCenter, alignEnd, alignBase:
		return align
	default:
		return alignStart
	}
}

// leaf is one pane card in the recursive split tree. Its rect is solved by
// Solve (the tree is pure geometry input).
type leaf struct {
	pane *pane
}

// split is a recursive split node: orient "row" (a | b side by side) or
// "col" (a above b). ratio is a's share of the split extent (only honored
// while 0 < ratio < 1); bias is the additive cell bias the resize scene writes
// on top of the default/ratio first extent, matching the legacy SplitNode
// Ratio/BiasCells contract. Resizing clears ratio so bias is authoritative.
type split struct {
	orient string
	ratio  float64
	bias   int
	a, b   treeNode
	seq    int
	rect   rect
}

// splitFirstExtent ports render.splitFirstExtent: the first child's extent in
// cells. Precedence is ratio (when 0 < ratio < 1) over the even default half,
// then the additive bias, clamped to leave one cell for the second child. A
// demo/golden split (ratio 0.5, bias 0) still yields total/2, so the geometry
// is byte-identical.
func (sp *split) splitFirstExtent(total int) int {
	if total <= 1 {
		return total
	}
	first := total / 2
	if sp.ratio > 0 && sp.ratio < 1 {
		first = int(float64(total) * sp.ratio)
	}
	first += sp.bias
	return clampInt(first, 1, total-1)
}

type treeNode interface{ isTreeNode() }

func (*leaf) isTreeNode()  {}
func (*split) isTreeNode() {}

// tab is one tab: a split tree plus the in-order pane list and focus index.
type tab struct {
	id       string
	title    string
	panes    []*pane
	root     treeNode
	focus    int
	splitSeq int
}

func makeTab(id, title string, panes []*pane, flow string) *tab {
	t := &tab{id: id, title: title}
	var leaves []*leaf
	for _, p := range panes {
		leaves = append(leaves, &leaf{pane: p})
	}
	var root treeNode
	if len(leaves) > 0 {
		root = leaves[0]
	}
	for _, l := range leaves[1:] {
		t.splitSeq++
		root = &split{orient: flow, ratio: 0.5, a: root, b: l, seq: t.splitSeq}
	}
	t.root = root
	t.rebuild()
	return t
}

func (t *tab) nextSplitSeq() int { t.splitSeq++; return t.splitSeq }

func leafNodes(node treeNode) []*leaf {
	switch n := node.(type) {
	case nil:
		return nil
	case *leaf:
		return []*leaf{n}
	case *split:
		return append(leafNodes(n.a), leafNodes(n.b)...)
	}
	return nil
}

func (t *tab) rebuild() {
	t.panes = nil
	for _, l := range leafNodes(t.root) {
		t.panes = append(t.panes, l.pane)
	}
}

func (t *tab) leafOf(p *pane) *leaf {
	for _, l := range leafNodes(t.root) {
		if l.pane == p {
			return l
		}
	}
	return nil
}
