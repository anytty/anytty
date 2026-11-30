package main

import (
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk/app"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// setAttachTarget 记录启动时要自动附着的终端（<endpoint>:<terminal> 或裸 terminal id）。
func (m *model) setAttachTarget(target string) {
	m.attachTargetRef = strings.TrimSpace(target)
}

// resolveAttachTarget 在 sources 到达后把启动目标解析成 picker 行并 attach。
// 目标尚未出现在 sources 里时保留 pending，等下一次刷新再试。
func (m *model) resolveAttachTarget() app.Cmd {
	target := strings.TrimSpace(m.attachTargetRef)
	if target == "" || m.demo {
		return nil
	}
	endpoint, terminal := "", target
	if head, tail, ok := strings.Cut(target, ":"); ok && head != "" && tail != "" {
		endpoint, terminal = head, tail
	}
	tabs := m.pickerTabs()
	tabIndex := -1
	for index, tab := range tabs {
		if endpoint == "" {
			break
		}
		if strings.EqualFold(tab.name, endpoint) || strings.EqualFold(tab.label, endpoint) {
			tabIndex = index
			break
		}
	}
	if tabIndex < 0 {
		return nil
	}
	m.pickerTab = tabIndex
	rows := m.pickerRows()
	for index, row := range rows {
		if row.source == nil {
			continue
		}
		if row.source.GetTerminalId() != terminal && row.source.GetId() != terminal {
			continue
		}
		m.attachTargetRef = ""
		return m.attach(index, false)
	}
	return nil
}

func (m *model) attachTarget() *pane {
	// An active floating window owns the picker target regardless of the scene
	// that opened it: the global Ctrl-F picker and the float-scene F picker must
	// both attach into the window the user is looking at, not the tiled pane
	// behind it.
	if f := m.activeFloating(); f != nil && !f.collapsed {
		return f.pane
	}
	return m.focusPane()
}

func (m *model) attach(index int, split bool) app.Cmd {
	rows := m.pickerRows()
	if index >= 0 && index < len(rows) && rows[index].source != nil {
		src := rows[index].source
		p := m.attachTarget()
		if p == nil {
			return nil
		}
		if split {
			p = m.splitLeafFor("row", p)
			if p == nil {
				return nil
			}
		}
		fit := true
		params := &pb.MethodParams{
			Endpoint: endpointOf(src), Id: src.GetTerminalId(), Fit: &fit,
		}
		m.addOwnerEpoch(p, src, &fit, params)
		cmd := m.bindPending(p.id, src.GetId(), params)
		m.overlay = ""
		m.notice("attach requested \u00b7 " + src.GetTerminalId())
		return cmd
	}
	p := m.attachTarget()
	if p == nil {
		return nil
	}
	// main opens a terminal.create form for the + New terminal row; creation
	// happens only after the form is submitted.
	m.overlay = overlayPrompt
	m.promptKind = "terminal.create"
	m.promptRef = p.id
	m.promptPublicTagList = true
	endpoint := m.pickerTabName()
	m.promptEndpoint = ""
	// Keep the same field order and endpoint-aware routing as main's form:
	// name, command, server, workdir, tags.
	m.promptFields = []string{"", "", m.createEndpointPromptValue(endpoint), "", ""}
	// Defaults are loaded from the owning endpoint. Keep the command field
	// empty until that response arrives so a local shell never leaks into a
	// remote create form.
	m.promptDefaults = createDefaults{}
	if m.createDrafts == nil {
		m.createDrafts = map[string]createDraft{}
	}
	if draft, ok := m.createDrafts[endpoint]; ok {
		m.promptFields[1] = draft.command
		m.promptFields[3] = draft.cwd
	}
	m.promptCursors = make([]int, len(m.promptFields))
	for i := range m.promptFields {
		m.promptCursors[i] = len([]rune(m.promptFields[i]))
	}
	m.promptField = 0
	m.promptError = ""
	m.clearPromptSuggestions()
	return m.requestCreateDefaults(endpoint)
}

func (m *model) bindPending(paneID, sourceID string, params *pb.MethodParams) app.Cmd {
	method := "terminal.attach"
	if sourceID == "" {
		method = "terminal.create"
	}
	if p := m.paneByID(paneID); p != nil {
		p.pending = "bind"
		if params != nil && fitRequested(params) && sourceID != "" {
			fit := fitRequested(params)
			m.addOwnerEpoch(p, m.sourceByID(sourceID), &fit, params)
		}
	}
	return m.emit(method, params, opMsg{
		op: "bind", ref: paneID, source: sourceID,
		reqEndpoint: params.GetEndpoint(), reqID: params.GetId(),
	})
}

// addOwnerEpoch carries the source snapshot's owner epoch on a fit attach.
// The host and remote endpoint use it as a compare-and-swap fence, preventing
// a stale client from silently stealing a resize lease.
func (m *model) addOwnerEpoch(_ *pane, src *pb.Source, fit *bool, params *pb.MethodParams) {
	if params == nil || fit == nil || !*fit || src == nil || src.GetAttached() == false {
		return
	}
	if owner := strings.TrimSpace(src.GetResizeOwner()); owner != "" && owner != m.viewID {
		if epoch := src.GetOwnerEpoch(); epoch > 0 {
			params.ExpectedOwnerEpoch = &epoch
		}
	}
}

func fitRequested(params *pb.MethodParams) bool {
	return params == nil || params.Fit == nil || params.GetFit()
}

func (m *model) bindPane(paneID, sourceID string) {
	p := m.paneByID(paneID)
	if p == nil {
		return
	}
	if p.sourceID != "" && p.sourceID != sourceID {
		// Rebinding a pane to a different source releases any ownership it held.
		m.forgetOwner(p)
	}
	p.sourceID = sourceID
	p.detachedSourceID = ""
	p.pending = ""
	p.offline = false
	p.scroll = 0
	// A freshly bound pane owns its source until the user designates another
	// (the legacy single-pane default). This is why the demo and single-pane
	// cases keep working without an explicit take-owner.
	if sourceID != "" {
		if m.ownerPaneBySource == nil {
			m.ownerPaneBySource = map[string]string{}
		}
		if m.ownerPaneBySource[sourceID] == "" {
			m.ownerPaneBySource[sourceID] = p.id
		}
	}
	m.mode = modeLive
	m.markWorkbenchDirty()
	for _, f := range m.floatings {
		if f.pane == p {
			f.collapsed = false
			m.raiseFloating(f)
			m.activeFloat = f.id
			m.mode = modeLive
			return
		}
	}
}
