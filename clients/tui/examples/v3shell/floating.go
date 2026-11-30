package main

import (
	"fmt"

	"github.com/anytty/anytty/clients/tui/sdk/app"
)

// floating is one floating window over the tab body.
type floating struct {
	id         string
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
	for i := len(m.floatings) - 1; i >= 0; i-- {
		if !m.floatings[i].collapsed {
			m.activeFloat = m.floatings[i].id
			return
		}
	}
	if len(m.floatings) > 0 {
		m.activeFloat = m.floatings[len(m.floatings)-1].id
	}
}

// topExpandedFloatID is the v3 topExpandedFloatingID: the topmost window that
// is still visible, used as the next input target after a collapse/close.
func (m *model) topExpandedFloatID() string {
	for i := len(m.floatings) - 1; i >= 0; i-- {
		if !m.floatings[i].collapsed {
			return m.floatings[i].id
		}
	}
	return ""
}

func (m *model) activeFloating() *floating {
	for _, f := range m.floatings {
		if f.id == m.activeFloat {
			return f
		}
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

func (m *model) toggleFloatingCollapse(f *floating) {
	f.collapsed = !f.collapsed
	if f.collapsed {
		m.dragging = ""
		// Keep the window as the menu target so z/close still act on it. Live
		// input cannot reach it: focusContentPane and attach both skip a
		// collapsed float.
		m.notice("collapsed " + f.id)
	} else {
		m.raiseFloating(f)
	}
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

func (m *model) newFloating() app.Cmd {
	m.floatSeq++
	width := clampInt(m.cols*4/5,
		minInt(64, maxInt(16, m.cols-8)),
		minInt(112, maxInt(16, m.cols-4)))
	height := clampInt(m.rows*3/4,
		minInt(18, maxInt(4, m.rows-4)),
		minInt(32, maxInt(4, m.rows-2)))
	width = minInt(width, maxInt(8, m.cols-2))
	height = minInt(height, maxInt(3, m.rows-2))
	cascade := 0
	for _, f := range m.floatings {
		if !f.collapsed {
			cascade++
		}
	}
	x := clampInt(maxInt(0, (m.cols-width)/2)+cascade*4, 0, maxInt(0, m.cols-width))
	y := clampInt(maxInt(1, (m.rows-height)/2)+cascade, 1, maxInt(1, m.rows-1-height))
	p := m.newPane(fmt.Sprintf("floating-%d", m.floatSeq),
		[]string{"", "  floating pane", "  Ctrl-O z 折叠 · 拖动标题移动"})
	f := &floating{id: fmt.Sprintf("float-%d", m.floatSeq), title: p.title, x: x, y: y, w: width, h: height, pane: p}
	m.floatings = append(m.floatings, f)
	m.activeFloat = f.id
	if !m.demo {
		m.openPicker()
	}
	return nil
}

func (m *model) closeFloating(f *floating) {
	for i, candidate := range m.floatings {
		if candidate == f {
			m.floatings = append(m.floatings[:i], m.floatings[i+1:]...)
			break
		}
	}
	m.activeFloat = m.topExpandedFloatID()
	if len(m.floatings) == 0 {
		m.mode = modeLive
	}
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
		return
	}
	if !m.fitFloating(f) {
		m.notice("auto-fit: no terminal")
		return
	}
	f.autoFit = true
	m.notice("auto-fit on")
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
