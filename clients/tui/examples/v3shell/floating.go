package main

import (
	"fmt"

	"github.com/anytty/anytty/clients/tui/sdk/app"
)

// floating is one floating window over the tab body.
type floating struct {
	id string
	// tabID scopes the window to one tab (v3 tab.Floatings); floats are not
	// shared across tabs.
	tabID      string
	title      string
	x, y, w, h int
	collapsed  bool
	pane       *pane
	// autoFit tracks the terminal content size (FitMode=auto in v3): the
	// window resizes itself when the source screen changes.
	autoFit            bool
	autoCols, autoRows int
}

func (m *model) openFloatMenu() {
	items := m.tabFloatings()
	for i := len(items) - 1; i >= 0; i-- {
		if !items[i].collapsed {
			m.activeFloat = items[i].id
			return
		}
	}
	if len(items) > 0 {
		// Every window is hidden: restore the topmost one instead of making a
		// hidden window the active target.
		m.showHiddenFloats()
	}
}

// dropFloatingForTab removes every window scoped to a tab that is going away.
func (m *model) dropFloatingForTab(tabID string) {
	if tabID == "" {
		return
	}
	kept := m.floatings[:0]
	for _, f := range m.floatings {
		if f.tabID == tabID {
			m.dropPaneState(f.pane)
			continue
		}
		kept = append(kept, f)
	}
	m.floatings = kept
	m.syncActiveFloat()
}

// topExpandedFloatID is the v3 topExpandedFloatingID: the topmost window that
// is still visible, used as the next input target after a collapse/close.
func (m *model) topExpandedFloatID() string {
	tab := m.activeTab()
	for i := len(m.floatings) - 1; i >= 0; i-- {
		f := m.floatings[i]
		if tab != nil && f.tabID != tab.id {
			continue
		}
		if !f.collapsed {
			return f.id
		}
	}
	return ""
}

// tabFloatings returns the windows of the active tab, topmost last.
func (m *model) tabFloatings() []*floating {
	tab := m.activeTab()
	if tab == nil {
		return nil
	}
	out := make([]*floating, 0, len(m.floatings))
	for _, f := range m.floatings {
		if f.tabID == tab.id {
			out = append(out, f)
		}
	}
	return out
}

// syncActiveFloat keeps activeFloat inside the current tab: a window from a
// tab that is no longer active must not keep receiving input. An empty
// activeFloat is a valid state: it means the tiled pane owns focus. Never
// auto-select the top float here, because that would make it impossible to
// click a tiled pane while a floating window exists. The float menu and a new
// float select a window explicitly.
func (m *model) syncActiveFloat() {
	tab := m.activeTab()
	if tab == nil {
		m.activeFloat = ""
		return
	}
	if f := m.floatingByID(m.activeFloat); f != nil && f.tabID == tab.id && !f.collapsed {
		return
	}
	m.activeFloat = ""
}

func (m *model) activeFloating() *floating {
	tab := m.activeTab()
	for _, f := range m.floatings {
		if f.id != m.activeFloat {
			continue
		}
		if tab != nil && f.tabID != tab.id {
			return nil
		}
		return f
	}
	return nil
}

func (m *model) floatingByID(id string) *floating {
	for _, f := range m.floatings {
		if f.id == id {
			return f
		}
	}
	return nil
}

func (m *model) raiseFloating(f *floating) {
	if f == nil {
		return
	}
	for i, candidate := range m.floatings {
		if candidate == f {
			m.floatings = append(m.floatings[:i], m.floatings[i+1:]...)
			break
		}
	}
	m.floatings = append(m.floatings, f)
	if !f.collapsed {
		m.activeFloat = f.id
	}
}

// toggleFloatingCollapse hides or shows a floating window. Hidden means
// completely gone from the layout and hit index (not a title-only collapse);
// the footer float button / overview restores it.
func (m *model) toggleFloatingCollapse(f *floating) {
	if f == nil {
		return
	}
	if f.collapsed {
		f.collapsed = false
		m.raiseFloating(f)
		m.mode = modeLive
		m.notice("shown " + f.id)
	} else {
		f.collapsed = true
		m.dragging = ""
		if m.activeFloat == f.id {
			m.activeFloat = ""
			m.mode = modeLive
		}
		m.notice("hidden " + f.id)
	}
	m.markWorkbenchDirty()
}

func (m *model) openFloatOverview() {
	m.overlay = overlayFloatOverview
	m.mode = modeLive
	items := m.tabFloatings()
	m.floatSel = 0
	for i, f := range items {
		if f.id == m.activeFloat {
			m.floatSel = i
			break
		}
	}
}

func (m *model) summonFloating(f *floating) {
	if f == nil {
		return
	}
	f.collapsed = false
	m.raiseFloating(f)
	m.overlay = ""
	m.mode = modeLive
	m.markWorkbenchDirty()
}

// showHiddenFloats restores every hidden window in the active tab and focuses
// the topmost one. With nothing hidden it opens the floating menu instead.
func (m *model) showHiddenFloats() app.Cmd {
	tab := m.activeTab()
	if tab == nil {
		return nil
	}
	shown := false
	for _, f := range m.floatings {
		if f.tabID != tab.id || !f.collapsed {
			continue
		}
		f.collapsed = false
		shown = true
	}
	if shown {
		m.activeFloat = m.topExpandedFloatID()
		m.mode = modeLive
		m.markWorkbenchDirty()
		return nil
	}
	m.openFloatMenu()
	m.mode = modeFloating
	return nil
}

func (m *model) centerFloating(f *floating) {
	f.x = maxInt(0, (m.cols-f.w)/2)
	f.y = maxInt(1, (m.rows-maxInt(2, f.h))/2)
	m.raiseFloating(f)
}

func (m *model) maximizeFloating(f *floating) {
	f.w = maxInt(20, m.cols-8)
	f.h = maxInt(6, m.rows-4)
	f.x = 4
	f.y = 2
	m.raiseFloating(f)
}

func (m *model) resizeFloating(f *floating, dw, dh int) {
	if f == nil {
		return
	}
	f.w = clampInt(f.w+dw, 8, maxInt(8, m.cols-2))
	f.h = clampInt(f.h+dh, 3, maxInt(3, m.rows-2))
	f.x = clampInt(f.x, 0, maxInt(0, m.cols-f.w))
	f.y = clampInt(f.y, 1, maxInt(1, m.rows-1-f.h))
	m.raiseFloating(f)
}

// defaultFloatingSize is the v3 defaultFloatingWidth/Height: 4/5 x 3/4 of the
// viewport, clamped to the legacy min/max window size.
func (m *model) defaultFloatingSize() (width, height int) {
	width = clampInt(m.cols*4/5,
		minInt(64, maxInt(16, m.cols-8)),
		minInt(112, maxInt(16, m.cols-4)))
	height = clampInt(m.rows*3/4,
		minInt(18, maxInt(4, m.rows-4)),
		minInt(32, maxInt(4, m.rows-2)))
	width = minInt(width, maxInt(8, m.cols-2))
	height = minInt(height, maxInt(3, m.rows-2))
	return width, height
}

// placeFloating centers a window and applies the per-tab cascade (4 cells
// right, 1 down per expanded sibling).
func (m *model) placeFloating(width, height int, tabID string) (x, y int) {
	cascade := 0
	for _, f := range m.floatings {
		if f.tabID == tabID && !f.collapsed {
			cascade++
		}
	}
	x = clampInt(maxInt(0, (m.cols-width)/2)+cascade*4, 0, maxInt(0, m.cols-width))
	y = clampInt(maxInt(1, (m.rows-height)/2)+cascade, 1, maxInt(1, m.rows-1-height))
	return x, y
}

func (m *model) newFloating() app.Cmd {
	m.floatSeq++
	tabID := ""
	if t := m.activeTab(); t != nil {
		tabID = t.id
	}
	width, height := m.defaultFloatingSize()
	x, y := m.placeFloating(width, height, tabID)
	p := m.newPane(fmt.Sprintf("floating-%d", m.floatSeq),
		[]string{"", "  floating pane", "  Ctrl-O z 隐藏 · 拖动标题移动"})
	f := &floating{id: fmt.Sprintf("float-%d", m.floatSeq), tabID: tabID, title: p.title, x: x, y: y, w: width, h: height, pane: p}
	m.floatings = append(m.floatings, f)
	m.activeFloat = f.id
	m.markWorkbenchDirty()
	if !m.demo {
		m.openPicker()
	}
	return nil
}

func (m *model) closeFloating(f *floating) app.Cmd {
	if f == nil {
		return nil
	}
	cmd := m.dropPane(f.pane)
	for i, candidate := range m.floatings {
		if candidate == f {
			m.floatings = append(m.floatings[:i], m.floatings[i+1:]...)
			break
		}
	}
	m.syncActiveFloat()
	m.markWorkbenchDirty()
	if len(m.tabFloatings()) == 0 {
		m.mode = modeLive
	}
	return cmd
}

// fitFloating sizes the window to the terminal content (v3 floating.fit:
// content cols/rows plus the border), then centers it.
func (m *model) fitFloating(f *floating) bool {
	if f == nil {
		return false
	}
	src := m.paneSource(f.pane)
	if src == nil || src.GetCols() <= 0 || src.GetRows() <= 0 {
		return false
	}
	f.w = clampInt(int(src.GetCols())+2, 8, maxInt(8, m.cols-2))
	f.h = clampInt(int(src.GetRows())+2, 3, maxInt(3, m.rows-2))
	f.autoCols, f.autoRows = int(src.GetCols()), int(src.GetRows())
	m.centerFloating(f)
	return true
}

func (m *model) toggleAutoFit(f *floating) {
	if f == nil {
		return
	}
	if f.autoFit {
		f.autoFit = false
		m.notice("auto-fit off")
		m.markWorkbenchDirty()
		return
	}
	if !m.fitFloating(f) {
		m.notice("auto-fit: no terminal")
		return
	}
	f.autoFit = true
	m.notice("auto-fit on")
	m.markWorkbenchDirty()
}

// refreshAutoFitFloatings re-fits windows whose source screen changed size.
func (m *model) refreshAutoFitFloatings() {
	for _, f := range m.floatings {
		if !f.autoFit || f.collapsed {
			continue
		}
		src := m.paneSource(f.pane)
		if src == nil {
			continue
		}
		cols, rows := int(src.GetCols()), int(src.GetRows())
		if cols <= 0 || rows <= 0 || (cols == f.autoCols && rows == f.autoRows) {
			continue
		}
		m.fitFloating(f)
	}
}

func (m *model) clampFloatings() {
	for _, f := range m.floatings {
		f.w = minInt(f.w, maxInt(8, m.cols-2))
		f.h = minInt(f.h, maxInt(3, m.rows-2))
		f.x = clampInt(f.x, 0, maxInt(0, m.cols-f.w))
		f.y = clampInt(f.y, 1, maxInt(1, m.rows-1-f.h))
	}
}
