package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/anytty/anytty/clients/tui/sdk/app"
	apipb "github.com/anytty/anytty/proto/access/apipb"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
	gproto "google.golang.org/protobuf/proto"
)

func (m *model) handleCreatePromptKey(key, char string) app.Cmd {
	m.ensurePromptCursors()
	if len(m.promptFields) == 0 {
		return nil
	}
	field := clampInt(m.promptField, 0, len(m.promptFields)-1)
	m.promptField = field
	if m.promptSuggestionFocused {
		return m.handleCreateSuggestionKey(key, char)
	}
	value := []rune(m.promptFields[field])
	cursor := clampInt(m.promptCursors[field], 0, len(value))
	if key != "enter" {
		m.promptError = ""
	}
	switch key {
	case "esc":
		m.overlay = ""
		m.promptKind = "command"
		m.promptPublicTagList = false
		m.promptError = ""
	case "up", "shift-tab":
		m.clearPromptSuggestions()
		m.promptField = clampInt(m.promptField-1, 0, len(m.promptFields)-1)
		return m.refreshCreateSuggestions(false)
	case "down", "tab":
		if key == "tab" && len(m.promptSuggestions) > 0 && m.promptSuggestionField == field {
			m.promptSuggestionFocused = true
			return nil
		}
		if field == 2 && key == "tab" {
			if m.focusCreateSuggestions() {
				return nil
			}
		}
		// Workdir completion is endpoint-scoped and arrives asynchronously. The
		// old prompt keeps the field active while Tab starts that request; once
		// the result arrives, the candidate list receives focus instead of the
		// form silently moving to tags.
		if field == 3 && key == "tab" && strings.TrimSpace(promptPathPrefix(string(value), cursor)) != "" && m.promptEndpoint != "" && m.client != nil {
			return m.refreshCreateSuggestions(true)
		}
		m.clearPromptSuggestions()
		m.promptField = clampInt(m.promptField+1, 0, len(m.promptFields)-1)
		return m.refreshCreateSuggestions(false)
	case "left":
		m.promptCursors[field] = clampInt(cursor-1, 0, len(value))
		return m.refreshCreateSuggestions(false)
	case "right":
		m.promptCursors[field] = clampInt(cursor+1, 0, len(value))
		return m.refreshCreateSuggestions(false)
	case "home":
		m.promptCursors[field] = 0
		return m.refreshCreateSuggestions(false)
	case "end":
		m.promptCursors[field] = len(value)
		return m.refreshCreateSuggestions(false)
	case "enter":
		return m.submitCreatePrompt()
	case "backspace":
		m.clearPromptSuggestionFocus()
		if cursor > 0 {
			value = append(value[:cursor-1], value[cursor:]...)
			m.promptFields[field] = string(value)
			m.promptCursors[field] = cursor - 1
		}
		return m.refreshCreateSuggestions(false)
	case "delete":
		m.clearPromptSuggestionFocus()
		if cursor < len(value) {
			value = append(value[:cursor], value[cursor+1:]...)
			m.promptFields[field] = string(value)
		}
		return m.refreshCreateSuggestions(false)
	default:
		m.clearPromptSuggestionFocus()
		if char != "" && len([]rune(char)) > 0 && !strings.HasPrefix(key, "ctrl-") {
			insert := []rune(char)
			next := make([]rune, 0, len(value)+len(insert))
			next = append(next, value[:cursor]...)
			next = append(next, insert...)
			next = append(next, value[cursor:]...)
			value = next
			m.promptFields[field] = string(value)
			m.promptCursors[field] = cursor + len(insert)
		}
		return m.refreshCreateSuggestions(false)
	}
	return nil
}

func (m *model) clearPromptSuggestions() {
	m.promptSuggestions = nil
	m.promptSuggestionTitle = ""
	m.promptSuggestionEmpty = ""
	m.promptSuggestionSel = 0
	m.promptSuggestionOffset = 0
	m.promptSuggestionField = -1
	m.promptSuggestionValue = ""
	m.promptSuggestionCursor = 0
	m.promptSuggestionEndpoint = ""
	m.promptSuggestionFocusRequested = false
	m.promptSuggestionFocused = false
}

func (m *model) clearPromptSuggestionFocus() {
	m.promptSuggestionFocused = false
	m.promptSuggestionSel = 0
	m.promptSuggestionOffset = 0
}

func (m *model) insertCreatePromptText(text string) app.Cmd {
	if text == "" || len(m.promptFields) == 0 {
		return nil
	}
	m.ensurePromptCursors()
	field := clampInt(m.promptField, 0, len(m.promptFields)-1)
	m.promptField = field
	m.clearPromptSuggestionFocus()
	value := []rune(m.promptFields[field])
	cursor := clampInt(m.promptCursors[field], 0, len(value))
	insert := []rune(text)
	updated := make([]rune, 0, len(value)+len(insert))
	updated = append(updated, value[:cursor]...)
	updated = append(updated, insert...)
	updated = append(updated, value[cursor:]...)
	m.promptFields[field] = string(updated)
	m.promptCursors[field] = cursor + len(insert)
	m.promptError = ""
	return m.refreshCreateSuggestions(false)
}

func (m *model) createEndpointPromptValue(endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	for _, tab := range m.pickerTabs() {
		if tab.name == endpoint {
			if tab.label != "" && tab.label != tab.name {
				return fmt.Sprintf("%s (%s)", tab.label, tab.name)
			}
			return tab.name
		}
	}
	return endpoint
}

func (m *model) createEndpointSuggestions(value string) []string {
	trimmed := strings.TrimSpace(value)
	// A recognized endpoint opens the complete dropdown with the current
	// endpoint first. Partial text filters the available endpoint labels.
	if endpoint, ok := m.normalizeCreateEndpoint(trimmed); ok {
		all := make([]string, 0, len(m.pickerTabs()))
		for _, tab := range m.pickerTabs() {
			all = append(all, m.createEndpointPromptValue(tab.name))
		}
		current := m.createEndpointPromptValue(endpoint)
		for index, option := range all {
			if strings.EqualFold(option, current) {
				all[0], all[index] = all[index], all[0]
				break
			}
		}
		return all
	}
	query := strings.ToLower(trimmed)
	var suggestions []string
	for _, tab := range m.pickerTabs() {
		option := m.createEndpointPromptValue(tab.name)
		if query == "" || strings.Contains(strings.ToLower(option), query) || strings.EqualFold(tab.name, strings.TrimSpace(value)) || strings.EqualFold(tab.label, strings.TrimSpace(value)) {
			suggestions = append(suggestions, option)
		}
	}
	return suggestions
}

func (m *model) setPromptSuggestions(field int, title string, suggestions []string, empty string, focus bool) {
	m.promptSuggestionField = field
	m.promptSuggestionTitle = title
	m.promptSuggestionEmpty = empty
	m.promptSuggestions = append([]string(nil), suggestions...)
	m.promptSuggestionSel = clampInt(m.promptSuggestionSel, 0, maxInt(0, len(suggestions)-1))
	m.promptSuggestionOffset = promptSuggestionOffsetForSelection(m.promptSuggestionOffset, m.promptSuggestionSel, len(suggestions))
	if focus && len(suggestions) > 0 {
		m.promptSuggestionFocused = true
	}
}

func promptSuggestionOffsetForSelection(offset, selected, count int) int {
	if count <= promptSuggestionVisibleRows {
		return 0
	}
	maxOffset := count - promptSuggestionVisibleRows
	if offset < 0 {
		offset = 0
	}
	if offset > maxOffset {
		offset = maxOffset
	}
	if selected < offset {
		return selected
	}
	if selected >= offset+promptSuggestionVisibleRows {
		return selected - promptSuggestionVisibleRows + 1
	}
	return offset
}

func promptPathParent(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	separator := "/"
	if strings.Contains(value, "\\") && !strings.Contains(value, "/") {
		separator = "\\"
	}
	trimmed := strings.TrimRight(value, "/\\")
	if trimmed == "" {
		return value
	}
	index := strings.LastIndex(trimmed, separator)
	if index < 0 {
		return ""
	}
	return trimmed[:index+1]
}

func promptPathPrefix(value string, cursor int) string {
	runes := []rune(value)
	cursor = clampInt(cursor, 0, len(runes))
	return string(runes[:cursor])
}

func (m *model) refreshCreateSuggestions(focus bool) app.Cmd {
	if m.overlay != overlayPrompt || m.promptKind != "terminal.create" || len(m.promptFields) < 5 {
		m.clearPromptSuggestions()
		return nil
	}
	field := clampInt(m.promptField, 0, len(m.promptFields)-1)
	m.promptField = field
	switch field {
	case 2:
		endpointCmd := m.setCreateEndpoint(m.promptFields[field])
		items := m.createEndpointSuggestions(m.promptFields[field])
		empty := ""
		if len(items) == 0 {
			if len(m.pickerTabs()) == 0 {
				empty = "(no available servers)"
			} else if strings.TrimSpace(m.promptFields[field]) != "" {
				empty = "(no matching servers)"
			}
		}
		m.setPromptSuggestions(field, "servers", items, empty, focus)
		return endpointCmd
	case 3:
		value := m.promptFields[field]
		cursor := clampInt(m.promptCursors[field], 0, len([]rune(value)))
		prefix := promptPathPrefix(value, cursor)
		if strings.TrimSpace(prefix) == "" || m.promptEndpoint == "" || m.client == nil {
			m.clearPromptSuggestions()
			return nil
		}
		m.clearPromptSuggestions()
		m.promptSuggestionField = field
		m.promptSuggestionValue = value
		m.promptSuggestionCursor = cursor
		m.promptSuggestionEndpoint = m.promptEndpoint
		m.promptSuggestionFocusRequested = focus
		command, err := gproto.Marshal(&apipb.CommandEnvelope{
			Command: &apipb.CommandEnvelope_PathListDirectories{PathListDirectories: &apipb.PathListDirectoriesCommand{
				Prefix: prefix,
				Limit:  100,
			}},
		})
		if err != nil {
			return nil
		}
		return m.emit("access.call", &pb.MethodParams{Endpoint: m.promptEndpoint, AccessCommand: command}, opMsg{
			op: "path", endpoint: m.promptEndpoint, promptField: field,
			promptValue: value, promptCursor: cursor, promptFocus: focus,
		})
	default:
		m.clearPromptSuggestions()
		return nil
	}
}

func (m *model) focusCreateSuggestions() bool {
	if m.promptField != 2 || len(m.promptFields) < 3 {
		return false
	}
	suggestions := m.createEndpointSuggestions(m.promptFields[2])
	if len(suggestions) == 0 {
		return false
	}
	m.setPromptSuggestions(2, "servers", suggestions, "", true)
	m.promptSuggestionSel = 0
	if current := strings.TrimSpace(m.promptFields[2]); current != "" {
		for index, suggestion := range suggestions {
			if strings.EqualFold(suggestion, current) {
				m.promptSuggestionSel = index
				break
			}
		}
	}
	m.promptSuggestionOffset = promptSuggestionOffsetForSelection(m.promptSuggestionOffset, m.promptSuggestionSel, len(suggestions))
	m.promptSuggestionFocused = true
	return true
}

func (m *model) handleCreateSuggestionKey(key, char string) app.Cmd {
	if len(m.promptSuggestions) == 0 {
		m.clearPromptSuggestions()
		return nil
	}
	switch key {
	case "esc":
		m.clearPromptSuggestionFocus()
		return nil
	case "up", "shift-tab":
		m.promptSuggestionSel = (m.promptSuggestionSel + len(m.promptSuggestions) - 1) % len(m.promptSuggestions)
		m.promptSuggestionOffset = promptSuggestionOffsetForSelection(m.promptSuggestionOffset, m.promptSuggestionSel, len(m.promptSuggestions))
		return nil
	case "down", "tab":
		m.promptSuggestionSel = (m.promptSuggestionSel + 1) % len(m.promptSuggestions)
		m.promptSuggestionOffset = promptSuggestionOffsetForSelection(m.promptSuggestionOffset, m.promptSuggestionSel, len(m.promptSuggestions))
		return nil
	case "enter":
		value := m.promptSuggestions[clampInt(m.promptSuggestionSel, 0, len(m.promptSuggestions)-1)]
		field := m.promptSuggestionField
		if field < 0 || field >= len(m.promptFields) {
			field = m.promptField
		}
		m.promptFields[field] = value
		m.ensurePromptCursors()
		m.promptCursors[field] = len([]rune(value))
		m.clearPromptSuggestions()
		if field == 2 {
			return app.Batch(m.setCreateEndpoint(value), m.refreshCreateSuggestions(false))
		}
		return m.refreshCreateSuggestions(false)
	case "right":
		field := m.promptSuggestionField
		if field < 0 || field >= len(m.promptFields) {
			return nil
		}
		value := m.promptSuggestions[clampInt(m.promptSuggestionSel, 0, len(m.promptSuggestions)-1)]
		m.promptFields[field] = value
		m.ensurePromptCursors()
		m.promptCursors[field] = len([]rune(value))
		m.clearPromptSuggestionFocus()
		return app.Batch(m.setCreateEndpointForPromptField(field, value), m.refreshCreateSuggestions(true))
	case "left":
		field := m.promptSuggestionField
		if field < 0 || field >= len(m.promptFields) {
			m.clearPromptSuggestions()
			return nil
		}
		m.promptFields[field] = promptPathParent(m.promptFields[field])
		m.ensurePromptCursors()
		m.promptCursors[field] = len([]rune(m.promptFields[field]))
		m.clearPromptSuggestionFocus()
		return app.Batch(m.setCreateEndpointForPromptField(field, m.promptFields[field]), m.refreshCreateSuggestions(true))
	default:
		// Editing starts from the current field value; a focused list only owns
		// navigation keys and must not swallow typed input.
		m.clearPromptSuggestions()
		return m.handleCreatePromptKey(key, char)
	}
}

func (m *model) setCreateEndpointForPromptField(field int, value string) app.Cmd {
	if field != 2 {
		return nil
	}
	return m.setCreateEndpoint(value)
}

func (m *model) submitCreatePrompt() app.Cmd {
	if m.promptRef == "" || len(m.promptFields) < 5 {
		m.overlay = ""
		return nil
	}
	name := strings.TrimSpace(m.promptFields[0])
	if name == "" {
		m.promptError = "name is required"
		return nil
	}
	endpoint := strings.TrimSpace(m.promptFields[2])
	if endpoint == "" {
		endpoint = m.promptEndpoint
	}
	if endpoint == "" {
		m.promptError = "server is required"
		return nil
	}
	if normalized, ok := m.normalizeCreateEndpoint(endpoint); ok {
		endpoint = normalized
	}
	defaults := m.defaultsForEndpoint(endpoint)
	previousEndpoint := m.promptEndpoint
	previousCwd := m.promptDefaults.cwd
	command, err := parsePromptCommand(m.promptFields[1])
	if err != nil {
		m.promptError = err.Error()
		return nil
	}
	if len(command) == 0 {
		if !defaults.loaded || defaults.err != "" || len(defaults.command) == 0 {
			m.promptError = defaults.err
			if m.promptError == "" {
				m.promptError = "endpoint defaults are not loaded"
			}
			return nil
		}
		command = append([]string(nil), defaults.command...)
	}
	cwd := strings.TrimSpace(m.promptFields[3])
	if cwd == "" || (endpoint != previousEndpoint && cwd == previousCwd) {
		cwd = defaults.cwd
	}
	params := &pb.MethodParams{
		Endpoint: endpoint,
		Title:    name,
		Argv:     command,
		Cwd:      cwd,
		Tags:     m.promptTagsValue(),
	}
	m.overlay = ""
	m.promptKind = "command"
	m.promptPublicTagList = false
	m.promptError = ""
	m.promptEndpoint = endpoint
	if m.createDrafts == nil {
		m.createDrafts = map[string]createDraft{}
	}
	m.createDrafts[endpoint] = createDraft{command: strings.TrimSpace(m.promptFields[1]), cwd: strings.TrimSpace(params.GetCwd())}
	m.notice("create requested")
	return m.bindPending(m.promptRef, "", params)
}

func (m *model) normalizeCreateEndpoint(value string) (string, bool) {
	value = strings.TrimSpace(value)
	for _, tab := range m.pickerTabs() {
		candidates := []string{tab.name, tab.label}
		if tab.label != "" && tab.label != tab.name {
			candidates = append(candidates, fmt.Sprintf("%s (%s)", tab.label, tab.name))
		}
		if open := strings.LastIndex(value, "("); open >= 0 && strings.HasSuffix(value, ")") {
			candidates = append(candidates, strings.TrimSpace(value[open+1:len(value)-1]))
		}
		for _, candidate := range candidates {
			if candidate != "" && strings.EqualFold(value, candidate) {
				return tab.name, true
			}
		}
	}
	return "", false
}

func createCommandDisplay(command []string) string {
	return strings.Join(command, " ")
}

func (m *model) defaultsForEndpoint(endpoint string) createDefaults {
	if m.createDefaults == nil {
		m.createDefaults = map[string]createDefaults{}
	}
	if defaults, ok := m.createDefaults[endpoint]; ok {
		return defaults
	}
	return createDefaults{}
}

func (m *model) applyCreateDefaults(endpoint string, defaults createDefaults) {
	if m.overlay != overlayPrompt || m.promptKind != "terminal.create" || m.promptEndpoint != endpoint {
		return
	}
	previousCwd := m.promptDefaults.cwd
	previousCommand := createCommandDisplay(m.promptDefaults.command)
	m.promptDefaults = defaults
	if len(m.promptFields) < 5 {
		return
	}
	// Empty command stays empty so the form keeps the endpoint default as a
	// placeholder. A user-entered command is never overwritten by a refresh.
	if strings.TrimSpace(m.promptFields[1]) == previousCommand {
		m.promptFields[1] = ""
		m.ensurePromptCursors()
	}
	// Workdir is an endpoint default value in main. Replace only the previous
	// automatic value; preserve a path the user typed.
	if strings.TrimSpace(m.promptFields[3]) == "" || strings.TrimSpace(m.promptFields[3]) == previousCwd {
		m.promptFields[3] = defaults.cwd
		m.ensurePromptCursors()
		m.promptCursors[3] = len([]rune(defaults.cwd))
	}
}

func (m *model) setCreateEndpoint(endpoint string) app.Cmd {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil
	}
	normalized, ok := m.normalizeCreateEndpoint(endpoint)
	if !ok {
		return nil
	}
	endpoint = normalized
	if len(m.promptFields) >= 3 && strings.EqualFold(strings.TrimSpace(m.promptFields[2]), endpoint) {
		m.promptFields[2] = m.createEndpointPromptValue(endpoint)
		m.ensurePromptCursors()
		m.promptCursors[2] = len([]rune(m.promptFields[2]))
	}
	if endpoint == m.promptEndpoint {
		return nil
	}
	m.promptEndpoint = endpoint
	defaults := m.defaultsForEndpoint(endpoint)
	m.applyCreateDefaults(endpoint, defaults)
	if defaults.loaded || m.client == nil {
		return nil
	}
	command, err := gproto.Marshal(&apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_TerminalDefaults{TerminalDefaults: &apipb.TerminalDefaultsCommand{}},
	})
	if err != nil {
		return nil
	}
	return m.emit("access.call", &pb.MethodParams{Endpoint: endpoint, AccessCommand: command}, opMsg{op: "defaults", endpoint: endpoint})
}

func (m *model) requestCreateDefaults(endpoint string) app.Cmd {
	if endpoint == "" {
		return nil
	}
	// setCreateEndpoint also handles cached defaults and deduplicates requests.
	m.promptEndpoint = ""
	return m.setCreateEndpoint(endpoint)
}

// parsePromptCommand implements the small shell-like grammar used by the
// create form. It preserves quoted arguments without invoking a shell.
func parsePromptCommand(value string) ([]string, error) {
	var args []string
	var current []rune
	inSingle, inDouble, escaped, quoted := false, false, false, false
	flush := func() {
		if len(current) == 0 && !quoted {
			return
		}
		args = append(args, string(current))
		current = nil
		quoted = false
	}
	for _, r := range strings.TrimSpace(value) {
		switch {
		case escaped:
			current = append(current, r)
			escaped = false
		case r == '\\' && !inSingle:
			escaped = true
		case r == '\'' && !inDouble:
			inSingle = !inSingle
			quoted = true
		case r == '"' && !inSingle:
			inDouble = !inDouble
			quoted = true
		case !inSingle && !inDouble && unicode.IsSpace(r):
			flush()
		default:
			current = append(current, r)
		}
	}
	if escaped || inSingle || inDouble {
		return nil, fmt.Errorf("invalid command syntax")
	}
	flush()
	return args, nil
}

func (m *model) ensurePromptCursors() {
	if len(m.promptCursors) == len(m.promptFields) {
		for i := range m.promptCursors {
			m.promptCursors[i] = clampInt(m.promptCursors[i], 0, len([]rune(m.promptFields[i])))
		}
		return
	}
	m.promptCursors = make([]int, len(m.promptFields))
	for i := range m.promptFields {
		m.promptCursors[i] = len([]rune(m.promptFields[i]))
	}
}

func parsePromptTags(value string) map[string]string {
	tags := map[string]string{}
	position := 1
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "=") {
			pieces := strings.SplitN(part, "=", 2)
			key, val := strings.TrimSpace(pieces[0]), strings.TrimSpace(pieces[1])
			if key != "" && val != "" {
				tags[key] = val
			}
			continue
		}
		tags["tag"+strconv.Itoa(position)] = part
		position++
	}
	if len(tags) == 0 {
		return nil
	}
	return tags
}

func parsePromptPublicTags(value string) map[string]string {
	tags := map[string]string{}
	seen := map[string]struct{}{}
	position := 1
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, ok := seen[part]; ok {
			continue
		}
		seen[part] = struct{}{}
		tags["tag"+strconv.Itoa(position)] = part
		position++
	}
	if len(tags) == 0 {
		return nil
	}
	return tags
}

func (m *model) promptTagsValue() map[string]string {
	if len(m.promptFields) < 5 {
		return nil
	}
	if m.promptPublicTagList {
		return parsePromptPublicTags(m.promptFields[4])
	}
	return parsePromptTags(m.promptFields[4])
}

func (m *model) openPrompt() {
	m.overlay = overlayPrompt
	m.prompt = ""
	m.promptCursor = 0
	m.promptSel = 0
	m.promptKind = "command"
	m.promptRef = ""
	m.promptEndpoint = ""
	m.promptFields = nil
	m.promptCursors = nil
	m.promptField = 0
	m.promptError = ""
	m.clearPromptSuggestions()
}

func (m *model) openRename(kind, ref, current string) {
	m.overlay = overlayPrompt
	m.prompt = current
	m.promptCursor = len([]rune(current))
	m.promptSel = 0
	m.promptKind = "rename"
	m.promptTargetKind = kind
	if kind == "terminal.rename" {
		m.promptKind = kind
	}
	m.promptRef = ref
	m.promptFields = nil
	m.promptCursors = nil
	m.promptField = 0
	m.promptError = ""
	m.clearPromptSuggestions()
}

func (m *model) applyRename() app.Cmd {
	value := strings.TrimSpace(m.prompt)
	var cmd app.Cmd
	if value != "" {
		switch m.promptKind {
		case "rename":
			switch m.promptTargetKind {
			case "workspace":
				if m.promptRef == m.ws().name {
					m.ws().name = value
				} else {
					for _, ws := range m.spaces {
						if ws.name == m.promptRef {
							ws.name = value
							break
						}
					}
				}
			case "tab":
				for _, ws := range m.spaces {
					for _, t := range ws.tabs {
						if t.id == m.promptRef {
							t.title = value
						}
					}
				}
			case "pane":
				if p := m.paneByID(m.promptRef); p != nil {
					p.title = value
				}
			default:
				for _, t := range m.ws().tabs {
					if t.id == m.promptRef {
						t.title = value
					}
				}
				if m.promptRef == m.ws().name {
					m.ws().name = value
				}
			}
			m.markWorkbenchDirty()
		case "terminal.rename":
			src := m.sourceByID(m.promptRef)
			if src == nil {
				src = m.paneSource(m.focusContentPane())
			}
			if src != nil {
				cmd = m.emit("terminal.rename", &pb.MethodParams{
					Endpoint: endpointOf(src), Id: terminalIDOf(src, m.promptRef), Title: value,
				}, opMsg{op: "rename"})
			}
		}
	}
	m.overlay = ""
	m.mode = modeLive
	m.prompt = ""
	m.promptCursor = 0
	m.promptKind = "command"
	m.promptTargetKind = ""
	return cmd
}

func (m *model) promptMatches() []string {
	query := strings.ToLower(strings.TrimSpace(m.prompt))
	if query == "" {
		return append([]string(nil), promptCommands...)
	}
	var out []string
	for _, command := range promptCommands {
		if matchSearchValue(command, query) != nil {
			out = append(out, command)
		}
	}
	return out
}

// insertPromptText keeps command and rename prompts editable at an arbitrary
// rune cursor, matching the create-terminal form's field editor.
func (m *model) insertPromptText(text string) {
	if text == "" {
		return
	}
	runes := []rune(m.prompt)
	cursor := clampInt(m.promptCursor, 0, len(runes))
	insert := []rune(text)
	updated := make([]rune, 0, len(runes)+len(insert))
	updated = append(updated, runes[:cursor]...)
	updated = append(updated, insert...)
	updated = append(updated, runes[cursor:]...)
	m.prompt = string(updated)
	m.promptCursor = cursor + len(insert)
}

func (m *model) runCommand(command string) app.Cmd {
	m.overlay = ""
	m.mode = modeLive
	cmd := strings.TrimSpace(strings.ToLower(command))
	if strings.HasPrefix(cmd, "tab.jump.") {
		if n, err := strconv.Atoi(strings.TrimPrefix(cmd, "tab.jump.")); err == nil && n >= 1 && n <= len(m.ws().tabs) {
			m.ws().active = n - 1
			m.syncActiveFloat()
			m.markWorkbenchDirty()
		}
		return nil
	}
	switch cmd {
	case "split row", "panel.split_right", "vsplit":
		return m.splitPane("row")
	case "split col", "panel.split_down", "hsplit":
		return m.splitPane("col")
	case "close pane", "panel.close":
		if f := m.activeFloating(); f != nil {
			return m.closeFloating(f)
		}
		t := m.activeTab()
		m.closePane(t, m.focusPane())
	case "kill pane", "panel.kill":
		return m.killPane(m.focusContentPane())
	case "panel.kill_and_close":
		if f := m.activeFloating(); f != nil {
			return chain(m.killPane(f.pane), m.closeFloating(f))
		}
		return m.killClosePane(m.activeTab(), m.focusPane())
	case "restart pane", "panel.restart":
		return m.restartPane(m.focusContentPane())
	case "detach pane", "panel.detach":
		if p := m.focusContentPane(); p != nil && p.sourceID != "" {
			return m.emit("terminal.detach", m.clipboardPasteParams(p), opMsg{op: "detach", ref: p.id})
		}
		m.notice("detach: no terminal")
	case "reconnect pane", "panel.reconnect":
		if p := m.focusContentPane(); p != nil {
			sourceID := p.sourceID
			if sourceID == "" {
				sourceID = p.detachedSourceID
			}
			if sourceID != "" {
				return m.emit("terminal.reconnect", m.terminalParamsForSource(sourceID), opMsg{op: "reconnect", ref: p.id, source: sourceID})
			}
		}
		m.notice("reconnect: no terminal")
	case "take owner", "panel.take_owner":
		return m.takeOwner(m.focusContentPane())
	case "zoom pane", "panel.zoom":
		m.toggleZoom(m.focusPane())
	case "balance panes", "panel.balance":
		m.resetTabSplits(m.activeTab())
	case "card presentation", "panel.presentation_card":
		m.presentation = "card"
		m.markWorkbenchDirty()
		m.notice("presentation: card")
	case "split-line presentation", "panel.presentation_split_line":
		m.presentation = "split-line"
		m.markWorkbenchDirty()
		m.notice("presentation: split-line")
	case "new tab", "tab.new", "tab.create":
		m.newTab()
	case "close tab", "tab.close":
		return m.closeTab(m.ws().active)
	case "next tab", "tab.next":
		m.tabStep(1)
	case "prev tab", "tab.previous":
		m.tabStep(-1)
	case "rename tab", "tab.rename":
		if t := m.activeTab(); t != nil {
			m.openRename("tab", t.id, t.title)
		}
	case "new workspace", "workspace.new", "workspace.create":
		m.createWorkspace()
	case "delete workspace", "workspace.delete", "workspace.close":
		return m.deleteWorkspace(m.space)
	case "next workspace", "workspace.next":
		m.spaceStep(1)
	case "prev workspace", "workspace.previous":
		m.spaceStep(-1)
	case "rename workspace", "workspace.rename":
		m.openRename("workspace", m.ws().name, m.ws().name)
	case "new float", "floating.new":
		return m.newFloating()
	case "show floats", "floating.overview", "floating.show":
		return m.showHiddenFloats()
	case "toggle header", "system.toggle_header":
		m.headerVisible = !m.headerVisible
		m.markWorkbenchDirty()
	case "toggle footer", "system.toggle_footer":
		m.footerVisible = !m.footerVisible
		m.markWorkbenchDirty()
	case "lock shortcuts", "system.toggle_shortcut_lock":
		m.shortcutLocked = !m.shortcutLocked
		if m.shortcutLocked {
			m.notice("shortcut lock: on")
		} else {
			m.notice("shortcut lock: off")
		}
	case "picker", "terminal_picker.open", "system.open_terminal_picker":
		m.openPicker()
	case "connections", "system.open_connections":
		return m.openConnections()
	case "workbench", "system.open_workbench_tree":
		m.openWorkbenchTree()
	case "clipboard", "menu.clipboard_history":
		return m.openClipboardHistory()
	case "copy", "copy.enter":
		return m.enterCopy()
	case "help", "menu.help", "system.open_help":
		m.overlay = overlayHelp
	case "logs", "system.open_logs":
		m.openLog()
	case "quit", "system.quit":
		return m.quitCmd()
	}
	return nil
}
