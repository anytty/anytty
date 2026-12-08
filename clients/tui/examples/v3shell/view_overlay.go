package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/anytty/anytty/clients/tui/sdk"
)

// --------------------------------------------------------------- overlays

// overlayRun is one styled piece of an overlay row; overlayRow is a list of
// runs so picker rows can carry their per-column colors (glyph/state/view).
type overlayRun struct {
	text  string
	style string
	node  string
}

// run is the common two-field overlay run (no per-run hit node).
func run(text, style string) overlayRun { return overlayRun{text: text, style: style} }

type overlayRow struct {
	runs       []overlayRun
	selectable bool
	selected   bool
	cursor     bool
	cursorCol  int
	node       string
	tabs       bool // the picker endpoint tab line
}

func textRow(text, style string) overlayRow {
	return overlayRow{runs: []overlayRun{{text: text, style: style}}}
}

// addFillBox declares one chrome.fill surface covering r: a single ordered
// fill instruction instead of per-row blank runs. The value "default" fills
// with the terminal default background (an empty style), so the surface is
// opaque to whatever is drawn below without painting a coloured panel.
func addFillBox(out *[]*sdk.Builder, r rect, style string) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	if style == "" {
		style = "default"
	}
	*out = append(*out, sdk.Box().Pos(r.x, r.y).Width(r.w).Height(r.h).Props(map[string]string{
		"chrome.fill":       style,
		"chrome.fill.glyph": "space",
	}))
}

// floatSurfaceStyle is the solid surface of a floating window. It is solid
// terminal-native black, not a theme tint and not the terminal default: the
// default would let a transparent/blurred terminal background show through,
// while the theme's #17132a read as a purple-grey block inside the app.
func floatSurfaceStyle() string { return "bg:" + colorWindowBG }

// overlaySurfaceStyle is the panel of a modal (picker, prompt, suggestions).
// It uses the same neutral black as a float: an opaque, low-saturation
// window, never a large saturated fill. A picker over a float reads as its own
// layer through its border, title and chrome, not through a brighter block.
func overlaySurfaceStyle() string { return floatSurfaceStyle() }

// surfaceTint is identity: overlay/float runs are foreground-only and inherit
// the solid panel surface from the fill below them in the compositor. A run
// that carries its own background (selected row, accent pill) keeps it.
func surfaceTint(style string) string { return style }

// addSurfaceRun is addRun for overlay/float chrome: every run inherits the
// panel surface background.
func addSurfaceRun(out *[]*sdk.Builder, x, y int, text, style, node string, mouse bool, width int) {
	addRun(out, x, y, text, surfaceTint(style), node, mouse, width)
}

// ------------------------------------------------------ picker rendering

const (
	pickerPrefixWidth   = 4
	pickerStateColWidth = 8
	pickerViewColWidth  = 4
	pickerSizeColWidth  = 7
	pickerLastColWidth  = 5
	pickerColGapWidth   = 2
	// pickerMaxContentRows bounds the picker body, matching main's overlay
	// height cap of 24 (minus the two border rows).
	pickerMaxContentRows = 22
)

func (m *model) overlayRows() []overlayRow {
	if ov := m.solveOverlay(); ov != nil {
		return ov.Rows
	}
	return nil
}

func (m *model) overlayRowsWithInnerW(innerW int) []overlayRow {
	switch m.overlay {
	case overlayPicker:
		if m.pickerEndpointsOpen {
			return m.pickerEndpointRows(innerW)
		}
		if m.pickerTagsOpen {
			return m.pickerTagRows(innerW)
		}
		rows := []overlayRow{
			{runs: m.pickerTabRuns(innerW), tabs: true},
		}
		if underline := m.pickerTabUnderline(innerW); underline != "" {
			rows = append(rows, overlayRow{runs: []overlayRun{{text: underline, style: stAccent}}})
		}
		rows = append(rows, overlayRow{runs: m.pickerToolbarRuns(innerW)})
		fixed := len(rows)
		pickerRows := m.pickerRowsFor(m.pickerTabNameReadonly())
		start, end := pickerWindow(m.picker, len(pickerRows), maxInt(1, pickerMaxContentRows-fixed))
		for index := start; index < end; index++ {
			row := pickerRows[index]
			selected := index == m.picker
			if row.source != nil {
				rows = append(rows, overlayRow{
					runs:       m.pickerSourceRuns(row.source, innerW, selected),
					selectable: true,
					selected:   selected,
					node:       "picker:" + strconv.Itoa(index),
				})
				continue
			}
			marker := "  "
			markerStyle := stMuted
			if selected {
				marker = "\u25b8 "
				markerStyle = stAccent
			}
			rows = append(rows, overlayRow{
				runs: []overlayRun{
					run(marker, markerStyle),
					run("+", stFooterInfo),
					run(" New terminal", stContent),
				},
				selectable: true,
				selected:   selected,
				node:       "picker:" + strconv.Itoa(index),
			})
		}
		return rows
	case overlayTerminalPool:
		return m.poolRows(m.overlaySplitLeftWidth(innerW))
	case overlayPrompt:
		if m.promptKind == "terminal.create" {
			labels := []string{"name*", "command", "server*", "workdir", "tags"}
			rows := []overlayRow{{runs: []overlayRun{{text: "Create Terminal", style: stAccent}}}}
			for i, label := range labels {
				value := ""
				if i < len(m.promptFields) {
					value = m.promptFields[i]
				}
				displayValue := value
				if displayValue == "" {
					displayValue = m.createPromptPlaceholder(i)
				}
				style := stContent
				if i == m.promptField {
					style = stAccent
				}
				valueRunes := []rune(value)
				cursor := 0
				if i < len(m.promptCursors) {
					cursor = clampInt(m.promptCursors[i], 0, len(valueRunes))
				}
				rows = append(rows, overlayRow{
					runs:      []overlayRun{{text: label + ": " + displayValue, style: style, node: "prompt-field:" + strconv.Itoa(i)}},
					cursor:    i == m.promptField,
					cursorCol: sdk.DisplayWidth(label+": ") + sdk.DisplayWidth(string(valueRunes[:cursor])),
				})
			}
			if m.promptError != "" {
				rows = append(rows, overlayRow{runs: []overlayRun{{text: "error: " + m.promptError, style: stWarning}}})
			}
			rows = append(rows, overlayRow{runs: []overlayRun{{text: "Enter create · Tab field · Esc cancel", style: stMuted}}})
			return rows
		}
		if m.promptKind == "rename" || m.promptKind == "terminal.rename" || m.promptKind == "clipboard.new" || m.promptKind == "clipboard.edit" {
			promptRunes := []rune(m.prompt)
			cursor := clampInt(m.promptCursor, 0, len(promptRunes))
			prefix := "Name: "
			if m.promptKind == "clipboard.new" || m.promptKind == "clipboard.edit" {
				prefix = "Text: "
			}
			rows := []overlayRow{
				{
					runs:      []overlayRun{run(prefix+m.prompt, stAccent)},
					cursor:    true,
					cursorCol: sdk.DisplayWidth(prefix + string(promptRunes[:cursor])),
				},
			}
			if m.promptError != "" {
				rows = append(rows, overlayRow{runs: []overlayRun{{text: "error: " + m.promptError, style: stWarning}}})
			}
			rows = append(rows, overlayRow{runs: []overlayRun{{text: "Enter save · Esc cancel", style: stMuted}}})
			return rows
		}
		matches := m.promptMatches()
		promptRunes := []rune(m.prompt)
		cursor := clampInt(m.promptCursor, 0, len(promptRunes))
		rows := []overlayRow{{runs: []overlayRun{run(": "+m.prompt, stOverlay)}, cursor: true, cursorCol: sdk.DisplayWidth(": " + string(promptRunes[:cursor]))}}
		for i, command := range matches {
			rows = append(rows, overlayRow{
				runs:       []overlayRun{{text: command, style: stOverlay}},
				selectable: true,
				selected:   i == m.promptSel,
			})
		}
		return rows
	case overlayHelp:
		maxVis := maxInt(1, m.bodyRect().h-4)
		start := clampInt(m.helpScroll, 0, maxInt(0, len(helpLines)-maxVis))
		end := minInt(len(helpLines), start+maxVis)
		var rows []overlayRow
		for _, line := range helpLines[start:end] {
			rows = append(rows, textRow(line, stOverlay))
		}
		return rows
	case overlayClipboard:
		indices := m.clipboardFilteredIndices()
		if len(indices) == 0 && len(m.clipboard) == 0 && strings.TrimSpace(m.clipQuery) == "" {
			return []overlayRow{textRow("No clipboard entries", stMuted)}
		}
		var rows []overlayRow
		selPos := clampInt(m.clipSel, 0, maxInt(0, len(indices)-1))
		for pos, rawIdx := range indices {
			item := strings.ReplaceAll(m.clipboard[rawIdx], "\n", " \u21b5 ")
			rows = append(rows, overlayRow{
				runs:       []overlayRun{{text: "[" + strconv.Itoa(rawIdx) + "] " + item, style: stOverlay}},
				selectable: true,
				selected:   pos == selPos,
				node:       "clip:" + strconv.Itoa(pos),
			})
		}
		return rows
	case overlayWorkbenchTree:
		// Workbench navigator: workspaces with tabs and optionally expanded
		// panes/floats. Clickable node index matches treeRows().
		var rows []overlayRow
		flat := m.treeRows()
		if len(flat) == 0 {
			return []overlayRow{textRow("no matching items", stMuted)}
		}
		sel := clampInt(m.treeSel, 0, len(flat)-1)
		lastSpace := -1
		for idx, item := range flat {
			if item.space != lastSpace && item.space >= 0 && item.space < len(m.spaces) {
				lastSpace = item.space
				ws := m.spaces[item.space]
				wsStyle := stMuted
				if item.space == m.space {
					wsStyle = stAccent
				}
				rows = append(rows, overlayRow{runs: []overlayRun{
					run(" "+wsIcon+" "+ws.name, wsStyle),
				}})
			}
			marker := "    "
			markerStyle := stMuted
			if idx == sel {
				marker = "  \u25b8 "
				markerStyle = stAccent
			}
			ws := m.spaces[item.space]
			var label string
			if item.floatID != "" {
				label = "    " + glyphFloat + " " + item.floatID
				if f := m.floatingByID(item.floatID); f != nil {
					label = "    " + glyphFloat + " " + m.paneTitle(f.pane)
				}
			} else if item.paneID != "" {
				label = "    \u2514 " + item.paneID
				if p := m.paneByID(item.paneID); p != nil {
					label = "    \u2514 " + m.paneTitle(p)
				}
			} else if item.tab >= 0 && item.tab < len(ws.tabs) {
				fold := "\u25b8 "
				if m.treeExpanded != nil && m.treeExpanded[m.treeTabKey(item.space, item.tab)] {
					fold = "\u25be "
				}
				label = fold + ws.tabs[item.tab].title
			}
			rows = append(rows, overlayRow{
				runs: []overlayRun{
					run(marker, markerStyle),
					run(label, stOverlay),
				},
				selectable: true,
				selected:   idx == sel,
				node:       "tree:" + strconv.Itoa(idx),
			})
		}
		return rows
	case overlayLog:
		// Bounded message log: newest at the bottom, the selected row carries a
		// marker. Clicking a row selects it; ↑/↓ scroll/select.
		if len(m.logLines) == 0 {
			return []overlayRow{textRow("no messages", stMuted)}
		}
		var rows []overlayRow
		// Keep the row width in sync with the overlay frame: the solver passes
		// the single InnerW every overlay row must fit.
		start, end := m.logWindow(logOverlayMaxRows)
		for index := start; index < end; index++ {
			marker := "  "
			markerStyle := stMuted
			if index == m.logSel {
				marker = "\u25b8 "
				markerStyle = stAccent
			}
			rows = append(rows, overlayRow{
				runs: []overlayRun{
					run(marker, markerStyle),
					run(sdk.Truncate(m.logLines[index], maxInt(1, innerW-2)), stOverlay),
				},
				selectable: true,
				selected:   index == m.logSel,
				node:       "log:" + strconv.Itoa(index),
			})
		}
		return rows
	case overlayFloatOverview:
		items := m.tabFloatings()
		if len(items) == 0 {
			return []overlayRow{
				textRow("No floating windows in this tab", stMuted),
				textRow("Press n to create a floating window", stMuted),
			}
		}
		sel := clampInt(m.floatSel, 0, len(items)-1)
		var rows []overlayRow
		for i, f := range items {
			selected := i == sel
			marker := "  "
			markerStyle := stMuted
			titleStyle := stOverlay
			if selected {
				marker = "\u25b8 "
				markerStyle = stAccent
				titleStyle = stAccent
			}
			stateText := "visible"
			stateStyle := stSuccess
			if f.collapsed {
				stateText = "hidden"
				stateStyle = stWarning
			}
			sizeText := strconv.Itoa(f.w) + "x" + strconv.Itoa(f.h)
			title := m.paneTitle(f.pane)
			if title == "" {
				title = f.title
			}
			label := fmt.Sprintf("[%d] %s", i+1, sdk.Truncate(title, maxInt(1, innerW-24)))
			rows = append(rows, overlayRow{
				runs: []overlayRun{
					run(marker, markerStyle),
					run(padRightStr(label, maxInt(1, innerW-18)), titleStyle),
					run(" "+padRightStr(stateText, 8), stateStyle),
					run(" "+sizeText, stMuted),
				},
				selectable: true,
				selected:   selected,
				node:       "float-ov:" + strconv.Itoa(i),
			})
		}
		return rows
	case overlayConnections:
		// Legacy system.open_connections table: one row per registered
		// endpoint showing its label/name, kind and health.
		var rows []overlayRow
		if len(m.connections) == 0 {
			return []overlayRow{textRow("no registered endpoints", stMuted)}
		}
		for i, conn := range m.connections {
			marker := "  "
			markerStyle := stMuted
			if i == m.connSel {
				marker = "\u25b8 "
				markerStyle = stAccent
			}
			label := conn.label
			if label == "" {
				label = conn.name
			}
			healthStyle := stMuted
			switch conn.health {
			case "ok":
				healthStyle = stSuccess
			case "unknown", "":
				healthStyle = stMuted
			default:
				healthStyle = stWarning
			}
			rows = append(rows, overlayRow{
				runs: []overlayRun{
					run(marker, markerStyle),
					run(glyphRunning, healthStyle),
					run(" "+label, stOverlay),
					run("  ("+conn.kind+" \u00b7 "+conn.health+")", stMuted),
				},
				selectable: true,
				node:       "connection:" + strconv.Itoa(i),
			})
		}
		return rows
	}
	return nil
}

func (m *model) createPromptPlaceholder(field int) string {
	switch field {
	case 1:
		command := createCommandDisplay(m.promptDefaults.command)
		if command == "" {
			return ""
		}
		return "[" + command + "]"
	case 2:
		return "[endpoint id or label]"
	case 3:
		return "[endpoint cwd]"
	case 4:
		if m.promptPublicTagList {
			return "[production, backend]"
		}
		return "[kind=task, agent=codex]"
	default:
		return ""
	}
}

func promptSuggestionItemName(item string) string {
	trimmed := strings.TrimRight(item, "/\\")
	if trimmed == "" {
		return item
	}
	if slash := strings.LastIndexAny(trimmed, "/\\"); slash >= 0 {
		trimmed = trimmed[slash+1:]
	}
	return trimmed + "/"
}

func (m *model) promptSuggestionLines() []string {
	lines := make([]string, 0, promptSuggestionVisibleRows+2)
	if title := strings.TrimSpace(m.promptSuggestionTitle); title != "" {
		lines = append(lines, "  "+title)
	}
	if len(m.promptSuggestions) == 0 {
		if m.promptSuggestionEmpty != "" {
			lines = append(lines, "  "+m.promptSuggestionEmpty)
		}
	} else {
		selected := clampInt(m.promptSuggestionSel, 0, len(m.promptSuggestions)-1)
		offset := promptSuggestionOffsetForSelection(m.promptSuggestionOffset, selected, len(m.promptSuggestions))
		end := minInt(len(m.promptSuggestions), offset+promptSuggestionVisibleRows)
		for index := offset; index < end; index++ {
			marker := "  "
			if m.promptSuggestionFocused && index == selected {
				marker = "▸ "
			}
			lines = append(lines, marker+"  "+promptSuggestionItemName(m.promptSuggestions[index]))
		}
		if offset > 0 || end < len(m.promptSuggestions) {
			lines = append(lines, fmt.Sprintf("  %d-%d/%d", offset+1, end, len(m.promptSuggestions)))
		}
	}
	return lines
}

func (m *model) promptSuggestionNodes(out *[]*sdk.Builder, sl SolvedLayout) {
	if sl.Popup == nil {
		return
	}
	lines := m.promptSuggestionLines()
	if len(lines) == 0 {
		return
	}
	popup := *sl.Popup
	// The completion dropdown is one opaque bordered panel.
	addFillBox(out, popup, overlaySurfaceStyle())
	borderStyle := stMuted
	if m.promptSuggestionFocused {
		borderStyle = stAccent
	}
	innerX, innerY, innerW, innerH := popup.x, popup.y, popup.w, popup.h
	if popup.w >= 4 && popup.h >= 3 {
		addSurfaceRun(out, popup.x, popup.y, "\u250c"+strings.Repeat("\u2500", popup.w-2)+"\u2510", borderStyle, "", false, popup.w)
		for row := 1; row < popup.h-1; row++ {
			addSurfaceRun(out, popup.x, popup.y+row, "\u2502", borderStyle, "", false, 1)
			addSurfaceRun(out, popup.x+popup.w-1, popup.y+row, "\u2502", borderStyle, "", false, 1)
		}
		addSurfaceRun(out, popup.x, popup.y+popup.h-1, "\u2514"+strings.Repeat("\u2500", popup.w-2)+"\u2518", borderStyle, "", false, popup.w)
		innerX, innerY, innerW, innerH = popup.x+1, popup.y+1, popup.w-2, popup.h-2
	}
	for index, line := range lines {
		if index >= innerH || innerY+index < 0 || innerY+index >= m.rows {
			continue
		}
		rowStyle := stMuted
		if strings.HasPrefix(line, "▸ ") {
			rowStyle = stSelectedRow
		}
		node := ""
		if m.promptSuggestionField >= 0 && len(m.promptSuggestions) > 0 {
			itemStart := 0
			if strings.TrimSpace(m.promptSuggestionTitle) != "" {
				itemStart = 1
			}
			if index >= itemStart && index < itemStart+minInt(promptSuggestionVisibleRows, len(m.promptSuggestions)) {
				selectedIndex := m.promptSuggestionOffset + index - itemStart
				if selectedIndex >= 0 && selectedIndex < len(m.promptSuggestions) {
					node = "prompt-suggestion:" + strconv.Itoa(selectedIndex)
				}
			}
		}
		display := padRightStr(sdk.Truncate(line, innerW), innerW)
		addSurfaceRun(out, innerX, innerY+index, display, rowStyle, node, node != "", innerW)
	}
}

func (m *model) overlayScrollBadge() string {
	switch m.overlay {
	case overlayPicker:
		if m.pickerEndpointsOpen {
			n := len(m.filteredPickerEndpoints())
			if n > 0 {
				return fmt.Sprintf(" %d/%d ", clampInt(m.pickerEndpointSel, 0, n-1)+1, n)
			}
			return ""
		}
		if m.pickerTagsOpen {
			n := len(m.pickerTagOptions())
			if n > 0 {
				return fmt.Sprintf(" %d/%d ", clampInt(m.pickerTagSel, 0, n-1)+1, n)
			}
			return ""
		}
		n := len(m.pickerRowsFor(m.pickerTabNameReadonly()))
		if n > 0 {
			return fmt.Sprintf(" %d/%d ", clampInt(m.picker, 0, n-1)+1, n)
		}
	case overlayTerminalPool:
		if n := len(m.poolTerminals()); n > 0 {
			return fmt.Sprintf(" %d/%d ", clampInt(m.poolSel, 0, n-1)+1, n)
		}
	case overlayHelp:
		if n := len(helpLines); n > 0 {
			return fmt.Sprintf(" shortcuts %d/%d ", clampInt(m.helpScroll, 0, n-1)+1, n)
		}
	case overlayLog:
		if n := len(m.logLines); n > 0 {
			return fmt.Sprintf(" %d/%d ", clampInt(m.logSel, 0, n-1)+1, n)
		}
	case overlayConnections:
		if n := len(m.connections); n > 0 {
			return fmt.Sprintf(" %d/%d ", clampInt(m.connSel, 0, n-1)+1, n)
		}
	case overlayClipboard:
		if n := len(m.clipboardFilteredIndices()); n > 0 {
			return fmt.Sprintf(" %d/%d ", clampInt(m.clipSel, 0, n-1)+1, n)
		}
	case overlayWorkbenchTree:
		if n := len(m.treeRows()); n > 0 {
			return fmt.Sprintf(" %d/%d ", clampInt(m.treeSel, 0, n-1)+1, n)
		}
	case overlayFloatOverview:
		if n := len(m.tabFloatings()); n > 0 {
			return fmt.Sprintf(" %d/%d ", clampInt(m.floatSel, 0, n-1)+1, n)
		}
	}
	return ""
}

func (m *model) overlayNodes(out *[]*sdk.Builder, sl SolvedLayout) {
	if sl.Overlay == nil {
		return
	}
	title, _, _ := m.overlayFrameSpec()
	ov := sl.Overlay
	rows := ov.Rows
	frame := stAccent
	if m.overlay == overlayPicker {
		// The picker's title/frame sits on the raised overlay surface; the old
		// panel-border token (#3b2f63) was nearly invisible there. Muted keeps
		// it readable without competing with the accent rows.
		frame = stMuted
	}
	x, y := ov.FrameRect.x, ov.FrameRect.y
	width, height := ov.FrameRect.w, ov.FrameRect.h
	innerW := ov.InnerW
	// Clicking outside a modal dialog dismisses it (backdrop hit box covers
	// body only, leaving footer untouched). Inside the frame, overlay:frame
	// absorbs stray clicks and captures wheel events for modal scrolling.
	if !m.overlayHidesShellBackground() && sl.Body.w > 0 && sl.Body.h > 0 {
		*out = append(*out, sdk.Box().ID("overlay:backdrop").
			Pos(sl.Body.x, sl.Body.y).Width(sl.Body.w).Height(sl.Body.h).Input("mouse", "wheel"))
	}
	// An overlay is one opaque panel exactly as large as its frame. There is
	// deliberately no extra gutter around the frame: a one-cell surface ring
	// made the modal look like a coloured block spilling over the app. The
	// border and title runs are declared after the fill and keep their own
	// foreground styles.
	addFillBox(out, ov.FrameRect, overlaySurfaceStyle())
	*out = append(*out, sdk.Box().ID("overlay:frame").
		Pos(x, y).Width(width).Height(height).Input("mouse", "wheel"))
	titleText := " " + title + " "
	escHint := " esc "
	titleW := sdk.DisplayWidth(titleText)
	escW := sdk.DisplayWidth(escHint)
	if width >= 3 && 3+titleW <= width {
		mid := width - 3 - titleW
		if mid >= escW+2 {
			leftTop := "\u250c\u2500" + titleText + strings.Repeat("\u2500", mid-escW-1)
			leftW := sdk.DisplayWidth(leftTop)
			addSurfaceRun(out, x, y, leftTop, frame, "", false, leftW)
			addSurfaceRun(out, x+leftW, y, escHint, stMuted, "overlay:esc", true, escW)
			addSurfaceRun(out, x+leftW+escW, y, "\u2500\u2510", frame, "", false, 2)
		} else {
			top := "\u250c\u2500" + titleText + strings.Repeat("\u2500", mid) + "\u2510"
			addSurfaceRun(out, x, y, top, frame, "", false, 0)
		}
	} else {
		top := "\u250c" + strings.Repeat("\u2500", maxInt(0, width-2)) + "\u2510"
		addSurfaceRun(out, x, y, top, frame, "", false, 0)
	}
	for row := 1; row < height-1; row++ {
		addSurfaceRun(out, x, y+row, "\u2502", frame, "", false, 1)
		addSurfaceRun(out, x+width-1, y+row, "\u2502", frame, "", false, 1)
	}
	bottom := "\u2514" + strings.Repeat("\u2500", maxInt(0, width-2)) + "\u2518"
	if badge := m.overlayScrollBadge(); badge != "" {
		bw := sdk.DisplayWidth(badge)
		if width >= bw+4 {
			bottom = "\u2514" + strings.Repeat("\u2500", width-3-bw) + badge + "\u2500\u2518"
		}
	}
	addSurfaceRun(out, x, y+height-1, bottom, frame, "", false, 0)
	listW := innerW
	splitPane := m.isSplitPaneOverlay() && innerW >= 48
	if splitPane {
		listW = m.overlaySplitLeftWidth(innerW)
		divX := x + 1 + listW
		divNode := ""
		if m.overlay == overlayClipboard {
			divNode = "clip:divider"
		}
		addSurfaceRun(out, divX, y, "\u252c", frame, "", false, 1)
		for row := 1; row < height-1; row++ {
			addSurfaceRun(out, divX, y+row, "\u2502", frame, divNode, divNode != "", 1)
		}
		addSurfaceRun(out, divX, y+height-1, "\u2534", frame, "", false, 1)
		detailX := divX + 2
		detailW := maxInt(1, (x+width-1)-detailX)
		detailLines := m.overlayDetailLines(detailW)
		for i, dl := range detailLines {
			if i >= height-2 {
				break
			}
			addSurfaceRun(out, detailX, y+1+i, sdk.Truncate(dl.text, detailW), dl.style, "", false, detailW)
		}
	}
	listTopOffset := 0
	if (m.overlay == overlayClipboard || m.overlay == overlayWorkbenchTree) && height > 4 {
		q := m.clipQuery
		if m.overlay == overlayWorkbenchTree {
			q = m.treeQuery
		}
		if q != "" || m.overlay == overlayClipboard {
			addSurfaceRun(out, x+1, y+1, sdk.Truncate("\u2315 /"+q, listW), stAccent, "", false, listW)
			listTopOffset = 1
		}
	}
	selectable := 0
	for index, row := range rows {
		if index+listTopOffset >= height-2 {
			break
		}
		selected := row.selected
		if row.selectable {
			if !selected {
				switch m.overlay {
				case overlayClipboard:
					selected = selectable == m.clipSel
				case overlayConnections:
					selected = selectable == m.connSel
				case overlayWorkbenchTree:
					selected = selectable == m.treeSel
				case overlayLog:
					start, _ := m.logWindow(logOverlayMaxRows)
					selected = start+selectable == m.logSel
				}
			}
			selectable++
		}
		node := row.node
		if node == "" && row.tabs {
			node = ""
		}
		if node == "" && row.selectable {
			switch m.overlay {
			case overlayPrompt:
				node = "prompt:" + strconv.Itoa(selectable-1)
			}
		}
		runs := row.runs
		if selected {
			runs = overlaySelectedRuns(runs)
		}
		rx := x + 1
		runStart := 0
		for _, run := range runs {
			width := sdk.DisplayWidth(run.text)
			if width <= 0 || rx >= x+1+listW {
				continue
			}
			text := run.text
			if rx+width > x+1+listW {
				text = sdk.Truncate(text, x+1+listW-rx)
				width = sdk.DisplayWidth(text)
			}
			boxWidth := width
			runNode := run.node
			if runNode == "" {
				runNode = node
			}
			cursorInRun := row.cursor && row.cursorCol >= runStart && row.cursorCol <= runStart+width
			cursorLocal := 0
			if cursorInRun {
				col := row.cursorCol
				if col < runStart {
					col = runStart
				}
				if col > runStart+width {
					col = runStart + width
				}
				cursorLocal = col - runStart
				// The kernel clips a cursor at the last cell of its box. Keep one
				// trailing cell available so an end-of-input caret sits after the
				// final rune instead of on top of it.
				if cursorLocal == width && rx+boxWidth < x+1+listW {
					boxWidth++
				}
				m.cursor = &cursorPos{x: rx + cursorLocal, y: y + 1 + listTopOffset + index}
			}
			box := sdk.Text(text).Pos(rx, y+1+listTopOffset+index).Width(boxWidth).Height(1).Style(surfaceTint(run.style))
			if cursorInRun {
				box.Cursor(0, cursorLocal, "bar")
			}
			if runNode != "" {
				box.ID(runNode).Input("mouse")
			}
			*out = append(*out, box)
			rx += boxWidth
			runStart += width
		}
	}
}

// overlaySelectedRuns recolors the prompt rows (which carry no per-column
// colors) with the accent selection style; picker rows already render their
// own selected marker.
func overlaySelectedRuns(runs []overlayRun) []overlayRun {
	out := make([]overlayRun, len(runs))
	for i, run := range runs {
		if run.style == stOverlay {
			run.style = stAccent
		}
		out[i] = run
	}
	return out
}
