package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/anytty/anytty/clients/tui/sdk/app"
	apipb "github.com/anytty/anytty/proto/access/apipb"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
	gproto "google.golang.org/protobuf/proto"
)

// openConnections opens the SYSTEM connections overlay (legacy
// system.open_connections) and asks the host for the registered endpoint
// table. The response is parsed in onOp under the "connections.list" op.
func (m *model) openConnections() app.Cmd {
	m.overlay = overlayConnections
	m.connSel = 0
	m.connections = nil
	return m.emit("endpoint.list", nil, opMsg{op: "connections.list"})
}

// treeRow is one selectable workbench-tree entry: a tab, or an expanded pane/float.
type treeRow struct {
	space   int
	tab     int
	paneID  string
	floatID string
}

// openWorkbenchTree opens the workbench navigator (legacy
// system.open_workbench_tree): every workspace with its tabs (and expandable
// panes/floats), Enter jumps to the selected workspace+tab/pane.
func (m *model) openWorkbenchTree() {
	m.overlay = overlayWorkbenchTree
	m.treeQuery = ""
	m.treeSel = 0
	rows := m.treeRows()
	for i, row := range rows {
		if row.space == m.space && row.tab == m.ws().active && row.paneID == "" && row.floatID == "" {
			m.treeSel = i
			break
		}
	}
}

// openLog opens the bounded message log overlay, selecting the newest line
// (the bottom row). This is the on-demand replacement for the suppressed
// top-right toast card.
func (m *model) openLog() {
	m.overlay = overlayLog
	m.logSel = maxInt(0, len(m.logLines)-1)
}

// logWindow returns the inclusive-start, exclusive-end slice of logLines that
// the overlay shows: it keeps logSel visible inside a bounded row count and
// pins to the bottom when every line fits.
func (m *model) logWindow(visible int) (int, int) {
	count := len(m.logLines)
	if count == 0 || visible <= 0 {
		return 0, 0
	}
	visible = minInt(visible, count)
	start := clampInt(m.logSel-visible/2, 0, count-visible)
	return start, start + visible
}

// treeRows flattens the selectable tree rows (tabs, plus expanded panes/floats).
func (m *model) treeRows() []treeRow {
	q := strings.ToLower(strings.TrimSpace(m.treeQuery))
	var rows []treeRow
	for si, ws := range m.spaces {
		for ti, t := range ws.tabs {
			tabMatch := q == "" || strings.Contains(strings.ToLower(ws.name+" "+t.title+" "+t.id), q)
			if tabMatch {
				rows = append(rows, treeRow{space: si, tab: ti})
			}
			expanded := m.treeExpanded != nil && m.treeExpanded[m.treeTabKey(si, ti)]
			if expanded || q != "" {
				for _, p := range t.panes {
					if q == "" || strings.Contains(strings.ToLower(m.paneTitle(p)+" "+p.id), q) {
						rows = append(rows, treeRow{space: si, tab: ti, paneID: p.id})
					}
				}
				for _, f := range m.floatings {
					if f.tabID != t.id {
						continue
					}
					if q == "" || strings.Contains(strings.ToLower(m.paneTitle(f.pane)+" "+f.title+" "+f.id), q) {
						rows = append(rows, treeRow{space: si, tab: ti, floatID: f.id})
					}
				}
			}
		}
	}
	return rows
}

// selectTreeRow jumps to the workspace+tab (and optional pane/float) the tree
// row points at, syncing active floats cleanly.
func (m *model) selectTreeRow(row treeRow) {
	if row.space < 0 || row.space >= len(m.spaces) {
		return
	}
	m.space = row.space
	if row.tab >= 0 && row.tab < len(m.ws().tabs) {
		m.ws().active = row.tab
	}
	m.syncActiveFloat()
	if row.floatID != "" {
		if f := m.floatingByID(row.floatID); f != nil {
			f.collapsed = false
			m.raiseFloating(f)
		}
	} else if row.paneID != "" {
		if p := m.paneByID(row.paneID); p != nil {
			m.focusPaneObject(p)
		}
	}
	m.overlay = ""
	m.mode = modeLive
	m.markWorkbenchDirty()
}

// connSelected returns the highlighted connection, or nil when the table is
// empty (or the selection is out of range).
func (m *model) connSelected() *connectionRow {
	if m.connSel < 0 || m.connSel >= len(m.connections) {
		return nil
	}
	return &m.connections[m.connSel]
}

// storeConnections parses raw endpoint.list JSON rows into connectionRow
// entries and clamps the selection. It is shared by the direct "endpoint.list"
// op and the "connections.list" op the overlay uses.
func (m *model) storeConnections(rows []string) {
	m.connections = nil
	for _, raw := range rows {
		var row struct {
			Name   string `json:"name"`
			Label  string `json:"label"`
			Kind   string `json:"kind"`
			Health string `json:"health"`
		}
		if err := json.Unmarshal([]byte(raw), &row); err == nil && row.Name != "" {
			m.connections = append(m.connections, connectionRow{
				name: row.Name, label: row.Label, kind: row.Kind, health: row.Health,
			})
		}
	}
	m.mergeCloudDevicesIntoConnections()
	m.connSel = clampInt(m.connSel, 0, maxInt(0, len(m.connections)-1))
}

// connTest tests the selected endpoint (legacy connections test key). A
// successful test re-lists so the health column refreshes; the toast reports
// the outcome.
func (m *model) connTest() app.Cmd {
	row := m.connSelected()
	if row == nil {
		m.notice("connections: nothing selected")
		return nil
	}
	return m.emit("endpoint.test", &pb.MethodParams{Endpoint: row.name},
		opMsg{op: "connections.test", endpoint: row.name})
}

// connReconnect reconnects the selected endpoint (legacy connections
// reconnect key), then re-lists so health reflects the fresh dial.
func (m *model) connReconnect() app.Cmd {
	row := m.connSelected()
	if row == nil {
		m.notice("connections: nothing selected")
		return nil
	}
	return m.emit("endpoint.reconnect", &pb.MethodParams{Endpoint: row.name},
		opMsg{op: "connections.reconnect", endpoint: row.name})
}

// v3shell persists its workbench through the access storage API via access.call
// (SDK-GUIDE §5.2), the same mechanism herdr uses. The legacy TUI kept this in
// a host-side workbench store; the v2 contract has no typed workbench method,
// so a program-owned storage partition is the portable equivalent. AppId/scope
// are the program identity, the key is fixed, and the value is a versioned
// plain-JSON document so a future version can migrate it.
const (
	v3shellAppID    = "v3shell"
	workbenchKey    = "workbench"
	workbenchDocVer = 1

	// workbenchSaveDebounce is the trailing quiet period after the last
	// structural edit; workbenchSaveMaxWait bounds how long continuous edits
	// may defer the save.
	workbenchSaveDebounce = 250 * time.Millisecond
	workbenchSaveMaxWait  = 2 * time.Second
)

// workbenchDoc is the persisted workbench: workspaces/tabs/panes, the recursive
// split tree with its size hints, focus, and the header/footer visibility.
type workbenchDoc struct {
	Version           int                  `json:"version"`
	ActiveWorkspace   int                  `json:"active_workspace"`
	HeaderVisible     bool                 `json:"header_visible"`
	FooterVisible     bool                 `json:"footer_visible"`
	PanelPresentation string               `json:"panel_presentation,omitempty"`
	Workspaces        []workbenchWorkspace `json:"workspaces"`
}

type workbenchWorkspace struct {
	Name      string         `json:"name"`
	ActiveTab int            `json:"active_tab"`
	Tabs      []workbenchTab `json:"tabs"`
}

type workbenchTab struct {
	ID        string              `json:"id"`
	Title     string              `json:"title"`
	Focus     int                 `json:"focus"`
	SplitSeq  int                 `json:"split_seq"`
	Root      *workbenchNode      `json:"root,omitempty"`
	Panes     []workbenchPane     `json:"panes"`
	Floatings []workbenchFloating `json:"floatings,omitempty"`
}

// workbenchFloating is the persisted form of one floating window. Like v3,
// only the intent is stored (title/source/collapse/auto-fit); x/y/w/h are NOT
// persisted, because the restore recomputes the display geometry for the
// current viewport and cascade.
type workbenchFloating struct {
	ID        string `json:"id"`
	PaneID    string `json:"pane_id,omitempty"`
	Title     string `json:"title,omitempty"`
	SourceID  string `json:"source_id,omitempty"`
	Locked    bool   `json:"locked,omitempty"`
	Collapsed bool   `json:"collapsed,omitempty"`
	AutoFit   bool   `json:"auto_fit,omitempty"`
}

type workbenchPane struct {
	ID               string `json:"id"`
	Title            string `json:"title,omitempty"`
	SourceID         string `json:"source_id,omitempty"`
	DetachedSourceID string `json:"detached_source_id,omitempty"`
	Locked           bool   `json:"locked,omitempty"`
	// Layout is the pane's view-local content layout. It is omitempty and every
	// field defaults to the legacy auto/start/start/0/0, so older documents
	// (and default panes) stay byte-identical and restore compatibly.
	Layout *workbenchLayout `json:"layout,omitempty"`
}

// workbenchLayout is the persisted form of contentLayout. Empty strings and
// zero pan encode the legacy defaults, so a default pane serializes to nothing.
type workbenchLayout struct {
	Mode   string `json:"mode,omitempty"`
	AlignX string `json:"align_x,omitempty"`
	AlignY string `json:"align_y,omitempty"`
	PanX   int    `json:"pan_x,omitempty"`
	PanY   int    `json:"pan_y,omitempty"`
}

// workbenchNode is one recursive split-tree node: a split (orient/ratio/bias
// and its two children) or a leaf naming a pane id. seq is preserved so the
// restored tree keeps the same divider identities.
type workbenchNode struct {
	Orient string         `json:"orient,omitempty"`
	Ratio  float64        `json:"ratio,omitempty"`
	Bias   int            `json:"bias,omitempty"`
	Seq    int            `json:"seq,omitempty"`
	A      *workbenchNode `json:"a,omitempty"`
	B      *workbenchNode `json:"b,omitempty"`
	PaneID string         `json:"pane,omitempty"`
}

// workbenchDoc snapshots the in-memory model. Panes carry their source binding
// so a restart can re-bind by id once the next sources snapshot arrives.
func (m *model) workbenchDoc() workbenchDoc {
	pres := ""
	if m.presentation == "split-line" {
		pres = "split-line"
	}
	doc := workbenchDoc{
		Version:           workbenchDocVer,
		ActiveWorkspace:   m.space,
		HeaderVisible:     m.headerVisible,
		FooterVisible:     m.footerVisible,
		PanelPresentation: pres,
		Workspaces:        make([]workbenchWorkspace, 0, len(m.spaces)),
	}
	for _, ws := range m.spaces {
		entry := workbenchWorkspace{Name: ws.name, ActiveTab: ws.active, Tabs: make([]workbenchTab, 0, len(ws.tabs))}
		for _, t := range ws.tabs {
			tabEntry := workbenchTab{ID: t.id, Title: t.title, Focus: t.focus, SplitSeq: t.splitSeq, Root: workbenchNodeOf(t.root)}
			for _, p := range t.panes {
				tabEntry.Panes = append(tabEntry.Panes, workbenchPane{
					ID: p.id, Title: p.title, SourceID: p.sourceID, DetachedSourceID: p.detachedSourceID,
					Locked: p.locked, Layout: workbenchLayoutOf(p.layout),
				})
			}
			for _, f := range m.floatings {
				if f.tabID != t.id || f.pane == nil {
					continue
				}
				title := f.title
				if title == "" {
					title = f.pane.title
				}
				tabEntry.Floatings = append(tabEntry.Floatings, workbenchFloating{
					ID: f.id, PaneID: f.pane.id, Title: title,
					SourceID: f.pane.sourceID, Locked: f.pane.locked,
					Collapsed: f.collapsed, AutoFit: f.autoFit,
				})
			}
			entry.Tabs = append(entry.Tabs, tabEntry)
		}
		doc.Workspaces = append(doc.Workspaces, entry)
	}
	return doc
}

// workbenchLayoutOf encodes a pane's content layout, returning nil for the
// default so a default pane serializes without a layout field (backward
// compatible documents).
func workbenchLayoutOf(layout contentLayout) *workbenchLayout {
	layout = layout.normalized()
	if layout.isDefault() {
		return nil
	}
	return &workbenchLayout{
		Mode: layout.mode, AlignX: layout.alignX, AlignY: layout.alignY,
		PanX: layout.panX, PanY: layout.panY,
	}
}

// contentLayoutFromWorkbench decodes a persisted layout, defaulting every
// missing/zero field to the legacy auto/start/start/0/0.
func contentLayoutFromWorkbench(doc *workbenchLayout) contentLayout {
	if doc == nil {
		return contentLayout{}.normalized()
	}
	return contentLayout{
		mode: doc.Mode, alignX: doc.AlignX, alignY: doc.AlignY, panX: doc.PanX, panY: doc.PanY,
	}.normalized()
}

func workbenchNodeOf(node treeNode) *workbenchNode {
	switch n := node.(type) {
	case *leaf:
		if n == nil || n.pane == nil {
			return nil
		}
		return &workbenchNode{PaneID: n.pane.id}
	case *split:
		if n == nil {
			return nil
		}
		return &workbenchNode{Orient: n.orient, Ratio: n.ratio, Bias: n.bias, Seq: n.seq, A: workbenchNodeOf(n.a), B: workbenchNodeOf(n.b)}
	}
	return nil
}

// applyWorkbenchDoc replaces the model layout from a persisted document. It
// validates and normalizes every entry and rebuilds the split tree; sources
// are re-bound by id on the next sources snapshot (an unbound pane shows as an
// empty panel). It reports false when the document has nothing usable, so the
// caller keeps the default seed.
func (m *model) applyWorkbenchDoc(doc workbenchDoc) bool {
	spaces := make([]*workspace, 0, len(doc.Workspaces))
	for _, wsEntry := range doc.Workspaces {
		ws := &workspace{name: wsEntry.Name}
		for _, tabEntry := range wsEntry.Tabs {
			if tabEntry.ID == "" {
				continue
			}
			panes := make(map[string]*pane, len(tabEntry.Panes))
			var ordered []*pane
			for _, pe := range tabEntry.Panes {
				if pe.ID == "" {
					continue
				}
				p := &pane{id: pe.ID, title: pe.Title, sourceID: pe.SourceID, detachedSourceID: pe.DetachedSourceID, locked: pe.Locked, layout: contentLayoutFromWorkbench(pe.Layout)}
				panes[pe.ID] = p
				ordered = append(ordered, p)
			}
			if len(ordered) == 0 {
				continue
			}
			root := buildWorkbenchNode(tabEntry.Root, panes)
			if root == nil {
				root = &leaf{pane: ordered[0]}
			}
			t := &tab{id: tabEntry.ID, title: tabEntry.Title, root: root, splitSeq: maxInt(tabEntry.SplitSeq, maxSplitSeq(root))}
			t.rebuild()
			if len(t.panes) == 0 {
				continue
			}
			t.focus = clampInt(tabEntry.Focus, 0, len(t.panes)-1)
			ws.tabs = append(ws.tabs, t)
		}
		if len(ws.tabs) == 0 {
			continue
		}
		ws.active = clampInt(wsEntry.ActiveTab, 0, len(ws.tabs)-1)
		spaces = append(spaces, ws)
	}
	if len(spaces) == 0 {
		return false
	}
	m.spaces = spaces
	m.space = clampInt(doc.ActiveWorkspace, 0, len(spaces)-1)
	m.headerVisible = doc.HeaderVisible
	m.footerVisible = doc.FooterVisible
	if doc.PanelPresentation == "split-line" {
		m.presentation = "split-line"
	} else {
		m.presentation = "card"
	}
	m.zoomPane = ""
	m.tabSeq = maxInt(m.tabSeq, maxTabSeq(spaces))
	m.paneSeq = maxInt(m.paneSeq, maxPaneSeq(spaces))
	m.restoreFloats(doc)
	return true
}

// restoreFloats rebuilds the per-tab floating windows from the document. The
// stored geometry is deliberately not trusted: v3 recomputes the rect for the
// current viewport, the content size and the per-tab cascade.
func (m *model) restoreFloats(doc workbenchDoc) {
	floatsByTab := map[string][]workbenchFloating{}
	for _, ws := range doc.Workspaces {
		for _, t := range ws.Tabs {
			if len(t.Floatings) > 0 {
				floatsByTab[t.ID] = t.Floatings
			}
		}
	}
	m.floatings = nil
	m.activeFloat = ""
	for _, ws := range m.spaces {
		for _, t := range ws.tabs {
			for _, wf := range floatsByTab[t.id] {
				m.restoreFloating(t.id, wf)
			}
		}
	}
	m.syncActiveFloat()
}

func (m *model) restoreFloating(tabID string, wf workbenchFloating) {
	if wf.ID == "" {
		m.floatSeq++
		wf.ID = "float-" + strconv.Itoa(m.floatSeq)
	}
	paneID := wf.PaneID
	if paneID == "" {
		paneID = "floating-" + strconv.Itoa(atoiNode(wf.ID, "float-"))
	}
	title := wf.Title
	if title == "" {
		title = "floating"
	}
	p := &pane{id: paneID, title: title, sourceID: wf.SourceID, locked: wf.Locked}
	if wf.SourceID == "" {
		p.lines = []string{"", "  floating pane", "  Ctrl-O z 折叠 · 拖动标题移动"}
	}
	width, height := m.defaultFloatingSize()
	if src := m.sourceByID(wf.SourceID); src != nil && src.GetCols() > 0 && src.GetRows() > 0 {
		width = clampInt(int(src.GetCols())+2, 8, maxInt(8, m.cols-2))
		height = clampInt(int(src.GetRows())+2, 3, maxInt(3, m.rows-2))
	}
	x, y := m.placeFloating(width, height, tabID)
	f := &floating{
		id: wf.ID, tabID: tabID, title: title, x: x, y: y, w: width, h: height,
		collapsed: wf.Collapsed, pane: p, autoFit: wf.AutoFit,
	}
	if src := m.sourceByID(wf.SourceID); src != nil {
		f.autoCols, f.autoRows = int(src.GetCols()), int(src.GetRows())
	}
	m.floatings = append(m.floatings, f)
	if n := atoiNode(wf.ID, "float-"); n > m.floatSeq {
		m.floatSeq = n
	}
}

// buildWorkbenchNode reconstructs one tree node from its document form. A leaf
// whose pane id is unknown, or a split with no surviving children, is dropped
// so the restored tree never references a missing pane.
func buildWorkbenchNode(node *workbenchNode, panes map[string]*pane) treeNode {
	if node == nil {
		return nil
	}
	if node.PaneID != "" {
		if p := panes[node.PaneID]; p != nil {
			return &leaf{pane: p}
		}
		return nil
	}
	a := buildWorkbenchNode(node.A, panes)
	b := buildWorkbenchNode(node.B, panes)
	switch {
	case a == nil && b == nil:
		return nil
	case a == nil:
		return b
	case b == nil:
		return a
	}
	orient := node.Orient
	if orient != "col" {
		orient = "row"
	}
	return &split{orient: orient, ratio: node.Ratio, bias: node.Bias, seq: node.Seq, a: a, b: b}
}

func maxSplitSeq(node treeNode) int {
	sp, ok := node.(*split)
	if !ok || sp == nil {
		return 0
	}
	return maxInt(sp.seq, maxInt(maxSplitSeq(sp.a), maxSplitSeq(sp.b)))
}

func maxTabSeq(spaces []*workspace) int {
	max := 0
	for _, ws := range spaces {
		for _, t := range ws.tabs {
			if n := atoiNode(t.id, "tab-"); n > max {
				max = n
			}
		}
	}
	return max
}

func maxPaneSeq(spaces []*workspace) int {
	max := 0
	for _, ws := range spaces {
		for _, t := range ws.tabs {
			for _, p := range t.panes {
				if n := atoiNode(p.id, "pane-"); n > max {
					max = n
				}
			}
		}
	}
	return max
}

// --- access.call storage ---

// workbenchStorageKey is the program identity + fixed key for the persisted
// workbench (SDK-GUIDE §5.2): AppId "v3shell", PRIVATE scope, key "workbench".
func workbenchStorageKey() *apipb.StorageKey {
	return &apipb.StorageKey{AppId: v3shellAppID, Scope: apipb.StorageScope_STORAGE_SCOPE_PRIVATE, Key: workbenchKey}
}

// storageGetCmd asks the host for the saved workbench through access.call.
func (m *model) storageGetCmd() app.Cmd {
	command, err := gproto.Marshal(&apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_StorageGet{StorageGet: &apipb.StorageGetCommand{Key: workbenchStorageKey()}},
	})
	if err != nil {
		return nil
	}
	return m.emit("access.call", &pb.MethodParams{Endpoint: "local", AccessCommand: command}, opMsg{op: "workbench.get"})
}

// storageSetCmd writes the workbench document through access.call.
func (m *model) storageSetCmd(value []byte) app.Cmd {
	command, err := gproto.Marshal(&apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_StoragePut{StoragePut: &apipb.StoragePutCommand{Key: workbenchStorageKey(), Value: value}},
	})
	if err != nil {
		return nil
	}
	return m.emit("access.call", &pb.MethodParams{Endpoint: "local", AccessCommand: command}, opMsg{op: "workbench.set"})
}

// loadWorkbenchCmd runs once at HELLO: it asks for the saved workbench and
// applies it in onWorkbenchGet. Demo/offline runs and hosts without a client
// keep the default seed and never touch storage.
func (m *model) loadWorkbenchCmd() app.Cmd {
	if !m.host || m.demo || m.client == nil {
		return nil
	}
	return m.storageGetCmd()
}

// saveWorkbenchCmd persists the workbench immediately (the flush path used by
// drag release and by the debounce tick). The regular coalescing path is
// scheduleWorkbenchSave; this function performs the actual storage.put.
func (m *model) saveWorkbenchCmd() app.Cmd {
	if m.client == nil || !m.workbenchReady || m.savePending || !m.workbenchDirty {
		return nil
	}
	value, err := json.Marshal(m.workbenchDoc())
	if err != nil {
		return nil
	}
	m.workbenchDirty = false
	m.savePending = true
	m.saveTickArmed = false
	m.workbenchDirtyAt = time.Time{}
	m.workbenchLastDirty = time.Time{}
	return m.storageSetCmd(value)
}

// scheduleWorkbenchSave arms one trailing save tick for a dirty workbench. It
// is called by Update's tail after every message; the armed flag keeps a burst
// of edits to a single timer, and the tick itself re-arms while edits keep
// arriving (bounded by workbenchSaveMaxWait). Drags deliberately defer saving.
func (m *model) scheduleWorkbenchSave() app.Cmd {
	if m.demo || m.client == nil || !m.workbenchReady || m.savePending || !m.workbenchDirty {
		return nil
	}
	if m.saveTickArmed || m.dragging != "" {
		return nil
	}
	now := time.Now()
	if m.workbenchDirtyAt.IsZero() {
		m.workbenchDirtyAt = now
	}
	if m.workbenchLastDirty.Before(m.workbenchDirtyAt) {
		m.workbenchLastDirty = now
	}
	m.saveTickArmed = true
	return app.Tick(m.workbenchSaveDelay(now))
}

// workbenchSaveDelay is the next trailing delay, capped by the maximum wait
// measured from the start of the dirty burst.
func (m *model) workbenchSaveDelay(now time.Time) time.Duration {
	delay := workbenchSaveDebounce - now.Sub(m.workbenchLastDirty)
	if delay < 0 {
		delay = 0
	}
	if max := workbenchSaveMaxWait - now.Sub(m.workbenchDirtyAt); max < delay {
		if max < 0 {
			max = 0
		}
		delay = max
	}
	return delay
}

// applyWorkbenchSaveTick handles the armed trailing timer: a drag keeps
// deferring it, a fresh edit re-arms it for the remaining quiet period, and
// otherwise the workbench is written once.
func (m *model) applyWorkbenchSaveTick() app.Cmd {
	if !m.saveTickArmed {
		return nil
	}
	m.saveTickArmed = false
	if m.demo || m.client == nil || !m.workbenchReady || m.savePending || !m.workbenchDirty {
		return nil
	}
	if m.dragging != "" {
		// The release handler flushes; keep the arm alive so a drag that never
		// produces a release still saves after the max wait via this loop.
		m.saveTickArmed = true
		return app.Tick(workbenchSaveDebounce)
	}
	now := time.Now()
	if now.Sub(m.workbenchLastDirty) < workbenchSaveDebounce && now.Sub(m.workbenchDirtyAt) < workbenchSaveMaxWait {
		m.saveTickArmed = true
		return app.Tick(m.workbenchSaveDelay(now))
	}
	return m.saveWorkbenchCmd()
}

// flushWorkbenchCmd writes a dirty workbench now (drag release). A save already
// in flight keeps the dirty flag; onWorkbenchSet schedules the retry.
func (m *model) flushWorkbenchCmd() app.Cmd {
	if m.demo || m.client == nil || !m.workbenchReady || m.savePending || !m.workbenchDirty {
		return nil
	}
	return m.saveWorkbenchCmd()
}

// flushWorkbenchSync writes a dirty workbench synchronously before quitting.
// The response is intentionally ignored: the process is exiting, so the only
// requirement is that the storage.put request reached the host first.
func (m *model) flushWorkbenchSync() {
	if m.demo || m.client == nil || !m.workbenchReady || !m.workbenchDirty {
		return
	}
	value, err := json.Marshal(m.workbenchDoc())
	if err != nil {
		return
	}
	m.workbenchDirty = false
	m.saveTickArmed = false
	m.workbenchDirtyAt = time.Time{}
	m.workbenchLastDirty = time.Time{}
	if cmd := m.storageSetCmd(value); cmd != nil {
		app.RunCmd(cmd)
	}
}

// markWorkbenchDirty flags a structural change for the next save. The trailing
// timer is armed by Update's tail; the timestamps measure the quiet period and
// the maximum wait of the current dirty burst.
func (m *model) markWorkbenchDirty() {
	if m.demo || m.client == nil {
		return
	}
	now := time.Now()
	if !m.workbenchDirty || m.workbenchDirtyAt.IsZero() {
		m.workbenchDirtyAt = now
	}
	m.workbenchDirty = true
	m.workbenchLastDirty = now
}

// onWorkbenchGet applies a saved workbench. A host rejection that means "not
// set" (or a NOT_FOUND ApiError envelope) keeps the default seed; any other
// failure is only logged to the message log.
func (m *model) onWorkbenchGet(v opMsg) app.Cmd {
	if !v.ok {
		if !isStorageNotFound(v.err) {
			if v.err == "" {
				m.notice("workbench restore failed: access unavailable")
			} else {
				m.notice("workbench restore failed: " + v.err)
			}
		}
		return m.markWorkbenchReady()
	}
	if len(v.accessResult) == 0 {
		m.notice("workbench restore failed: access unavailable")
		return m.markWorkbenchReady()
	}
	var envelope apipb.ResultEnvelope
	if err := gproto.Unmarshal(v.accessResult, &envelope); err != nil {
		m.notice("workbench restore failed: bad storage result")
		return m.markWorkbenchReady()
	}
	if apiErr := envelope.GetError(); apiErr != nil {
		if apiErr.GetCode() != apipb.ApiErrorCode_API_ERROR_CODE_NOT_FOUND {
			m.notice("workbench restore failed: " + apiErr.GetMessage())
		}
		return m.markWorkbenchReady()
	}
	value := envelope.GetStorageGet().GetEntry().GetValue()
	if len(value) == 0 {
		return m.markWorkbenchReady()
	}
	var doc workbenchDoc
	if err := json.Unmarshal(value, &doc); err != nil {
		m.notice("workbench restore failed: bad json")
		return m.markWorkbenchReady()
	}
	if m.applyWorkbenchDoc(doc) {
		m.notice("workbench restored")
	}
	// Sources may have arrived before the restored layout, so the panes now
	// bound to a source have never asked for an attach. Reconcile after applying
	// the document; the reverse order is covered by onSources' own reconcile.
	return chain(m.markWorkbenchReady(), m.reconcileSources())
}

// onWorkbenchSet clears the in-flight flag and retries when a newer change
// landed during the save; a failure keeps the change dirty for the next edit.
func (m *model) onWorkbenchSet(v opMsg) app.Cmd {
	m.savePending = false
	if !v.ok {
		m.workbenchDirty = true
		if v.err != "" {
			m.notice("workbench save failed: " + v.err)
		}
		return nil
	}
	if len(v.accessResult) > 0 {
		var envelope apipb.ResultEnvelope
		if err := gproto.Unmarshal(v.accessResult, &envelope); err == nil {
			if apiErr := envelope.GetError(); apiErr != nil {
				m.workbenchDirty = true
				m.notice("workbench save failed: " + apiErr.GetMessage())
				return nil
			}
		}
	}
	if m.workbenchDirty {
		return m.scheduleWorkbenchSave()
	}
	return nil
}

// markWorkbenchReady opens the save gate and schedules a change made while the
// initial load was still in flight.
func (m *model) markWorkbenchReady() app.Cmd {
	m.workbenchReady = true
	if m.workbenchDirty {
		return m.scheduleWorkbenchSave()
	}
	return nil
}

// isStorageNotFound reports whether a rejected storage call means "the key is
// not set". The host surfaces the access layer's not-found text on the RESPONSE
// itself when the storage stack rejects the call.
func isStorageNotFound(errText string) bool {
	return strings.Contains(strings.ToLower(errText), "not found")
}
