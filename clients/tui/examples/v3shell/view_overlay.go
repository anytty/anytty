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

// floatSurfaceStyle is the solid surface of a floating window. It is the
// footer/chrome tone (#17132a), the same one the user preferred before the
// overlay tone was tried: a subtle raised dark, not the terminal default.
func floatSurfaceStyle() string { return "bg:" + colorStatusBG }

// overlaySurfaceStyle is the raised panel of a modal (picker, prompt,
// suggestions). It is one step lighter than a float (#261b44) so a picker
// opened on top of a float reads as its own layer instead of blending into it.
func overlaySurfaceStyle() string { return "bg:" + colorOverlayBG }

// addScrimBox declares a colour-only dim layer over r. The host blends every
// cell beneath it toward colorBG, keeping the app's glyphs and geometry so a
// float/picker does not sit directly on the app's black code blocks or colour
// bands. It is a Pos subtree, so it composites after the app placements but
// before the floats/overlays declared after it.
func addScrimBox(out *[]*sdk.Builder, r rect) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	*out = append(*out, sdk.Box().Pos(r.x, r.y).Width(r.w).Height(r.h).Props(map[string]string{
		"chrome.fill":       "scrim:" + colorBG + ":82",
		"chrome.fill.glyph": "space",
	}))
}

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
				node:       "picker:" + strconv.Itoa(index),
			})
		}
		return rows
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
		matches := m.promptMatches()
		promptRunes := []rune(m.prompt)
		cursor := clampInt(m.promptCursor, 0, len(promptRunes))
		rows := []overlayRow{{runs: []overlayRun{run(": "+m.prompt, stOverlay)}, cursor: true, cursorCol: sdk.DisplayWidth(": " + string(promptRunes[:cursor]))}}
		for _, command := range matches {
			rows = append(rows, overlayRow{runs: []overlayRun{{text: command, style: stOverlay}}, selectable: true})
		}
		return rows
	case overlayHelp:
		var rows []overlayRow
		for _, line := range helpLines {
			rows = append(rows, textRow(line, stOverlay))
		}
		return rows
	case overlayClipboard:
		var rows []overlayRow
		for i, item := range m.clipboard {
			rows = append(rows, overlayRow{
				runs:       []overlayRun{{text: "[" + strconv.Itoa(i) + "] " + item, style: stOverlay}},
				selectable: true,
			})
		}
		return rows
	case overlayWorkbenchTree:
		// Legacy system.open_workbench_tree navigator: every workspace with
		// its tabs. Header rows are muted; tab rows are selectable and their
		// node index matches treeRows() (the selection space).
		var rows []overlayRow
		selectable := 0
		for si, ws := range m.spaces {
			style := stMuted
			if si == m.space {
				style = stAccent
			}
			rows = append(rows, overlayRow{runs: []overlayRun{
				run(" "+wsIcon+" "+ws.name, style),
			}})
			for _, tab := range ws.tabs {
				marker := "    "
				markerStyle := stMuted
				if selectable == m.treeSel {
					marker = "  \u25b8 "
					markerStyle = stAccent
				}
				rows = append(rows, overlayRow{
					runs: []overlayRun{
						run(marker, markerStyle),
						run("\u2022 "+tab.title, stOverlay),
					},
					selectable: true,
					node:       "tree:" + strconv.Itoa(selectable),
				})
				selectable++
			}
		}
		if len(rows) == 0 {
			return []overlayRow{textRow("no workspaces", stMuted)}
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
				node:       "log:" + strconv.Itoa(index),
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
	// The completion dropdown is one opaque panel: the single fill uses the
	// same raised surface as every other modal, not the app background (which
	// would let code-block colours show through the dropdown).
	addFillBox(out, popup, overlaySurfaceStyle())
	for index, line := range lines {
		if popup.y+index < 0 || popup.y+index >= m.rows {
			continue
		}
		style := stMuted
		if index >= 0 && strings.HasPrefix(line, "▸ ") {
			style = stAccent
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
		addSurfaceRun(out, popup.x, popup.y+index, sdk.Truncate(line, popup.w), style, node, node != "", popup.w)
	}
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
	// An overlay is one opaque panel, including one gutter cell outside the
	// frame. The surface is the raised overlay tone, not the app background:
	// chrome.fill=keep preserved the app's code-block colours inside and
	// around the border, which read as black blocks at the modal's edges. The
	// border and title runs are declared after the fill and keep their own
	// foreground styles.
	addFillBox(out, expandClip(ov.FrameRect, 1, rect{0, 0, m.cols, m.rows}), overlaySurfaceStyle())
	titleText := " " + title + " "
	top := "\u250c" + strings.Repeat("\u2500", maxInt(0, width-2)) + "\u2510"
	if width >= 3 && 3+sdk.DisplayWidth(titleText) <= width {
		top = "\u250c\u2500" + titleText + strings.Repeat("\u2500", width-3-sdk.DisplayWidth(titleText)) + "\u2510"
	}
	addSurfaceRun(out, x, y, top, frame, "", false, 0)
	for row := 1; row < height-1; row++ {
		addSurfaceRun(out, x, y+row, "\u2502", frame, "", false, 1)
		addSurfaceRun(out, x+width-1, y+row, "\u2502", frame, "", false, 1)
	}
	addSurfaceRun(out, x, y+height-1, "\u2514"+strings.Repeat("\u2500", maxInt(0, width-2))+"\u2518", frame, "", false, 0)
	selectable := 0
	for index, row := range rows {
		if index >= height-2 {
			break
		}
		selected := false
		if row.selectable {
			switch m.overlay {
			case overlayPicker:
				selected = selectable == m.picker
			case overlayPrompt:
				selected = selectable == m.promptSel
			case overlayClipboard:
				selected = selectable == m.clipSel
			case overlayConnections:
				selected = selectable == m.connSel
			case overlayWorkbenchTree:
				selected = selectable == m.treeSel
			case overlayLog:
				// The rows are a window over logLines, so the selectable
				// counter is an offset from the window start, not an absolute
				// log index.
				start, _ := m.logWindow(logOverlayMaxRows)
				selected = start+selectable == m.logSel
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
			if width <= 0 || rx >= x+1+innerW {
				continue
			}
			text := run.text
			if rx+width > x+1+innerW {
				text = sdk.Truncate(text, x+1+innerW-rx)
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
				if cursorLocal == width && rx+boxWidth < x+1+innerW {
					boxWidth++
				}
				m.cursor = &cursorPos{x: rx + cursorLocal, y: y + 1 + index}
			}
			box := sdk.Text(text).Pos(rx, y+1+index).Width(boxWidth).Height(1).Style(surfaceTint(run.style))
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
