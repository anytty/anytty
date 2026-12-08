package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk/app"
	apipb "github.com/anytty/anytty/proto/access/apipb"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
	gproto "google.golang.org/protobuf/proto"
)

// ------------------------------------------------------------------- wire

// opMsg is the result of one terminal.*/system.quit method call.
type opMsg struct {
	op       string
	ref      string
	source   string
	ok       bool
	err      string
	endpoint string
	id       string
	delta    int
	// rows/offset carry terminal.scroll and history.window responses: the
	// window the host actually shows and its clamped offset.
	rows                 []string
	offset               int
	found, wrapped       bool
	matchStart, matchEnd int
	// exit closes the copy session after a successful copy (Enter).
	exit bool
	// seq is the copy search generation: a window response older than the
	// newest request is dropped.
	seq uint64
	// reqEndpoint/reqID remember the request's target so a failed attach can
	// be retried with fit=false (the follow mode) on an owner conflict.
	reqEndpoint  string
	reqID        string
	accessResult []byte
	promptField  int
	promptValue  string
	promptCursor int
	promptFocus  bool
}

func (m *model) emit(method string, params *pb.MethodParams, base opMsg) app.Cmd {
	client := m.client
	if client == nil {
		return nil
	}
	return func() app.Msg {
		responses := make(chan *pb.Response, 1)
		if _, err := client.Emit(method, params, func(resp *pb.Response) { responses <- resp }); err != nil {
			base.err = err.Error()
			return base
		}
		resp := <-responses
		base.ok = resp.GetOk()
		base.err = resp.GetError()
		if endpoint := resp.GetData().GetEndpoint(); endpoint != "" {
			base.endpoint = endpoint
		}
		base.id = resp.GetData().GetId()
		base.accessResult = append([]byte(nil), resp.GetData().GetAccessResult()...)
		base.rows = resp.GetData().GetRows()
		base.offset = int(resp.GetData().GetOffset())
		base.found, base.wrapped = resp.GetData().GetFound(), resp.GetData().GetWrapped()
		base.matchStart, base.matchEnd = int(resp.GetData().GetMatchStart()), int(resp.GetData().GetMatchEnd())
		return base
	}
}

func (m *model) onCreateDefaults(v opMsg) {
	endpoint := strings.TrimSpace(v.endpoint)
	defaults := createDefaults{loaded: true, err: v.err}
	if v.ok && len(v.accessResult) > 0 {
		var envelope apipb.ResultEnvelope
		if err := gproto.Unmarshal(v.accessResult, &envelope); err != nil {
			defaults.err = "invalid terminal defaults response"
		} else if apiErr := envelope.GetError(); apiErr != nil {
			defaults.err = apiErr.GetMessage()
		} else if result := envelope.GetTerminalDefaults(); result != nil && result.GetDefaults() != nil {
			defaults.command = append([]string(nil), result.GetDefaults().GetDefaultCommand()...)
			defaults.cwd = strings.TrimSpace(result.GetDefaults().GetDefaultCwd())
		} else {
			defaults.err = "terminal defaults unavailable"
		}
	}
	if endpoint == "" {
		return
	}
	if m.createDefaults == nil {
		m.createDefaults = map[string]createDefaults{}
	}
	m.createDefaults[endpoint] = defaults
	if m.overlay == overlayPrompt && m.promptKind == "terminal.create" && m.promptEndpoint == endpoint {
		m.applyCreateDefaults(endpoint, defaults)
	}
}

func (m *model) onPromptPath(v opMsg) {
	if m.overlay != overlayPrompt || m.promptKind != "terminal.create" ||
		m.promptField != v.promptField || m.promptField != 3 ||
		m.promptEndpoint != v.endpoint || len(m.promptFields) <= 3 || len(m.promptCursors) <= 3 {
		return
	}
	value := m.promptFields[3]
	cursor := clampInt(m.promptCursors[3], 0, len([]rune(value)))
	if value != v.promptValue || cursor != v.promptCursor {
		return
	}
	title := "path"
	var items []string
	empty := ""
	if v.ok && len(v.accessResult) > 0 {
		var envelope apipb.ResultEnvelope
		if err := gproto.Unmarshal(v.accessResult, &envelope); err != nil {
			empty = "(invalid path response)"
		} else if apiErr := envelope.GetError(); apiErr != nil {
			empty = "(" + apiErr.GetMessage() + ")"
		} else if result := envelope.GetPathListDirectories(); result != nil {
			if result.GetBasePath() != "" {
				title = "path: " + result.GetBasePath()
			}
			for _, entry := range result.GetEntries() {
				if entry.GetPath() != "" {
					items = append(items, entry.GetPath())
				}
			}
			if len(items) == 0 {
				empty = "(no matching directories)"
			}
		} else {
			empty = "(path completion unavailable)"
		}
	} else if v.err != "" {
		empty = "(" + v.err + ")"
	}
	m.setPromptSuggestions(3, title, items, empty, v.promptFocus)
}

func (m *model) onOp(v opMsg) app.Cmd {
	switch v.op {
	case "defaults":
		m.onCreateDefaults(v)
	case "path":
		m.onPromptPath(v)
	case "bind":
		if !v.ok {
			// Owner conflict on attach: retry as a follower (fit=false) so the
			// pane still mirrors the terminal, like the old take_owner path.
			if v.source != "" && isOwnerConflict(v.err) {
				m.notice("following " + shortSourceID(v.source) + " (owner held)")
				follow := false
				return m.emit("terminal.attach", &pb.MethodParams{
					Endpoint: v.reqEndpoint, Id: v.reqID, Fit: &follow,
				}, opMsg{op: "bind", ref: v.ref, source: v.source})
			}
			m.notice("bind failed: " + v.err)
			if p := m.paneByID(v.ref); p != nil {
				p.pending = ""
			}
			m.markSourceAttachFailed(v.source)
			return nil
		}
		sourceID := v.source
		if sourceID == "" {
			endpoint := v.endpoint
			if endpoint == "" {
				endpoint = "local"
			}
			sourceID = "terminal:" + endpoint + ":" + v.id
		}
		m.markSourceAttached(sourceID)
		m.bindPane(v.ref, sourceID)
		if v.source != "" {
			m.notice("bound " + shortSourceID(sourceID))
		} else {
			m.notice("bound " + v.id)
		}
	case "restart":
		if p := m.paneByID(v.ref); p != nil {
			p.pending = ""
		}
		if !v.ok {
			m.notice("restart failed: " + v.err)
		}
	case "rename":
		if !v.ok {
			m.notice("rename failed: " + v.err)
		} else {
			m.notice("terminal renamed")
		}
	case "detach":
		if !v.ok {
			m.notice("detach failed: " + v.err)
		} else if p := m.paneByID(v.ref); p != nil {
			m.forgetOwner(p)
			p.detachedSourceID = p.sourceID
			p.sourceID = ""
			p.offline = false
			p.lines = nil
			m.notice("detached; terminal kept alive")
		}
	case "reconnect":
		if !v.ok {
			m.notice("reconnect failed: " + v.err)
		} else if p := m.paneByID(v.ref); p != nil {
			if p.sourceID == "" {
				p.sourceID = p.detachedSourceID
			}
			p.detachedSourceID = ""
			p.offline = false
			m.notice("reconnected")
			// A reconnected pane owns its source again until another pane is
			// designated (legacy first-bind default).
			if p.sourceID != "" && m.ownerPaneBySource[p.sourceID] == "" {
				m.ownerPaneBySource[p.sourceID] = p.id
			}
		}
	case "owner":
		p := m.paneByID(v.ref)
		if p != nil {
			p.pending = ""
		}
		if !v.ok {
			// The designation was NOT written before the request, so a failure
			// leaves the previous owner in place.
			m.notice("owner conflict: " + v.err)
			return nil
		}
		if p != nil {
			sourceID := v.source
			if sourceID == "" {
				sourceID = p.sourceID
			}
			if sourceID != "" && p.sourceID == sourceID {
				if m.ownerPaneBySource == nil {
					m.ownerPaneBySource = map[string]string{}
				}
				m.ownerPaneBySource[sourceID] = p.id
				m.markSourceAttached(sourceID)
			}
		}
	case "kill":
		if !v.ok {
			m.notice("kill failed: " + v.err)
		}
	case "remove":
		if !v.ok {
			m.notice("remove failed: " + v.err)
			return nil
		}
		return m.unbindSource(v.source)
	case "scroll":
		if !v.ok {
			m.notice("scroll failed: " + v.err)
			return nil
		}
		if p := m.paneByID(v.ref); p != nil {
			st := m.copyFor(p)
			if st == nil {
				return nil
			}
			// Drop a late response from an older direction: a persistent
			// provider can complete the previous request after the user has
			// already reversed the wheel, and applying it would put the
			// viewport back where it was (visible up/down oscillation).
			if v.seq != 0 && v.seq != st.scrollSeq {
				return nil
			}
			return m.applyCopyScroll(p, st, v.rows, v.offset, v.delta)
		}
	case "search":
		if p := m.paneByID(v.ref); p != nil {
			if st := m.copyFor(p); st != nil {
				m.applyTerminalSearch(st, v)
			}
		}
	case "resetCopy":
		if p := m.paneByID(v.ref); p != nil {
			if st := m.copyFor(p); st != nil && v.seq == st.searchSeq {
				if !v.ok {
					m.notice("copy reset: " + v.err)
					return nil
				}
				return m.fetchCopyWindow(p, st)
			}
		}
	case "window":
		if !v.ok {
			return nil
		}
		if p := m.paneByID(v.ref); p != nil {
			st := m.copyFor(p)
			if st == nil {
				return nil
			}
			return m.applyCopyWindow(p, st, v.rows, v.offset, v.seq)
		}
	case "copy":
		if !v.ok {
			m.notice("copy failed: " + v.err)
			return nil
		}
		if p := m.paneByID(v.ref); p != nil && m.copyFor(p) != nil {
			if v.exit {
				m.notice("copied selection")
				return m.endCopy(p)
			}
			m.notice("copied selection")
		}
	case "clipboard.list":
		if !v.ok {
			m.notice("clipboard history: " + v.err)
			return nil
		}
		m.clipboard = nil
		m.clipboardIDs = nil
		for _, row := range v.rows {
			var entry struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			}
			if json.Unmarshal([]byte(row), &entry) == nil && entry.ID != "" {
				m.clipboardIDs = append(m.clipboardIDs, entry.ID)
				m.clipboard = append(m.clipboard, entry.Text)
			}
		}
		m.mergeCustomClipboard()
	case "clipboard.load":
		m.onCustomClipboardLoad(v)
	case "clipboard.delete":
		if !v.ok {
			m.notice("clipboard delete: " + v.err)
		} else {
			m.notice("deleted clipboard entry")
		}
	case "clipboard.latest":
		// Legacy copy-scene p: paste the newest history entry, if any.
		if !v.ok {
			m.notice("paste: " + v.err)
			return nil
		}
		var newest string
		for _, row := range v.rows {
			var entry struct {
				ID string `json:"id"`
			}
			if json.Unmarshal([]byte(row), &entry) == nil && entry.ID != "" {
				newest = entry.ID
				break
			}
		}
		if newest == "" {
			m.notice("clipboard history is empty")
			return nil
		}
		p := m.paneByID(v.ref)
		if p == nil || p.sourceID == "" {
			return nil
		}
		params := m.clipboardPasteParams(p)
		params.ClipboardId = newest
		return m.emit("clipboard.paste", params, opMsg{op: "paste"})
	case "paste":
		if !v.ok {
			m.notice("paste failed: " + v.err)
		} else {
			m.notice("pasted clipboard")
		}
	case "endpoint.list":
		// Legacy SYSTEM connections overlay: parse the registered endpoint
		// table into connectionRow entries. A failed list closes the overlay
		// and surfaces the error, since there is nothing to act on.
		if !v.ok {
			m.notice("connections: " + v.err)
			if m.overlay == overlayConnections {
				m.overlay = ""
			}
			return nil
		}
		m.storeConnections(v.rows)
		m.notice(fmt.Sprintf("connections: %d registered", len(m.connections)))
	case "connections.list":
		if !v.ok {
			// A failed list has nothing to show: close the overlay and toast.
			m.notice("connections: " + v.err)
			if m.overlay == overlayConnections {
				m.overlay = ""
			}
			return nil
		}
		m.storeConnections(v.rows)
	case "connections.test":
		if !v.ok {
			m.notice("test " + v.endpoint + ": " + v.err)
		} else {
			m.notice("test " + v.endpoint + ": ok")
		}
		// Re-list so the health column reflects the test result.
		return m.emit("endpoint.list", nil, opMsg{op: "connections.list"})
	case "connections.reconnect":
		if !v.ok {
			m.notice("reconnect " + v.endpoint + ": " + v.err)
		} else {
			m.notice("reconnect " + v.endpoint + ": ok")
		}
		// Re-list so the health column reflects the fresh dial.
		return m.emit("endpoint.list", nil, opMsg{op: "connections.list"})
	case "connections.pair":
		if !v.ok {
			m.notice("pair " + v.endpoint + ": " + v.err)
		} else {
			m.notice("pair " + v.endpoint + ": ok")
		}
		return m.emit("endpoint.list", nil, opMsg{op: "connections.list"})
	case "connections.sync":
		if !v.ok {
			m.notice("endpoint sync: " + v.err)
		} else {
			m.notice("endpoints synced")
		}
		return m.emit("endpoint.list", nil, opMsg{op: "connections.list"})
	case "workbench.get":
		return m.onWorkbenchGet(v)
	case "workbench.set":
		return m.onWorkbenchSet(v)
	case "quit":
		if !v.ok {
			m.notice("quit rejected: " + v.err)
			return nil
		}
		return app.Quit()
	}
	return nil
}

// isOwnerConflict reports whether an attach error is the resize-owner CAS
// conflict (the retry-as-follower trigger).
func isOwnerConflict(errText string) bool {
	return strings.Contains(strings.ToLower(errText), "owner")
}

func endpointOf(src *pb.Source) string {
	if src == nil {
		return "local"
	}
	if endpoint := strings.TrimSpace(src.GetEndpoint()); endpoint != "" {
		return endpoint
	}
	return "local"
}

func terminalIDOf(src *pb.Source, sourceID string) string {
	if src != nil && strings.TrimSpace(src.GetTerminalId()) != "" {
		return src.GetTerminalId()
	}
	parts := strings.SplitN(sourceID, ":", 3)
	if len(parts) == 3 {
		return parts[2]
	}
	return sourceID
}

func shortSourceID(sourceID string) string {
	parts := strings.SplitN(sourceID, ":", 3)
	if len(parts) == 3 {
		return parts[2]
	}
	return sourceID
}

func atoiNode(node, prefix string) int {
	value := strings.TrimPrefix(node, prefix)
	if value == node || value == "" {
		return -1
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return n
}
