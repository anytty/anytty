package main

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/anytty/anytty/clients/tui/sdk"
	"github.com/anytty/anytty/clients/tui/sdk/app"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// ---------------------------------------------------------- picker tag view

// emptyPaneActions is the focused empty panel's CTA list, mirroring main's
// EmptyPaneCTAActions order: attach, create, manager, close.
var emptyPaneActions = []struct {
	label  string
	action string
}{
	{"Attach existing terminal", "empty-attach"},
	{"Create new terminal", "empty-create"},
	{"Open terminal manager", "empty-manager"},
	{"Close pane", "close"},
}

// focusedEmptyPane returns the focused pane when it is an unbound empty panel,
// which owns the CTA keyboard selection.
func (m *model) focusedEmptyPane() *pane {
	p := m.focusContentPane()
	if p == nil || p.sourceID != "" {
		return nil
	}
	return p
}

func (m *model) moveEmptyPaneSelection(delta int) {
	p := m.focusedEmptyPane()
	if p == nil {
		return
	}
	count := len(emptyPaneActions)
	p.emptySel = (p.emptySel + delta + count) % count
}

func (m *model) runEmptyPaneSelection(p *pane) app.Cmd {
	if p == nil {
		return nil
	}
	index := clampInt(p.emptySel, 0, len(emptyPaneActions)-1)
	return m.activateEmptyPaneAction(p, emptyPaneActions[index].action)
}

// activateEmptyPaneAction runs one empty-panel CTA (shared by keyboard Enter
// and mouse click).
func (m *model) activateEmptyPaneAction(p *pane, action string) app.Cmd {
	if p == nil {
		return nil
	}
	switch action {
	case "empty-attach":
		m.focusPaneObject(p)
		m.openPicker()
	case "empty-create":
		m.focusPaneObject(p)
		m.openPickerForCreate()
	case "empty-manager":
		m.focusPaneObject(p)
		m.openTerminalPool()
	case "close":
		_, t := m.tabOfPane(p)
		m.closePane(t, p)
	default:
		return nil
	}
	return nil
}

func (m *model) openPickerTags() {
	m.pickerTagsOpen = true
	m.pickerTagSel = 0
	m.pickerTagQuery = ""
}

// handlePickerTagsKey is the main terminal_picker_tags scene: a checkbox list
// with Space toggling the highlighted tag and Ctrl-T/Esc returning to a list.
func (m *model) handlePickerTagsKey(key, char string) app.Cmd {
	options := m.pickerTagOptions()
	switch key {
	case "ctrl-t", "esc":
		m.pickerTagsOpen = false
		m.picker = 0
	case "up":
		m.pickerTagSel = clampInt(m.pickerTagSel-1, 0, maxInt(0, len(options)-1))
	case "down":
		m.pickerTagSel = clampInt(m.pickerTagSel+1, 0, maxInt(0, len(options)-1))
	case "space", "enter":
		m.togglePickerTag(m.pickerTagSel)
	case "backspace":
		if m.pickerTagQuery != "" {
			r := []rune(m.pickerTagQuery)
			m.pickerTagQuery = string(r[:len(r)-1])
			m.pickerTagSel = 0
		}
	case "delete":
		if m.pickerTagQuery != "" {
			r := []rune(m.pickerTagQuery)
			m.pickerTagQuery = string(r[:len(r)-1])
			m.pickerTagSel = 0
		}
	case "/":
		m.pickerTagQuery = ""
		m.pickerTagSel = 0
	default:
		if char != "" && len([]rune(char)) == 1 && !strings.HasPrefix(key, "ctrl-") {
			m.pickerTagQuery += char
			m.pickerTagSel = 0
		}
	}
	return nil
}

func (m *model) togglePickerTag(index int) {
	options := m.pickerTagOptions()
	if index < 0 || index >= len(options) {
		return
	}
	label := options[index].label
	for i, existing := range m.pickerTags {
		if existing == label {
			m.pickerTags = append(m.pickerTags[:i], m.pickerTags[i+1:]...)
			return
		}
	}
	m.pickerTags = append(m.pickerTags, label)
	sort.Strings(m.pickerTags)
}

type pickerTagOption struct {
	label   string
	count   int
	checked bool
}

// pickerTagOptions derives the tag checkbox list for the selected endpoint,
// keeping selected filters visible even when their count drops to zero.
func (m *model) pickerTagOptions() []pickerTagOption {
	endpoint := m.pickerTabNameReadonly()
	counts := map[string]int{}
	for _, src := range m.terminals() {
		if endpointOf(src) != endpoint {
			continue
		}
		for _, label := range publicTagLabels(src) {
			counts[label]++
		}
	}
	for _, selected := range m.pickerTags {
		if _, ok := counts[selected]; !ok {
			counts[selected] = 0
		}
	}
	query := strings.ToLower(strings.TrimSpace(m.pickerTagQuery))
	labels := make([]string, 0, len(counts))
	for label := range counts {
		if query == "" || strings.Contains(strings.ToLower(label), query) {
			labels = append(labels, label)
		}
	}
	sort.Strings(labels)
	options := make([]pickerTagOption, 0, len(labels))
	for _, label := range labels {
		checked := false
		for _, selected := range m.pickerTags {
			if selected == label {
				checked = true
				break
			}
		}
		options = append(options, pickerTagOption{label: label, count: counts[label], checked: checked})
	}
	return options
}

// publicTagLabels returns the display labels of a source's position tags; the
// host stores them as tag1..tagN.
func publicTagLabels(src *pb.Source) []string {
	tags := src.GetTags()
	if len(tags) == 0 {
		return nil
	}
	labels := make([]string, 0, len(tags))
	for key, value := range tags {
		if strings.HasPrefix(key, "tag") {
			if label := strings.TrimSpace(value); label != "" {
				labels = append(labels, label)
			}
		}
	}
	sort.Strings(labels)
	return labels
}

func (m *model) openPicker() {
	m.overlay = overlayPicker
	m.picker = 0
	m.pickerQuery = ""
	// main defaults the picker to Running terminals; Exited/All need an
	// explicit Shift+Left/Right.
	m.pickerFilter = pickerFilterRunning
	m.pickerTags = nil
	m.pickerTagsOpen = false
	m.pickerTagSel = 0
	m.pickerTagQuery = ""
	m.pickerEndpointsOpen = false
	m.pickerEndpointSel = 0
	m.pickerEndpointQuery = ""
	if target := m.attachTarget(); target != nil {
		if src := m.paneSource(target); src != nil {
			for i, tab := range m.pickerTabs() {
				if tab.name == endpointOf(src) {
					m.pickerTab = i
					break
				}
			}
		}
	}
}

func (m *model) openPickerForCreate() {
	m.openPicker()
	// The create row is the first selectable row.
	for i, row := range m.pickerRows() {
		if row.create {
			m.picker = i
			break
		}
	}
}

// ------------------------------------------------------------- picker model

// pickerTab is one endpoint tab of the terminal picker: the old picker
// partitions terminals by machine (endpoint) with a tab per endpoint.
type pickerTab struct {
	name   string
	label  string
	status string
	count  int
}

// pickerTabs derives the endpoint tabs from the sources snapshot: endpoint
// placeholder sources carry the machine label and health, terminals add the
// per-endpoint counts. `local` always sorts first.
func (m *model) pickerTabs() []pickerTab {
	index := map[string]int{}
	var tabs []pickerTab
	add := func(name, label, status string) int {
		if at, ok := index[name]; ok {
			if label != "" && tabs[at].label == "" {
				tabs[at].label = label
			}
			if status != "" {
				tabs[at].status = status
			}
			return at
		}
		index[name] = len(tabs)
		tabs = append(tabs, pickerTab{name: name, label: label, status: status})
		return len(tabs) - 1
	}
	for _, src := range m.sources {
		switch src.GetKind() {
		case "endpoint":
			name := strings.TrimSpace(src.GetEndpoint())
			if name == "" {
				name = strings.TrimPrefix(src.GetId(), "endpoint:")
			}
			if name != "" {
				add(name, strings.TrimSpace(src.GetTitle()), src.GetHealth())
			}
		case "terminal":
			if src.GetId() == "" {
				continue
			}
			// The endpoint label (machine name) is carried on the terminal
			// source itself; fall back to the raw endpoint id.
			at := add(endpointOf(src), strings.TrimSpace(src.GetEndpointLabel()), src.GetHealth())
			tabs[at].count++
		}
	}
	if len(tabs) == 0 {
		add("local", "", "")
	}
	// local first, everything else keeps the snapshot order.
	for i := 1; i < len(tabs); i++ {
		if tabs[i].name == "local" {
			local := tabs[i]
			tabs = append(tabs[:i], tabs[i+1:]...)
			tabs = append([]pickerTab{local}, tabs...)
			break
		}
	}
	for i := range tabs {
		if tabs[i].label == "" {
			tabs[i].label = tabs[i].name
		}
		if tabs[i].status == "" && (tabs[i].count > 0 || tabs[i].name == "local") {
			tabs[i].status = "ok"
		}
	}
	return tabs
}

func (m *model) pickerTabName() string {
	tabs := m.pickerTabs()
	if len(tabs) == 0 {
		return ""
	}
	m.pickerTab = clampInt(m.pickerTab, 0, len(tabs)-1)
	return tabs[m.pickerTab].name
}

// pickerTabNameReadonly is pickerTabName without its defensive clamp: the
// overlay/row builders use it so Solve never mutates the model.
func (m *model) pickerTabNameReadonly() string {
	tabs := m.pickerTabs()
	if len(tabs) == 0 {
		return ""
	}
	return tabs[clampInt(m.pickerTab, 0, len(tabs)-1)].name
}

// pickerRow is one selectable terminal-picker row (a terminal of the selected
// endpoint, or the trailing `+ New terminal`).
type pickerRow struct {
	source *pb.Source
	create bool
}

func (m *model) pickerRows() []pickerRow {
	return m.pickerRowsFor(m.pickerTabName())
}

// pickerRowsFor builds the picker rows for an explicit endpoint so the view
// path can avoid pickerTabName's clamp side effect.
func (m *model) pickerRowsFor(endpoint string) []pickerRow {
	var rows []pickerRow
	for _, src := range m.terminals() {
		if endpointOf(src) != endpoint {
			continue
		}
		if m.pickerFilter == pickerFilterRunning && src.GetExited() {
			continue
		}
		if m.pickerFilter == pickerFilterExited && !src.GetExited() {
			continue
		}
		if !m.pickerMatchesTags(src) {
			continue
		}
		if !pickerSourceMatches(src, m.pickerQuery) {
			continue
		}
		rows = append(rows, pickerRow{source: src})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		li := strings.ToLower(strings.TrimSpace(rows[i].source.GetTitle()))
		lj := strings.ToLower(strings.TrimSpace(rows[j].source.GetTitle()))
		return li < lj
	})
	if m.pickerFilter != pickerFilterExited && pickerCreateRowMatches(m.pickerQuery) {
		rows = append([]pickerRow{{create: true}}, rows...)
	}
	return rows
}

// pickerCreateRowMatches reports whether the "+ New terminal" row should be
// visible for the query, using main's create-row haystack.
func pickerCreateRowMatches(query string) bool {
	query = strings.TrimSpace(query)
	if query == "" {
		return true
	}
	for _, value := range []string{"New terminal", "create terminal", "new terminal"} {
		if matchSearchValue(value, query) != nil {
			return true
		}
	}
	return false
}

// pickerMatchesTags applies the Ctrl-T tag checkbox filter. With no tags
// selected every terminal matches.
func (m *model) pickerMatchesTags(src *pb.Source) bool {
	if len(m.pickerTags) == 0 {
		return true
	}
	present := map[string]bool{}
	for _, key := range []string{"tag", "tag1", "tag2", "tag3", "tag4", "tag5"} {
		if label := strings.TrimSpace(src.GetTags()[key]); label != "" {
			present[label] = true
		}
	}
	for _, tag := range m.pickerTags {
		if !present[tag] {
			return false
		}
	}
	return true
}

// endpointGlyph maps an endpoint health string to the recommended yaml
// `chrome.picker.endpoint_status` glyph/style pair.
func endpointGlyph(status string) (string, string) {
	switch strings.ToLower(status) {
	case "ok":
		return glyphRunning, stSuccess
	case "connecting":
		return "◐", stAccent
	case "offline":
		return "×", stWarning
	case "reconnect_required":
		return "!", stWarning
	case "unregistered":
		return "?", stWarning
	}
	return "○", stMuted
}

// pickerWindow keeps the selection visible inside a bounded row count,
// centering it like main's terminalPickerRowWindow.
func pickerWindow(selected, itemCount, visible int) (int, int) {
	if itemCount <= 0 || visible <= 0 {
		return 0, 0
	}
	visible = minInt(visible, itemCount)
	start := clampInt(selected-visible/2, 0, itemCount-visible)
	return start, start + visible
}

func pickerTabLabel(tab pickerTab) string {
	return " " + sdk.Truncate(tab.label, 22) + " " + strconv.Itoa(tab.count)
}

func pickerTabWidth(tab pickerTab) int {
	glyph, _ := endpointGlyph(tab.status)
	return 2 + sdk.DisplayWidth(glyph) + sdk.DisplayWidth(pickerTabLabel(tab))
}

// pickerTabRuns is the endpoint tab line: `▸ ● local 2` per machine with the
// status glyph from the endpoint health (recommended yaml endpoint_status).
func (m *model) pickerTabRuns(innerW int) []overlayRun {
	runs, _ := m.pickerTabRunsWithUnderline(innerW)
	return runs
}

// pickerTabUnderline mirrors main's `tabStyle: underline`: a ━ rule under the
// active endpoint tab, starting at the label (not the marker) for the label's
// width.
func (m *model) pickerTabUnderline(innerW int) string {
	_, underline := m.pickerTabRunsWithUnderline(innerW)
	return underline
}

func (m *model) pickerTabRunsWithUnderline(innerW int) ([]overlayRun, string) {
	tabs := m.pickerTabs()
	if len(tabs) == 0 {
		return nil, ""
	}
	selected := clampInt(m.pickerTab, 0, len(tabs)-1)
	start, end := selected, selected+1
	used := pickerTabWidth(tabs[selected])
	for {
		progressed := false
		if end < len(tabs) && used+3+pickerTabWidth(tabs[end])+2 <= innerW {
			used += 3 + pickerTabWidth(tabs[end])
			end++
			progressed = true
		}
		if start > 0 && used+3+pickerTabWidth(tabs[start-1])+2 <= innerW {
			used += 3 + pickerTabWidth(tabs[start-1])
			start--
			progressed = true
		}
		if !progressed {
			break
		}
	}
	var runs []overlayRun
	underline := ""
	x := 0
	if start > 0 {
		runs = append(runs, run("\u2039 ", stMuted))
		x += 2
	}
	for index := start; index < end; index++ {
		if index > start {
			runs = append(runs, run("   ", stMuted))
			x += 3
		}
		marker := "  "
		bodyStyle := stMuted
		if index == selected {
			marker = "\u25b8 "
			bodyStyle = stAccent
		}
		glyph, glyphStyle := endpointGlyph(tabs[index].status)
		tabNode := "picker:tab:" + strconv.Itoa(index)
		if index == selected {
			labelWidth := sdk.DisplayWidth(marker) + sdk.DisplayWidth(glyph) + sdk.DisplayWidth(pickerTabLabel(tabs[index]))
			underline = strings.Repeat(" ", x+2) + strings.Repeat("\u2501", maxInt(0, labelWidth-2))
		}
		runs = append(runs,
			overlayRun{marker, bodyStyle, tabNode},
			overlayRun{glyph, glyphStyle, tabNode},
			overlayRun{pickerTabLabel(tabs[index]), bodyStyle, tabNode},
		)
		x += pickerTabWidth(tabs[index])
	}
	if end < len(tabs) {
		runs = append(runs, run(" \u203a", stMuted))
	}
	return runs, underline
}

func pickerStateLabel(src *pb.Source) (string, string) {
	if src.GetExited() {
		return "exited", stWarning
	}
	if src.GetAttached() {
		return "attached", stSuccess
	}
	return "running", stSuccess
}

// pickerSourceRuns renders one terminal row in the old column layout:
// marker + state glyph + title · state · xN · size · activity.
func (m *model) pickerSourceRuns(src *pb.Source, innerW int, selected bool) []overlayRun {
	marker := "  "
	markerStyle := stMuted
	titleStyle := stContent
	if selected {
		marker = "\u25b8 "
		markerStyle = stAccent
		titleStyle = stAccent
	}
	title := strings.TrimSpace(src.GetTitle())
	if title == "" {
		title = strings.TrimSpace(src.GetTerminalId())
	}
	if title == "" {
		title = shortSourceID(src.GetId())
	}
	// main appends the public tag labels to the title.
	if labels := publicTagLabels(src); len(labels) > 0 {
		title += " · " + strings.Join(labels, " · ")
	}
	stateText, stateStyle := pickerStateLabel(src)
	viewCount := int(src.GetAttachmentCount())
	if viewCount <= 0 && src.GetAttached() {
		viewCount = 1
	}
	viewText := "x" + strconv.Itoa(viewCount)
	viewStyle := stMuted
	if viewCount > 0 {
		viewStyle = stFooterInfo
	}
	size := "-"
	if src.GetCols() > 0 && src.GetRows() > 0 {
		size = strconv.Itoa(int(src.GetCols())) + "x" + strconv.Itoa(int(src.GetRows()))
	}
	activity := "-"
	if src.GetLastOutputMs() > 0 {
		activity = pickerActivityLabel(time.UnixMilli(src.GetLastOutputMs()))
	}
	fixed := pickerPrefixWidth + pickerColGapWidth + pickerStateColWidth +
		pickerColGapWidth + pickerViewColWidth +
		pickerColGapWidth + pickerSizeColWidth +
		pickerColGapWidth + pickerLastColWidth
	titleWidth := innerW - fixed
	if titleWidth < 4 {
		return []overlayRun{
			run(marker, markerStyle),
			run(glyphRunning, stateStyle),
			run(" "+sdk.Truncate(title, maxInt(1, innerW-4)), titleStyle),
		}
	}
	runs := []overlayRun{
		run(marker, markerStyle),
		run(glyphRunning, stateStyle),
		run(" ", titleStyle),
	}
	runs = append(runs, pickerHighlightedRuns(title, titleWidth, m.pickerQuery, titleStyle)...)
	runs = append(runs, run(strings.Repeat(" ", pickerColGapWidth), stContent))
	runs = append(runs, pickerHighlightedRuns(stateText, pickerStateColWidth, m.pickerQuery, stateStyle)...)
	runs = append(runs, run(strings.Repeat(" ", pickerColGapWidth), stContent))
	runs = append(runs, pickerHighlightedRuns(viewText, pickerViewColWidth, m.pickerQuery, viewStyle)...)
	runs = append(runs, run(strings.Repeat(" ", pickerColGapWidth), stContent))
	runs = append(runs, pickerHighlightedRuns(size, pickerSizeColWidth, m.pickerQuery, titleStyle)...)
	runs = append(runs, run(strings.Repeat(" ", pickerColGapWidth), stContent))
	activityStyle := stMuted
	if activity == "now" {
		activityStyle = stFooterInfo
	}
	return append(runs, pickerHighlightedRuns(activity, pickerLastColWidth, m.pickerQuery, activityStyle)...)
}

// pickerHighlightedRuns splits one picker cell value into runs, emphasizing
// the characters that matched the query (including pinyin matches on CJK
// characters). Width padding keeps the column layout stable.
func pickerHighlightedRuns(value string, width int, query, baseStyle string) []overlayRun {
	display := sdk.Truncate(value, width)
	indexes := matchSearchValue(value, query)
	if len(indexes) == 0 {
		return []overlayRun{{text: padRightStr(display, width), style: baseStyle}}
	}
	match := map[int]bool{}
	for _, index := range indexes {
		match[index] = true
	}
	var runs []overlayRun
	var current strings.Builder
	currentMatch := false
	flush := func() {
		if current.Len() == 0 {
			return
		}
		style := baseStyle
		if currentMatch {
			style = stPickerMatch
		}
		runs = append(runs, overlayRun{text: current.String(), style: style})
		current.Reset()
	}
	for index, r := range []rune(display) {
		matched := match[index]
		if matched != currentMatch {
			flush()
			currentMatch = matched
		}
		current.WriteRune(r)
	}
	flush()
	if pad := width - sdk.DisplayWidth(display); pad > 0 {
		runs = append(runs, overlayRun{text: strings.Repeat(" ", pad), style: baseStyle})
	}
	return runs
}

// pickerActivityLabel mirrors main's TerminalOutputActivityLabel: now / Ns /
// Nm / Nh since the last non-empty output.
func pickerActivityLabel(at time.Time) string {
	quiet := time.Since(at)
	if quiet < 0 {
		quiet = 0
	}
	switch {
	case quiet < 5*time.Second:
		return "now"
	case quiet < time.Minute:
		return strconv.Itoa(int(quiet.Seconds())) + "s"
	case quiet < time.Hour:
		return strconv.Itoa(int(quiet.Minutes())) + "m"
	default:
		return strconv.Itoa(int(quiet.Hours())) + "h"
	}
}

func (m *model) pickerToolbarRuns(innerW int) []overlayRun {
	endpoint := m.pickerTabNameReadonly()
	running, exited := 0, 0
	for _, src := range m.terminals() {
		if endpointOf(src) != endpoint {
			continue
		}
		if src.GetExited() {
			exited++
		} else {
			running++
		}
	}
	all := running + exited
	// The status group is `● Current N   Other M   All K`, matching main's
	// terminalPickerToolbarLine: the selected filter carries the filled marker
	// and accent style, the rest stay muted.
	statusRun := func(label string, count int, value int) overlayRun {
		marker := "  "
		style := stMuted
		if m.pickerFilter == value {
			marker = glyphRunning + " "
			style = stAccent
		}
		return overlayRun{text: marker + label + " " + strconv.Itoa(count), style: style, node: "picker-status:" + strconv.Itoa(value)}
	}
	tagLabel := "Tags"
	if len(m.pickerTags) > 0 {
		tagLabel = "Tags " + m.pickerTags[0]
		if len(m.pickerTags) > 1 {
			tagLabel += " +" + strconv.Itoa(len(m.pickerTags)-1)
		}
	}
	// Search stays on the left; the status group and Tags stay on the right,
	// matching main's terminalPickerToolbarLine layout (search │ status │ tags).
	search := []overlayRun{{text: "⌕ /" + m.pickerQuery, style: stAccent}}
	right := []overlayRun{
		{text: " │ ", style: stMuted},
		statusRun("Running", running, pickerFilterRunning),
		{text: "  ", style: stMuted},
		statusRun("Exited", exited, pickerFilterExited),
		{text: "  ", style: stMuted},
		statusRun("All", all, pickerFilterAll),
		{text: "   ", style: stMuted},
		{text: tagLabel, style: stFooterInfo, node: "picker-tags"},
	}
	rightWidth := 0
	for _, run := range right {
		rightWidth += sdk.DisplayWidth(run.text)
	}
	searchWidth := 0
	for _, run := range search {
		searchWidth += sdk.DisplayWidth(run.text)
	}
	if searchWidth+rightWidth > innerW {
		return []overlayRun{{text: sdk.Truncate("⌕ /"+m.pickerQuery+"  Shift←/→ status", innerW), style: stAccent}}
	}
	gap := innerW - searchWidth - rightWidth
	return append(append(append([]overlayRun{}, search...), overlayRun{text: strings.Repeat(" ", gap), style: stMuted}), right...)
}

func (m *model) pickerEndpointLabel(endpoint string) string {
	for _, tab := range m.pickerTabs() {
		if tab.name == endpoint {
			return tab.label
		}
	}
	return endpoint
}

// pickerTagRows is the Ctrl-T tag checkbox sub-view (main
// terminal_picker_tags): marker + ✓/○ + label + count, with its own search.
func (m *model) pickerTagRows(innerW int) []overlayRow {
	rows := []overlayRow{{runs: []overlayRun{{text: "⌕ /" + m.pickerTagQuery, style: stAccent}}}}
	options := m.pickerTagOptions()
	if len(options) == 0 {
		return append(rows, overlayRow{runs: []overlayRun{{text: "No tags", style: stMuted}}})
	}
	start, end := pickerWindow(m.pickerTagSel, len(options), maxInt(1, pickerMaxContentRows-1))
	for index := start; index < end; index++ {
		option := options[index]
		selected := index == m.pickerTagSel
		marker := "  "
		markerStyle := stMuted
		labelStyle := stContent
		if selected {
			marker = "\u25b8 "
			markerStyle = stAccent
			labelStyle = stAccent
		}
		check := "\u25cb"
		checkStyle := stMuted
		if option.checked {
			check = "\u2713"
			checkStyle = stSuccess
		}
		label := padRightStr(option.label, maxInt(1, innerW-8))
		rows = append(rows, overlayRow{
			runs: []overlayRun{
				run(marker, markerStyle),
				run(check, checkStyle),
				run(" ", labelStyle),
				run(label, labelStyle),
				run(strconv.Itoa(option.count), stMuted),
			},
			selectable: true,
			selected:   selected,
			node:       "picker-tag:" + strconv.Itoa(index),
		})
	}
	return rows
}

func padRightStr(text string, cells int) string {
	width := sdk.DisplayWidth(text)
	if width >= cells {
		return sdk.Truncate(text, cells)
	}
	return text + strings.Repeat(" ", cells-width)
}
