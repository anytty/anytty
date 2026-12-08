package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/anytty/anytty/clients/tui/sdk"
	"github.com/anytty/anytty/clients/tui/sdk/app"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// sourceAttachStatus is the per-source automatic follower attach state.
const (
	sourceAttachIdle      = "idle"
	sourceAttachRequested = "requested"
	sourceAttachAttached  = "attached"
	sourceAttachFailed    = "failed"

	maxAttachAttempts = 3
)

// sourceAttachState is the reconcile state of one source's automatic attach.
type sourceAttachState struct {
	status   string
	attempts int
}

// workspace groups tabs and remembers the active one.
type workspace struct {
	name   string
	tabs   []*tab
	active int
}

// ------------------------------------------------------------------- model

const (
	modeLive      = "live"
	modePane      = "pane"
	modeResize    = "resize"
	modeTab       = "tab"
	modeWorkspace = "workspace"
	modeSystem    = "system"
	modeFloating  = "floating"

	overlayPicker        = "picker"
	overlayPrompt        = "prompt"
	overlayHelp          = "help"
	overlayClipboard     = "clipboard"
	overlayConnections   = "connections"
	overlayWorkbenchTree = "workbench-tree"
	overlayLog           = "log"
	overlayFloatOverview = "float-overview"
	overlayTerminalPool  = "terminal-pool"
)

// logMaxLines bounds the message log; the oldest lines are dropped once it is
// full. logOverlayMaxRows caps how many lines one log overlay page shows.
const (
	logMaxLines       = 200
	logOverlayMaxRows = 20
)

// connectionRow is one parsed endpoint.list row: the registered endpoint name
// (the wire target for endpoint.test/reconnect), its display label, kind and
// current health. The legacy TUI showed this same table behind
// system.open_connections.
type connectionRow struct {
	name      string
	label     string
	kind      string
	health    string
	needsPair bool
}

// Picker status filter order matches main's terminal_picker.status_next cycle:
// Running -> Exited -> All. Running is the default.
const (
	pickerFilterRunning = iota
	pickerFilterExited
	pickerFilterAll
)

// model is the program state machine (the ChromeApp port plus the full v3
// scene/action table from the recommended yaml).
// emitter is the RESULT transport subset the model uses; *sdk.Client
// implements it and tests substitute a fake.
type emitter interface {
	Emit(method string, params *pb.MethodParams, onResponse func(*pb.Response)) (uint64, error)
}

type model struct {
	client emitter
	host   bool
	demo   bool

	viewID string
	epoch  uint64
	// attachStates tracks the automatic follower attach per source (idle,
	// requested, attached, failed) instead of a permanent one-shot set. A
	// failed attach may be retried by a later reconcileSources pass, bounded by
	// maxAttachAttempts; a removed source drops its state.
	attachStates map[string]*sourceAttachState
	cols         int
	rows         int

	headerVisible     bool
	footerVisible     bool
	presentation      string // "card" (default) or "split-line"
	dimInactivePanels bool
	shortcutRemap     map[string]string

	spaces []*workspace
	space  int

	tabSeq, paneSeq, floatSeq int

	mode              string
	modeEnteredAt     time.Time
	stickyTimeout     time.Duration
	passthroughWindow time.Duration
	lastPrefixKey     string
	lastPrefixAt      time.Time
	currentKeyEventID string
	modeTickArmed     bool
	shortcutLocked    bool
	overlay        string
	picker         int
	pickerTab      int
	// attachTargetRef 是启动时 -attach 指定的 <endpoint>:<terminal>。
	// sources 到达后按目标选中对应 endpoint tab 并自动 attach，仅消费一次。
	attachTargetRef string
	pickerQuery     string
	pickerFilter    int      // pickerFilterRunning/Exited/All
	pickerTagsOpen      bool     // Ctrl-T opens the tag checkbox sub-view
	pickerTags          []string // selected public tag labels
	pickerTagSel        int
	pickerTagQuery      string
	pickerEndpointsOpen bool // Ctrl-O opens the endpoint selector sub-popup
	pickerEndpointSel   int
	pickerEndpointQuery string
	// Terminal Pool / Manager overlay state (Ctrl-G p/m/t).
	poolSel   int
	poolQuery string
	// empty CTA selection lives on the pane (pane.emptySel), not the model, so
	// selecting Close in one empty panel never carries over to another.
	prompt                         string
	promptCursor                   int
	promptSel                      int
	promptKind                     string
	promptTargetKind               string // disambiguates rename target: "workspace", "tab", "pane", "terminal"
	promptRef                      string
	promptEndpoint                 string
	promptFields                   []string
	promptCursors                  []int
	promptField                    int
	promptError                    string
	promptPublicTagList            bool
	promptSuggestions              []string
	promptSuggestionSel            int
	promptSuggestionFocused        bool
	promptSuggestionTitle          string
	promptSuggestionEmpty          string
	promptSuggestionOffset         int
	promptSuggestionField          int
	promptSuggestionValue          string
	promptSuggestionCursor         int
	promptSuggestionEndpoint       string
	promptSuggestionFocusRequested bool
	promptDefaults                 createDefaults
	createDefaults                 map[string]createDefaults
	createDrafts                   map[string]createDraft
	clipboard        []string
	clipboardIDs     []string
	customClipboard  []string
	clipQuery        string
	clipSplitRatio   float64
	pasteLatestRef   string
	clipSel          int
	clipEditIndex    int
	helpScroll       int

	// connections backs the SYSTEM connections overlay (legacy
	// system.open_connections): the parsed endpoint.list rows and the selected
	// row. connSel indexes into connections while the overlay is open.
	connections []connectionRow
	connSel     int

	// treeSel is the selected row of the workbench-tree overlay (a flattened
	// workspace -> tab -> optional pane/float tree). Clicking/Enter jumps.
	treeSel      int
	treeQuery    string
	treeExpanded map[string]bool

	// workbench persistence via access.call storage (README §4). workbenchDirty
	// is set by every structural mutation; scheduleWorkbenchSave coalesces a
	// burst into one trailing save (250ms, max 2s wait) driven by app.Tick.
	// Drags defer the save; release and quit flush it.
	workbenchDirty     bool
	workbenchReady     bool
	savePending        bool
	saveTickArmed      bool
	workbenchDirtyAt   time.Time
	workbenchLastDirty time.Time

	floatings   []*floating
	activeFloat string
	floatSel    int

	// logLines is the bounded message log (newest last, cap logMaxLines). The
	// legacy v3 TUI suppressed the top-right toast card, so user-facing
	// status/diagnostic messages are collected here and reviewed on demand in
	// the `log` overlay instead of being drawn persistently.
	logLines []string
	// logSel is the selected row of the log overlay (an index into logLines).
	logSel int
	// headerWarning holds the latest warning/error notice shown in the header's
	// right-hand warning slot (legacy RenderHeader warning badge).
	headerWarning string

	sources       []*pb.Source
	sourcesReady  bool
	terminalCount int

	// copyPanes holds one copy/scrollback session per pane (the old
	// CopyModeByView model): presence = that pane's copy scene is open. Only
	// the focused pane's session owns input.
	copyPanes map[string]*copyState

	// ownerPaneBySource is the manual resize-owner designation (the legacy
	// panel.take_owner model): sourceID -> owning pane id. Ownership is never
	// inferred from focus, so clicking a follower pane cannot silently steal the
	// single terminal size. A missing entry falls back to the first pane bound
	// to that source in the active tab.
	ownerPaneBySource map[string]string

	zoomPane string

	dragging   string
	dragOffset int
	dragLastX  int
	dragStartW int
	dragStartH int
	dragLastY  int
	requestID  uint64
	cursor     *cursorPos
	keys       sdk.Keys
	sentKeys   sdk.Keys

	// copyDrag* is the active copy-drag edge auto-scroll state (legacy
	// mouseDrag.HistoryScrollDirection plus its 100ms timer): dir is -1 older /
	// +1 newer / 0 off, pane is the copy session it belongs to, and tick records
	// that one app.Tick step is outstanding so a new direction never arms a
	// second timer.
	copyDragDir  int
	copyDragPane string
	copyDragTick bool
}

type cursorPos struct{ x, y int }

type createDefaults struct {
	command []string
	cwd     string
	loaded  bool
	err     string
}

type createDraft struct {
	command string
	cwd     string
}

const promptSuggestionVisibleRows = 6

func newModel(client emitter, demo bool) *model {
	stickyTimeout := time.Duration(0)
	if client != nil {
		stickyTimeout = 3 * time.Second
	}
	m := &model{
		client:            client,
		host:              client != nil,
		demo:              demo,
		cols:              120,
		rows:              32,
		headerVisible:     true,
		footerVisible:     true,
		presentation:      "card",
		dimInactivePanels: true,
		mode:              modeLive,
		stickyTimeout:     stickyTimeout,
		passthroughWindow: 1 * time.Second,
	}
	m.copyPanes = map[string]*copyState{}
	m.ownerPaneBySource = map[string]string{}
	m.attachStates = map[string]*sourceAttachState{}
	m.createDefaults = map[string]createDefaults{}
	m.createDrafts = map[string]createDraft{}
	m.treeExpanded = map[string]bool{}
	m.clipSplitRatio = 0.45
	m.spaces = []*workspace{{name: "main"}}
	m.ws().tabs = []*tab{makeTab("tab-1", "main", []*pane{m.newPane("empty", nil)}, "row")}
	m.tabSeq = 1
	if demo {
		m.loadDemo()
	}
	return m
}

func (m *model) ws() *workspace { return m.spaces[m.space] }

func (m *model) activeTab() *tab {
	ws := m.ws()
	if len(ws.tabs) == 0 {
		return nil
	}
	if ws.active < 0 {
		ws.active = 0
	}
	if ws.active >= len(ws.tabs) {
		ws.active = len(ws.tabs) - 1
	}
	return ws.tabs[ws.active]
}

func (m *model) newPane(title string, lines []string) *pane {
	m.paneSeq++
	return &pane{id: fmt.Sprintf("pane-%d", m.paneSeq), title: title, lines: append([]string(nil), lines...)}
}

func (m *model) sourceByID(id string) *pb.Source {
	for _, src := range m.sources {
		if src.GetId() == id {
			return src
		}
	}
	return nil
}

func (m *model) terminals() []*pb.Source {
	var out []*pb.Source
	for _, src := range m.sources {
		if src.GetKind() == "terminal" && src.GetId() != "" {
			out = append(out, src)
		}
	}
	return out
}

func (m *model) focusPane() *pane {
	t := m.activeTab()
	if t == nil || len(t.panes) == 0 {
		return nil
	}
	if t.focus < 0 {
		t.focus = 0
	}
	if t.focus >= len(t.panes) {
		t.focus = len(t.panes) - 1
	}
	return t.panes[t.focus]
}

func (m *model) paneByID(id string) *pane {
	for _, ws := range m.spaces {
		for _, t := range ws.tabs {
			for _, p := range t.panes {
				if p.id == id {
					return p
				}
			}
		}
	}
	for _, f := range m.floatings {
		if f.pane.id == id {
			return f.pane
		}
	}
	return nil
}

func (m *model) tabOfPane(p *pane) (int, *tab) {
	ws := m.ws()
	for index, t := range ws.tabs {
		for _, candidate := range t.panes {
			if candidate == p {
				return index, t
			}
		}
	}
	return -1, nil
}

// localPaneCount is how many panes in this program observe one source: every
// pane across all workspaces/tabs and every floating window counts, because the
// daemon sees each pane as one observer of the shared terminal. Deduping is
// unnecessary (each pane is exactly one observer) and would be wrong: two panes
// on the same source are two attachments.
func (m *model) localPaneCount(sourceID string) int {
	if sourceID == "" {
		return 0
	}
	count := 0
	for _, ws := range m.spaces {
		for _, t := range ws.tabs {
			for _, p := range t.panes {
				if p.sourceID == sourceID {
					count++
				}
			}
		}
	}
	for _, f := range m.floatings {
		if f.pane.sourceID == sourceID {
			count++
		}
	}
	return count
}

// attachCount is the pane chrome badge's observer count. The daemon reports
// the authoritative total across all clients, but this program shares ONE
// attachment per source across all its panes, so the daemon counts this client
// once no matter how many panes are bound. Replacing that single shared
// contribution with the local pane count yields the true visible total:
//
//	daemonAttachmentCount + localPaneCount - 1
//
// A source that reports 0 has no daemon count available (a local source or the
// demo), so the daemon's single shared seat is not in the total and the result
// is simply localPaneCount; therefore a lone pane still shows x1. The value is
// clamped to >= 0 and a pane with no source shows 0.
func (m *model) attachCount(p *pane) int {
	src := m.paneSource(p)
	if src == nil {
		return 0
	}
	local := m.localPaneCount(p.sourceID)
	daemon := int(src.GetAttachmentCount())
	if daemon <= 0 {
		return local
	}
	return maxInt(0, daemon+local-1)
}

// ------------------------------------------------------------------ update

func (m *model) Init() app.Cmd {
	return chain(app.SetKeys(m.claim()), m.loadWorkbenchCmd())
}

// notice records one user-facing status/diagnostic line in the bounded message
// log (newest last). The legacy v3 TUI suppressed the top-right toast card
// ("暂时屏蔽右上角 toast 卡片"), so nothing is drawn persistently; the `log`
// overlay is the on-demand view. Empty messages are ignored.
func isWarningNotice(msg string) bool {
	lower := strings.ToLower(msg)
	for _, kw := range []string{"failed", "error", "denied", "offline", "unavailable", "timeout", "warning", "unreachable", "exited"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func (m *model) notice(msg string) {
	trimmed := strings.TrimSpace(msg)
	if trimmed == "" {
		return
	}
	m.logLines = append(m.logLines, trimmed)
	if len(m.logLines) > logMaxLines {
		m.logLines = m.logLines[len(m.logLines)-logMaxLines:]
	}
	if isWarningNotice(trimmed) {
		m.headerWarning = trimmed
	} else {
		m.headerWarning = ""
	}
}

// lastNotice returns the newest logged message, or "" when the log is empty.
func (m *model) lastNotice() string {
	if len(m.logLines) == 0 {
		return ""
	}
	return m.logLines[len(m.logLines)-1]
}

func (m *model) Reset(epoch uint64) {
	m.epoch = epoch
	m.dragging = ""
	m.clearCopyDragScroll()
	m.copyPanes = map[string]*copyState{}
	m.attachStates = map[string]*sourceAttachState{}
	m.saveTickArmed = false
	m.pendingClear()
}

// pendingClear drops transient per-pane pending flags after a host restart.
func (m *model) pendingClear() {
	for _, ws := range m.spaces {
		for _, t := range ws.tabs {
			for _, p := range t.panes {
				p.pending = ""
			}
		}
	}
	for _, f := range m.floatings {
		f.pane.pending = ""
	}
}

func (m *model) Update(msg app.Msg) app.Cmd {
	var cmd app.Cmd
	switch v := msg.(type) {
	case app.HelloMsg:
		hello := v.Hello
		m.viewID = hello.GetViewId()
		if cols, rows := int(hello.GetCols()), int(hello.GetRows()); cols > 0 && rows > 0 {
			m.cols, m.rows = cols, rows
		}
	case app.SourcesMsg:
		cmd = m.onSources(v.Items)
		if extra := m.resolveAttachTarget(); extra != nil {
			cmd = chain(cmd, extra)
		}
	case app.TickMsg:
		cmd = chain(m.applySearchScan(), m.applyCopyEdgeAutoScroll(), m.applyWorkbenchSaveTick(), m.applyStickyModeTimeout())
	case app.ResizeMsg:
		m.cols, m.rows = v.Cols, v.Rows
		m.clampFloatings()
	case app.KeyMsg:
		m.currentKeyEventID = v.Key.GetId()
		cmd = m.onKey(v.Key.GetKey(), v.Key.GetChar())
		m.currentKeyEventID = ""
	case app.PasteMsg:
		text := ""
		if v.Paste != nil {
			text = v.Paste.GetText()
		}
		if text != "" {
			switch {
			case m.overlay == overlayPrompt && m.promptKind == "terminal.create":
				cmd = m.insertCreatePromptText(text)
			case m.overlay == overlayPrompt:
				m.insertPromptText(text)
				m.promptSel = 0
			case m.overlay == overlayPicker && m.pickerEndpointsOpen:
				m.pickerEndpointQuery += strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
				m.pickerEndpointSel = 0
			case m.overlay == overlayPicker && m.pickerTagsOpen:
				m.pickerTagQuery += strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
				m.pickerTagSel = 0
			case m.overlay == overlayPicker:
				m.pickerQuery += strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
				m.picker = 0
			case m.overlay == overlayTerminalPool:
				m.poolQuery += strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
				m.poolSel = 0
			case m.overlay == overlayClipboard:
				m.clipQuery += strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
				m.clipSel = 0
			case m.overlay == overlayWorkbenchTree:
				m.treeQuery += strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
				m.treeSel = 0
			case m.overlay == "" && m.mode == modeLive && m.copyActive():
				if p := m.focusContentPane(); p != nil {
					if st := m.copyFor(p); st != nil && st.searching {
						clean := strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
						if clean != "" {
							runes := []rune(st.query)
							col := clampInt(st.searchCol, 0, len(runes))
							ins := []rune(clean)
							next := make([]rune, 0, len(runes)+len(ins))
							next = append(next, runes[:col]...)
							next = append(next, ins...)
							next = append(next, runes[col:]...)
							st.query = string(next)
							st.searchCol = col + len(ins)
							st.searchErr = ""
							st.searchDirty = true
							cmd = app.Tick(copySearchDebounce)
						}
					}
				}
			default:
				if p := m.focusContentPane(); p != nil && p.sourceID == "" {
					p.lines = append(p.lines, "> "+text)
				}
			}
		}
	case app.MouseMsg:
		cmd = m.onMouse(v.Mouse)
	case app.WheelMsg:
		cmd = m.onWheel(v.Wheel)
	case app.NoticeMsg:
		// Endpoint connectivity notices are already reflected by the picker's
		// endpoint tabs (health glyph), exactly like main. Keeping them as a
		// persistent toast only duplicates that state and covers the footer,
		// so they are suppressed here. Protocol/crash warnings still show.
		if !isEndpointHealthNotice(v.Message) {
			m.notice(v.Level + ": " + v.Message)
		}
	case app.ResponseMsg:
		// Responses matched by an emit command arrive as opMsg instead.
	case opMsg:
		cmd = m.onOp(v)
	case app.ViewRejectedMsg:
		m.notice("view rejected: " + v.Reason)
	case app.ErrorMsg:
		m.notice("transport: " + v.Err.Error())
	}
	want := m.claim()
	if !keysEqual(want, m.sentKeys) {
		m.sentKeys = want
		cmd = chain(cmd, app.SetKeys(want))
	}
	// A structural edit marks the workbench dirty; schedule the debounced save
	// here so every mutation path persists without threading a command back.
	return chain(cmd, m.scheduleWorkbenchSave())
}

func keysEqual(a, b sdk.Keys) bool {
	if a.All != b.All || len(a.Claim) != len(b.Claim) {
		return false
	}
	for i := range a.Claim {
		if a.Claim[i] != b.Claim[i] {
			return false
		}
	}
	return true
}

// isEndpointHealthNotice reports whether a host notice is an endpoint
// connectivity/route status update. main surfaces that only through the
// picker's endpoint tabs, never as a persistent toast over the footer.
func isEndpointHealthNotice(message string) bool {
	message = strings.ToLower(message)
	return strings.HasPrefix(message, "endpoint ") && (strings.Contains(message, " offline") ||
		strings.Contains(message, " connected") ||
		strings.Contains(message, "route") ||
		strings.Contains(message, "unreachable") ||
		strings.Contains(message, "reconnect"))
}

func chain(cmds ...app.Cmd) app.Cmd {
	var alive []app.Cmd
	for _, cmd := range cmds {
		if cmd != nil {
			alive = append(alive, cmd)
		}
	}
	switch len(alive) {
	case 0:
		return nil
	case 1:
		return alive[0]
	default:
		return app.Batch(alive...)
	}
}

func (m *model) onSources(items []*pb.Source) app.Cmd {
	if m.demo {
		return nil
	}
	m.sources = nil
	for _, src := range items {
		if src.GetId() != "" {
			m.sources = append(m.sources, src)
		}
	}
	m.terminalCount = len(m.terminals())
	present := map[string]bool{}
	for _, src := range m.terminals() {
		present[src.GetId()] = true
	}
	// A source that is absent from THIS snapshot may only be temporarily
	// offline (endpoint reconnect, a filtered list): keep the pane's binding,
	// title and scrollback and flag it offline. Only an explicit
	// terminal.remove (onOp "remove") actually unbinds panes. Persisting an
	// empty sourceID here would permanently lose the binding on restart.
	markPane := func(p *pane) {
		if p == nil || p.sourceID == "" {
			return
		}
		p.offline = !present[p.sourceID]
	}
	for _, ws := range m.spaces {
		for _, t := range ws.tabs {
			for _, p := range t.panes {
				markPane(p)
			}
		}
	}
	for _, f := range m.floatings {
		markPane(f.pane)
	}
	// A restored workbench can name a terminal this client never attached
	// (fresh process, or another client held the lease at save time). Attach
	// once automatically as a follower; reconcileSources is idempotent and
	// retries a bounded number of failures on later sources updates.
	// The first sources snapshot can legitimately be empty (the daemon list
	// is still warming up) while the restored workbench already has panes.
	// Auto-opening the picker on that transient state put a modal in front of
	// the user on every start, so the picker only opens when asked for: the
	// empty-pane CTA and the header "+" are the discovery paths.
	m.sourcesReady = true
	m.pickerTab = clampInt(m.pickerTab, 0, maxInt(0, len(m.pickerTabs())-1))
	m.picker = clampInt(m.picker, 0, maxInt(0, len(m.pickerRows())-1))
	m.refreshAutoFitFloatings()
	return m.reconcileSources()
}

// reconcileSources attaches any pane that has a source binding but no live
// attachment yet (fit=false, i.e. follow the existing PTY size). It is called
// after every sources snapshot and after a restored workbench is applied, so
// the order of SourcesMsg and workbench.get does not matter. It is idempotent:
// one request per source, and a failed request is retried on a later pass up
// to maxAttachAttempts.
func (m *model) reconcileSources() app.Cmd {
	if m.demo || m.client == nil {
		return nil
	}
	if m.attachStates == nil {
		m.attachStates = map[string]*sourceAttachState{}
	}
	var cmds []app.Cmd
	seen := map[string]bool{}
	reconcile := func(p *pane) {
		if p == nil || p.sourceID == "" || p.offline || p.pending != "" || seen[p.sourceID] {
			return
		}
		seen[p.sourceID] = true
		src := m.sourceByID(p.sourceID)
		if src == nil {
			return
		}
		state := m.attachStates[p.sourceID]
		if state == nil {
			state = &sourceAttachState{status: sourceAttachIdle}
			m.attachStates[p.sourceID] = state
		}
		if src.GetAttached() {
			state.status = sourceAttachAttached
			return
		}
		if state.status == sourceAttachAttached {
			// The host reports the source detached (restart/lease change): the
			// stale local "attached" marker must not suppress a real re-attach.
			state.status = sourceAttachIdle
			state.attempts = 0
		}
		switch state.status {
		case sourceAttachRequested, sourceAttachAttached:
			return
		case sourceAttachFailed:
			if state.attempts >= maxAttachAttempts {
				return
			}
		}
		state.status = sourceAttachRequested
		state.attempts++
		follow := false
		cmds = append(cmds, m.emit("terminal.attach", &pb.MethodParams{
			Endpoint: endpointOf(src), Id: src.GetTerminalId(), Fit: &follow,
		}, opMsg{op: "bind", ref: p.id, source: p.sourceID, reqEndpoint: endpointOf(src), reqID: src.GetTerminalId()}))
	}
	for _, ws := range m.spaces {
		for _, t := range ws.tabs {
			for _, p := range t.panes {
				reconcile(p)
			}
		}
	}
	for _, f := range m.floatings {
		reconcile(f.pane)
	}
	return chain(cmds...)
}

// markSourceAttached records that a source is now attached (bind/owner
// success), so reconciling does not ask again.
func (m *model) markSourceAttached(sourceID string) {
	if sourceID == "" {
		return
	}
	if m.attachStates == nil {
		m.attachStates = map[string]*sourceAttachState{}
	}
	state := m.attachStates[sourceID]
	if state == nil {
		state = &sourceAttachState{}
		m.attachStates[sourceID] = state
	}
	state.status = sourceAttachAttached
}

// markSourceAttachFailed records a failed attach so a later reconcile pass may
// retry it.
func (m *model) markSourceAttachFailed(sourceID string) {
	if sourceID == "" {
		return
	}
	if m.attachStates == nil {
		m.attachStates = map[string]*sourceAttachState{}
	}
	state := m.attachStates[sourceID]
	if state == nil {
		state = &sourceAttachState{}
		m.attachStates[sourceID] = state
	}
	state.status = sourceAttachFailed
}

// dropSourceState forgets the reconcile state of a source that was explicitly
// removed.
func (m *model) dropSourceState(sourceID string) {
	if sourceID == "" {
		return
	}
	delete(m.attachStates, sourceID)
}

// unbindSource drops every pane binding to an explicitly removed source:
// owner designation, copy session, host scrollback view and the pane content.
func (m *model) unbindSource(sourceID string) app.Cmd {
	if sourceID == "" {
		return nil
	}
	m.dropSourceState(sourceID)
	var cmds []app.Cmd
	drop := func(p *pane) {
		if p == nil || p.sourceID != sourceID {
			return
		}
		m.forgetOwner(p)
		delete(m.copyPanes, p.id)
		if m.zoomPane == p.id {
			m.zoomPane = ""
		}
		if src := m.sourceByID(sourceID); src != nil && src.GetTerminalId() != "" {
			cmds = append(cmds, m.emit("terminal.scrollEnd", &pb.MethodParams{
				Endpoint: endpointOf(src), Id: src.GetTerminalId(), View: p.id,
			}, opMsg{op: "scrollEnd"}))
		}
		p.sourceID = ""
		p.offline = false
		p.lines = nil
		p.scroll = 0
	}
	for _, ws := range m.spaces {
		for _, t := range ws.tabs {
			for _, p := range t.panes {
				drop(p)
			}
		}
	}
	for _, f := range m.floatings {
		drop(f.pane)
	}
	m.markWorkbenchDirty()
	return chain(cmds...)
}

func (m *model) quitCmd() app.Cmd {
	quit := m.emit("system.quit", &pb.MethodParams{}, opMsg{op: "quit"})
	return func() app.Msg {
		// Flush a dirty workbench synchronously before asking the host to quit,
		// so an edit made inside the debounce window is never lost.
		m.flushWorkbenchSync()
		if quit == nil {
			return nil
		}
		return quit()
	}
}
