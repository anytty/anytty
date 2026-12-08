// Command v3shell is a Go replica of the legacy v3 TUI (the surface
// framework under tui/ on main) with the default recommended configuration
// (profile coralline-candy, tui/docs/tui-v3.recommended.yaml).
//
// The reference is the validated Python replica
// (clients/tui/examples/python-shell/v3ui.py + tui2sdk.widgets.chrome); this
// program keeps the same program-side state machine and pixel geometry on the
// Go SDK (clients/tui/sdk + sdk/app) and passes the same v3 golden suite.
//
// This file is the presentation policy: every style string, glyph, scene
// badge and footer action table, copied from the recommended yaml.
package main

import "strings"

// ---------------------------------------------------------------- palette
//
// coralline-candy tokens (tui-v3.recommended.yaml) as explicit style strings.
// Declared as vars so theme presets / config overrides can update them via
// applyThemePreset / refreshThemeStyles while keeping dark coralline-candy as
// the default.
var (
	colorFG        = "#f8f4ff"
	colorPrimary   = "#f0abfc"
	colorSecondary = "#3b2f63"
	colorBG        = "#070611"
	colorStatusBG  = "#17132a"
	// colorWindowBG is the interior of a floating window or modal. It is the
	// terminal-native black, not a theme surface: on a dark terminal the
	// window then matches the emulator's own background instead of showing a
	// purple-grey theme block. The border/title foregrounds still come from
	// the theme; only the panel background is neutral black.
	colorWindowBG     = "#000000"
	colorOverlayBG    = "#261b44"
	colorMuted        = "#9ca3c9"
	colorSuccess      = "#86efac"
	colorWarning      = "#fde68a"
	colorDanger       = "#fb7185"
	colorInfo         = "#7dd3fc"
	colorTabInactive  = "#261b44"
	colorTabInactiveF = "#c4b5fd"
	colorCreateBG     = "#fde68a"
	colorCreateFG     = "#1b1230"
	colorWSFG         = "#1b1230"
	// footer-key-* mixed tokens (ansiForStyleToken + mixHostColor, same
	// rounding as the old renderer).
	colorFooterFloat = "#bcbdfc"
	colorFooterCopy  = "#83e5c8"
	colorFooterPick  = "#fc9a87"
	colorFooterGlob  = "#f5c0d4"
	// colorExtentPlaceholder is the legacy `extent_placeholder_style` token
	// (#3b2f63): the dim dot that fills a frozen copy window which is shorter
	// than its pane. It is intentionally its own name even though the
	// recommended yaml reuses the secondary surface color.
	colorExtentPlaceholder = "#3b2f63"
)

// style builds an explicit style string ("fg:...;bg:...;bold").
func style(fg, bg string, attrs ...string) string {
	out := ""
	add := func(part string) {
		if part == "" {
			return
		}
		if out != "" {
			out += ";"
		}
		out += part
	}
	if fg != "" {
		add("fg:" + fg)
	}
	if bg != "" {
		add("bg:" + bg)
	}
	for _, attr := range attrs {
		add(attr)
	}
	return out
}

var (
	stWSL        = style(colorPrimary, colorBG)
	stWSBody     = style(colorWSFG, colorPrimary, "bold")
	stWSR        = style(colorPrimary, colorSecondary)
	stTabL       = style(colorSecondary, colorPrimary)
	stTabBody    = style(colorWSFG, colorPrimary, "bold")
	stTabR       = style(colorPrimary, colorSecondary)
	stTabSpace   = style(colorFG, colorSecondary)
	stTabClose   = style(colorDanger, colorSecondary)
	stITabL      = style(colorSecondary, colorTabInactive)
	stITabBody   = style(colorTabInactiveF, colorTabInactive, "bold")
	stITabR      = style(colorTabInactive, colorSecondary)
	stITabSpace  = style(colorTabInactiveF, colorSecondary)
	stITabClose  = style(colorMuted, colorSecondary)
	stCreateL    = style(colorSecondary, colorCreateBG)
	stCreateBody = style(colorCreateFG, colorCreateBG, "bold")
	stCreateR    = style(colorCreateBG, colorBG)
	stHeaderFill = style(colorFG, colorBG)

	stAccent        = style(colorPrimary, "")
	stAccentGroup   = style(colorWSFG, colorPrimary, "bold")
	stPanelBorder   = style(colorSecondary, "")
	stInactiveGroup = style(colorTabInactiveF, colorSecondary, "bold")
	stMuted         = style(colorMuted, "")
	stSuccess       = style(colorSuccess, "")
	stWarning       = style(colorWarning, "")
	stDanger        = style(colorDanger, "")
	stDangerStrong  = style(colorDanger, "", "bold")
	stFooter        = style(colorMuted, "")
	stFooterAccent  = style(colorPrimary, "", "bold")

	stFooterKeyPane      = style(colorPrimary, "", "bold")
	stFooterKeyResize    = style(colorWarning, "", "bold")
	stFooterKeyTab       = style(colorInfo, "", "bold")
	stFooterKeyWorkspace = style(colorSuccess, "", "bold")
	stFooterKeyFloat     = style(colorFooterFloat, "", "bold")
	stFooterKeyCopy      = style(colorFooterCopy, "", "bold")
	stFooterKeyPicker    = style(colorFooterPick, "", "bold")
	stFooterKeyGlobal    = style(colorFooterGlob, "", "bold")
	stFooterInfo         = style(colorInfo, "")
	stFooterSuccess      = style(colorSuccess, "")
	stFooterDanger       = style(colorDanger, "")
	stFooterDangerStrong = style(colorDanger, "", "bold")
	stFooterFill         = style(colorFG, "")

	// Overlay body runs are foreground-only: the opaque panel surface comes
	// from the overlay's chrome.fill, so a run can never paint a saturated
	// block (or punch a hole) inside the modal.
	stOverlay = style(colorFG, "")
	// stEmptyCTA keeps foreground-only styling so empty-pane CTA text inherits
	// the pane background cleanly instead of painting a stray tinted strip.
	stEmptyCTA    = style(colorFG, "")
	stSelectedRow = style(colorFG, colorOverlayBG, "bold")
	stContent     = style(colorFG, "")
	// stPickerMatch is main's `picker-match`: the warning foreground in bold,
	// used to mark query matches in picker rows (no background).
	stPickerMatch = style(colorWarning, "", "bold")
	// stHistoryBorder is the legacy `history-border` token: the warning
	// foreground in bold. The old paneChromeStyle returned it whenever a panel's
	// content kind was copy-history (checked before Active), so a frozen
	// scrollback panel's frame stays in the copy warning color regardless of
	// whether the panel owns focus. Title/action glyphs keep their own accent.
	stHistoryBorder = style(colorWarning, "", "bold")
	// stOverflowStyle is the recommended `overflow_style` token (#9ca3c9): the
	// muted color of the ◂ ▸ ▴ ▾ content-clipping markers the legacy renderer
	// drew on a pane's border (render/content_overflow_marker.go).
	stOverflowStyle = style(colorMuted, "")
	// stExtentPlaceholder is the recommended `extent_placeholder_style` token
	// (#3b2f63): the dim dot that masks the pane behind a frozen copy window
	// shorter than the content area (render/content_viewport.go, the extent
	// dots the live surface uses when its size is smaller than the pane).
	stExtentPlaceholder = style(colorExtentPlaceholder, "")
)

const (
	// terminalPropContentOffset / terminalPropContentSize / terminalPropPlaceholder
	// are the program-declared terminal content-framing props (PROTOCOL §5): the
	// extent origin, its footprint size and the outside-footprint fill style. The
	// host passes them through to the terminal component untouched; they must stay
	// in sync with the component's PropContentOffset/PropContentSize/PropPlaceholder.
	terminalPropContentOffset = "content.offset"
	terminalPropContentSize   = "content.size"
	terminalPropPlaceholder   = "chrome.placeholder"
)

// ---------------------------------------------------------------- glyphs

var (
	wsIcon       = "\U000f0645" // nf-md-folder
	tabIcon      = "\u2387"     // ⎇
	tabClose     = "\U000f0156" // nf-md-close
	tabCreate    = "\U000f0415" // nf-md-plus
	edgeL        = "\ue0b6"
	edgeR        = "\ue0b0"
	edgeRoundR   = "\ue0b4"
	glyphLocked  = "\u25a0" // ■
	glyphUnlock  = "\u25a1" // □
	glyphZoom    = "\U000f004c"
	glyphSplitV  = "\ueb56"
	glyphSplitH  = "\ueb57"
	glyphClose   = "\U000f0156"
	glyphRunning = "\u25cf" // ●
	glyphCenter  = "\u25ce" // ◎
	glyphCollaps = "\u25be" // ▾
	glyphFloat       = "\U000f0e59"
	glyphFloatHidden = "\U000f00c4"
	glyphKeyLock     = "\U000f033e"
	glyphTerm        = "\uf489"
	glyphTabs    = "\U000f04e9"
	glyphPanes   = "\uebeb"
	glyphGutter  = "\u2503" // ┃
	// glyphLayoutAdjusted prefixes the pane title when the view-local content
	// layout is non-default (legacy paneChromeTerminalTitlePrefix / "◇ ").
	glyphLayoutAdjusted = "\u25c7" // ◇

	// Content-clipping markers (recommended yaml pane_glyphs.overflow_*): drawn
	// on the pane border when the frozen copy window is clipped.
	glyphOverflowLeft   = "\u25c2" // ◂
	glyphOverflowRight  = "\u25b8" // ▸
	glyphOverflowTop    = "\u25b4" // ▴
	glyphOverflowBottom = "\u25be" // ▾
	// extentPlaceholder marks the pane area a short frozen copy window does not
	// cover (recommended yaml pane_glyphs.extent_placeholder).
	extentPlaceholder = "\u00b7" // ·

	collapseHint = "Click to collapse"
)

// footerAction is one footer key group entry: the rendered label, its hit
// node (kept for parity with the reference; the old footer keys are hints),
// the canonical action id and the display key used by the color heuristic.
type footerAction struct {
	label string
	node  string
	id    string
	key   string
}

// sceneSpec is one footer scene: the mode badge (icon + label) and its action
// group, exactly the v3ui.py SCENES table.
type sceneSpec struct {
	icon    string
	label   string
	actions []footerAction
}

var scenes = map[string]sceneSpec{
	"live": {modeIconLive, "CTRL", []footerAction{
		{"P " + glyphPanes + " PANE", "f:ctrl-p", "menu.panel", "^P"},
		{"R \U000f0656 SIZE", "f:ctrl-r", "menu.resize", "^R"},
		{"O " + glyphFloat + " FLOAT", "f:ctrl-o", "menu.floating", "^O"},
		{"T " + glyphTabs + " TAB", "f:ctrl-t", "menu.tab", "^T"},
		{"W " + wsIcon + " WORKSPACE", "f:ctrl-w", "menu.workspace", "^W"},
		{"F " + modeIconPicker + " PICK", "f:ctrl-f", "terminal_picker.open", "^F"},
		{"\u21e7C \U000f0489 SELECT", "f:ctrl-shift-c", "copy.enter", "^C"},
		{"\u21e7H \U000f014c CLIPBOARD", "f:ctrl-shift-h", "menu.clipboard_history", "^H"},
		{"\u21e7V \U000f018f PASTE", "f:ctrl-shift-v", "clipboard.paste_system", "^V"},
		{"G \U000f0493 SYSTEM", "f:ctrl-g", "menu.system", "^G"},
	}},
	"pane": {modeIconPane, "PANE", []footerAction{
		{"X " + glyphClose + " CLOSE", "fs:pane:close", "panel.close", "x"},
		{"CTRL+D " + glyphSplitV + " VSPLIT", "fs:pane:split-h", "panel.split_right", "^D"},
		{"CTRL+E " + glyphSplitH + " HSPLIT", "fs:pane:split-v", "panel.split_down", "^E"},
		{"Z " + glyphZoom + " ZOOM", "fs:pane:zoom", "panel.toggle_zoom", "z"},
		{"H/L \U000f0734 FOCUS", "fs:pane:focus", "panel.focus_prev", "h"},
		{"D \U000f01b4 DETACH", "fs:pane:detach", "panel.detach", "d"},
		{"R \U000f0450 RECONNECT", "fs:pane:reconnect", "panel.reconnect", "r"},
		{"Q \U000f0688 KILL+CLOSE", "fs:pane:kill-close", "panel.kill_and_close", "q"},
	}},
	"resize": {modeIconResize, "SIZE", []footerAction{
		{"H/L/K/J SIZE", "fs:resize:left", "resize.left", "h"},
		{"S \U000f033e LOCK", "fs:resize:lock", "panel.size_lock", "s"},
		{"SPACE \U000f0636 LAYOUT", "fs:resize:layout", "resize.layout_toggle", "space"},
		{"R \U000f0450 RESET", "fs:resize:reset", "resize.layout_reset", "r"},
		{"= \U000f0555 BALANCE", "fs:resize:balance", "panel.balance", "="},
		{"0/$/^/B ALIGN", "fs:resize:align", "resize.align_left", "0"},
		{"m/|/_ CENTER", "fs:resize:center", "resize.center", "m"},
		{"A/S/W/D PAN", "fs:resize:pan", "resize.pan_left", "A"},
	}},
	"tab": {modeIconTab, "TAB", []footerAction{
		{"C " + tabCreate + " NEW", "fs:tab:new", "tab.create", "c"},
		{"N \U000f04ad NEXT", "fs:tab:next", "tab.next", "n"},
		{"P \U000f04ae PREV", "fs:tab:prev", "tab.previous", "p"},
		{"1-9 " + glyphTabs + " JUMP", "", "tab.jump.1", "1"},
		{"R \U000f0455 RENAME", "fs:tab:rename", "tab.rename", "r"},
		{"X " + glyphClose + " CLOSE", "fs:tab:close", "tab.close", "x"},
	}},
	"workspace": {wsIcon, "WORKSPACE", []footerAction{
		{"C " + tabCreate + " NEW", "fs:ws:new", "workspace.create", "c"},
		{"N \U000f04ad NEXT", "fs:ws:next", "workspace.next", "n"},
		{"P \U000f04ae PREV", "fs:ws:prev", "workspace.previous", "p"},
		{"R \U000f0455 RENAME", "fs:ws:rename", "workspace.rename", "r"},
		{"X \U000f0688 DELETE", "fs:ws:delete", "workspace.delete", "x"},
		{"T " + wsIcon + " TREE", "fs:ws:tree", "system.open_workbench_tree", "t"},
	}},
	"system": {modeIconSystem, "SYSTEM", []footerAction{
		{"P " + glyphTerm + " TERMINALS", "fs:sys:terminals", "system.open_terminal_pool", "p"},
		{"E \U000f0337 CONNECTIONS", "fs:sys:connections", "system.open_connections", "e"},
		{"W " + wsIcon + " TREE", "fs:sys:tree", "system.open_workbench_tree", "w"},
		{"O \uF4B5 COMMAND", "fs:sys:prompt", "system.open_prompt", "o"},
		{"H \U000f0636 HEADER", "fs:sys:header", "system.toggle_header", "h"},
		{"F \U000f0635 FOOTER", "fs:sys:footer", "system.toggle_footer", "f"},
		{"G LOGS", "fs:sys:logs", "system.open_logs", "g"},
		{"? " + modeIconHelp + " HELP", "fs:sys:help", "menu.help", "?"},
		{"Q \U000f0688 QUIT", "fs:sys:quit", "system.quit", "q"},
	}},
	"floating": {glyphFloat, "FLOAT", []footerAction{
		{"N \U000f0415 NEW", "fs:float:new", "floating.new", "n"},
		{"O " + glyphFloat + " OVERVIEW", "fs:float:overview", "floating.overview", "o"},
		{"1-9 " + glyphTabs + " SUMMON", "", "floating.summon.1", "1"},
		{"F " + modeIconPicker + " PICK", "fs:float:pick", "system.open_terminal_picker", "f"},
		{"X " + glyphClose + " CLOSE", "fs:float:close", "floating.close", "x"},
		{"Z \U000f0615 HIDE", "fs:float:collapse", "floating.collapse", "z"},
	}},
	"terminal-picker": {modeIconPicker, "PICK", []footerAction{
		{"\u2190/\u2192 ENDPOINT", "", "terminal_picker.endpoint_previous", "\u2190"},
		{"\u21e7\u2190/\u2192 STATUS", "", "terminal_picker.status_next", "\u2190"},
		{"\u2191/\u2193 SELECT", "", "terminal_picker.select_previous", "\u2191"},
		{"^O ENDPOINTS", "", "terminal_picker.endpoints", "^O"},
		{"^T TAGS", "", "terminal_picker.tags", "^T"},
		{"ENTER \U000f02fa ATTACH", "", "terminal_picker.attach", "enter"},
		{"TAB " + glyphSplitV + " SPLIT", "", "terminal_picker.split", "tab"},
		{"^E \U000f03eb RENAME", "", "terminal_picker.edit", "^E"},
		{"^K \U000f0688 KILL", "", "terminal_picker.kill", "^K"},
		{"^X " + glyphClose + " REMOVE", "", "terminal_picker.delete", "^X"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"terminal-picker-tags": {modeIconPicker, "TAGS", []footerAction{
		{"\u2191/\u2193 SELECT", "", "terminal_picker.select_previous", "\u2191"},
		{"SPACE \U000f0636 TOGGLE", "", "terminal_picker.tag_toggle", "space"},
		{"^T DONE", "", "terminal_picker.tags", "^T"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"terminal-picker-endpoints": {modeIconPicker, "ENDPOINTS", []footerAction{
		{"\u2191/\u2193 SELECT", "", "terminal_picker.select_previous", "\u2191"},
		{"ENTER CHOOSE", "", "terminal_picker.endpoint_select", "enter"},
		{"^O DONE", "", "terminal_picker.endpoints", "^O"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"terminal-pool": {modeIconPicker, "POOL", []footerAction{
		{"ENTER \U000f02fa ATTACH", "", "terminal_pool.attach", "enter"},
		{"^T " + glyphTabs + " TAB", "", "terminal_pool.attach_tab", "^T"},
		{"^O " + glyphFloat + " FLOAT", "", "terminal_pool.attach_float", "^O"},
		{"^R \U000f0450 RESTART", "", "terminal_pool.restart", "^R"},
		{"^E \U000f03eb RENAME", "", "terminal_pool.edit", "^E"},
		{"^K \U000f0688 KILL", "", "terminal_pool.kill", "^K"},
		{"^X " + glyphClose + " REMOVE", "", "terminal_pool.delete", "^X"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"prompt": {modeIconPrompt, "", []footerAction{
		{"ENTER \U000f0627 RUN", "", "prompt.submit", "enter"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"help": {"", "", nil},
	"connections": {modeIconSystem, "CONNECTIONS", []footerAction{
		{"\u2191/\u2193 SELECT", "", "connections.select_previous", "\u2191"},
		{"ENTER \U000f0337 TEST/PAIR", "", "connections.test", "enter"},
		{"R \U000f0450 RECONNECT", "", "connections.reconnect", "r"},
		{"SPACE \U000f0a1a SYNC", "", "connections.sync", "space"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"copy": {modeIconCopy, "COPY", []footerAction{
		{"PGUP \U000f005d OLDER", "fs:copy:older", "copy.request_older", "PgUp"},
		{"PGDN \U000f0045 NEWER", "fs:copy:newer", "copy.request_newer", "PgDn"},
		{"SPACE \U000f018f MARK", "fs:copy:mark", "copy.mark", "space"},
		{"Y \U000f018f COPY", "fs:copy:copy", "copy.copy_selection", "y"},
		{"/ \U000f0349 SEARCH", "fs:copy:search", "copy.search_start", "/"},
		{"G \U000f005e OLDEST", "fs:copy:oldest", "copy.oldest", "g"},
		{"ESC BACK", "fs:copy:exit", "shortcut.exit", "Esc"},
	}},
	"clipboard": {modeIconCopy, "CLIPBOARD", []footerAction{
		{"\u2191/\u2193 SELECT", "", "clipboard_history.select_previous", "\u2191"},
		{"ENTER \U000f0192 PASTE", "", "clipboard_history.paste", "enter"},
		{"^N " + tabCreate + " NEW", "", "clipboard_history.new", "^N"},
		{"^E \U000f03eb EDIT", "", "clipboard_history.edit", "^E"},
		{"^X " + glyphClose + " DELETE", "", "clipboard_history.delete", "^X"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"workbench-tree": {wsIcon, "WORKBENCH", []footerAction{
		{"\u2191/\u2193 SELECT", "", "workbench_tree.select_previous", "\u2191"},
		{"\u2190/\u2192 FOLD", "", "workbench_tree.toggle", "\u2192"},
		{"ENTER \U000f03cc OPEN", "", "workbench_tree.open", "enter"},
		{"^N " + tabCreate + " NEW", "", "workbench_tree.new", "^N"},
		{"^R \U000f03eb RENAME", "", "workbench_tree.rename", "^R"},
		{"^X " + glyphClose + " DELETE", "", "workbench_tree.delete", "^X"},
		{"^D \U000f01b4 DETACH", "", "workbench_tree.detach", "^D"},
		{"^Z " + glyphZoom + " ZOOM", "", "workbench_tree.zoom", "^Z"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"log": {modeIconSystem, "LOG", []footerAction{
		{"\u2191/\u2193 SCROLL", "", "log.select_previous", "\u2191"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
	"float-overview": {glyphFloat, "FLOATS", []footerAction{
		{"\u2191/\u2193 SELECT", "", "floating.select_previous", "\u2191"},
		{"ENTER \U000f03cc OPEN", "", "floating.summon", "enter"},
		{"1-9 " + glyphTabs + " SUMMON", "", "floating.summon.1", "1"},
		{"S \U000f0616 SHOW ALL", "", "floating.show_all", "s"},
		{"C \U000f0615 HIDE ALL", "", "floating.hide_all", "c"},
		{"X " + glyphClose + " CLOSE", "", "floating.close", "x"},
		{"ESC BACK", "", "shortcut.exit", "Esc"},
	}},
}

var (
	modeIconLive   = "\U000f030c"
	modeIconCopy   = "\U000f018f"
	modeIconPane   = "\uebeb"
	modeIconResize = "\U000f0656"
	modeIconPicker = "\U000f0c7c"
	modeIconPrompt = "\U000f0627"
	modeIconHelp   = "\U000f02d6"
	modeIconTab    = "\U000f04e9"
	modeIconSystem = "\U000f0493"
)

// shortcutActionStyles is the yaml shortcuts.actions style override table.
var shortcutActionStyles = map[string]string{
	"menu.panel":             "footer-key-pane",
	"menu.resize":            "footer-key-resize",
	"menu.system":            "footer-key-global",
	"menu.floating":          "footer-key-float",
	"menu.tab":               "footer-key-tab",
	"menu.workspace":         "footer-key-workspace",
	"menu.copy":              "footer-key-copy",
	"menu.terminal_picker":   "footer-key-picker",
	"menu.terminal_pool":     "footer-key-picker",
	"menu.connections":       "info",
	"menu.workbench_tree":    "footer-key-workspace",
	"menu.prompt":            "footer-key-global",
	"menu.help":              "footer-key-tab",
	"system.toggle_header":   "info",
	"system.toggle_footer":   "success",
	"system.quit":            "danger-strong",
	"panel.close":              "danger",
	"floating.close":           "danger",
	"tab.close":                "danger",
	"workspace.delete":         "danger",
	"terminal_picker.kill":     "danger-strong",
	"terminal_picker.delete":   "danger",
	"terminal_pool.kill":       "danger-strong",
	"terminal_pool.delete":     "danger",
	"workbench_tree.delete":    "danger",
	"clipboard_history.delete": "danger",
	"panel.kill":               "danger-strong",
	"panel.kill_and_close":   "danger-strong",
	"clipboard.paste_latest": "success",
	"clipboard.paste_system": "info",
	"menu.clipboard_history": "footer-key-copy",
}

var footerStyleTokens = map[string]string{
	"footer-accent":        stFooterAccent,
	"footer-key-pane":      stFooterKeyPane,
	"footer-key-resize":    stFooterKeyResize,
	"footer-key-tab":       stFooterKeyTab,
	"footer-key-workspace": stFooterKeyWorkspace,
	"footer-key-float":     stFooterKeyFloat,
	"footer-key-copy":      stFooterKeyCopy,
	"footer-key-picker":    stFooterKeyPicker,
	"footer-key-global":    stFooterKeyGlobal,
	"info":                 stFooterInfo,
	"success":              stFooterSuccess,
	"warning":              stWarning,
	"danger":               stFooterDanger,
	"danger-strong":        stFooterDangerStrong,
}

// modeStyles is the yaml footer.modes per-scene badge token; unlisted scenes
// fall back to footer-accent, exactly like the old renderer.
var modeStyles = map[string]string{
	"live":                      "footer-accent",
	"copy":                      "footer-key-copy",
	"clipboard":                 "footer-key-copy",
	"pane":                      "footer-key-pane",
	"resize":                    "footer-key-resize",
	"terminal-picker":           "footer-key-picker",
	"terminal-picker-endpoints": "footer-key-picker",
	"terminal-picker-tags":      "footer-key-picker",
	"terminal-pool":             "footer-key-picker",
	"workbench-tree":            "footer-key-workspace",
	"float-overview":            "footer-key-float",
}

// footerFallbackStyle is the old footerActionKeyStyle() heuristic on the raw
// key + label text (v3ui.py footer_fallback_style).
func footerFallbackStyle(key, label string) string {
	upper := strings.ToUpper(key + " " + label)
	has := func(needle string) bool { return strings.Contains(upper, needle) }
	switch {
	case has("X") || has("KILL"):
		return stFooterKeyPicker
	case has("W") || has("WORKSPACE"):
		return stFooterKeyWorkspace
	case has("F") || has("PICK"):
		return stFooterKeyPicker
	case has("O") || has("FLOAT"):
		return stFooterKeyFloat
	case has("V") || has("COPY"):
		return stFooterKeyCopy
	case has("G") || has("GLOBAL"):
		return stFooterKeyGlobal
	case has("R") || has("RESIZE") || has("SIZE"):
		return stFooterKeyResize
	case has("P") || has("PANE"):
		return stFooterKeyPane
	case has("T") || has("TAB") || has("TREE"):
		return stFooterKeyTab
	}
	return stFooterAccent
}

// footerActionStyle is the old resolution chain: yaml override -> scene
// default (StatusAccent/StatusWarning) -> footerActionDisplayStyle -> the
// heuristic above.
func footerActionStyle(a footerAction) string {
	if token, ok := shortcutActionStyles[a.id]; ok {
		if value, ok := footerStyleTokens[token]; ok {
			return value
		}
	}
	return footerFallbackStyle(a.key, a.label)
}

// promptCommands is the prompt scene's command catalog. The first 9 entries
// keep their historical order (pinned by command-palette tests).
var promptCommands = []string{
	"split row", "split col", "close pane", "kill pane", "new tab",
	"close tab", "help", "logs", "quit",
	"restart pane", "detach pane", "reconnect pane", "take owner", "zoom pane", "balance panes",
	"next tab", "prev tab", "rename tab",
	"new workspace", "delete workspace", "next workspace", "prev workspace", "rename workspace",
	"new float", "show floats", "toggle header", "toggle footer", "lock shortcuts",
	"picker", "connections", "workbench", "clipboard", "copy",
}

// helpLines is the help overlay body (v3ui.py HELP_LINES, extended with the
// RESIZE and COPY scenes the replica implements). The footer hint bar stays a
// curated subset pinned to the Python reference golden; the `?` overlay is the
// canonical full shortcut list, so every key that has no footer slot is listed
// here, matching the legacy buildHelpContent rule that enumerates all
// configured bindings per scene.
var helpLines = []string{
	"全局 (global)",
	"  Ctrl-P PANE   Ctrl-R RESIZE   Ctrl-O FLOAT",
	"  Ctrl-T TAB    Ctrl-W WORKSPACE Ctrl-F PICK",
	"  Ctrl-G SYSTEM \u21e7C copy \u21e7H clipboard \u21e7V paste",
	"  Ctrl-Alt-1..5 tab jump  双击前缀键透传到 PTY",
	"PANE",
	"  x/w close  % / Ctrl-D vsplit  \" / Ctrl-E hsplit",
	"  h/l/j/n/N focus  a owner  s lock  z zoom  b balance",
	"  t/R restart  d detach  r reconnect  k/X kill  q k+c",
	"RESIZE",
	"  h/l/k/j \u8c03\u6574 \u00b12   H/L/K/J \u00b16   s \u9501\u5c3a\u5bf8   space \u5207\u5206\u65b9\u5411",
	"  0/$ \u5de6\u53f3\u5bf9\u9f50   ^/B \u4e0a\u4e0b\u5bf9\u9f50   m \u5c45\u4e2d   |/_ \u5355\u8f74\u5c45\u4e2d",
	"  A/S/W/D \u6216 shift+\u65b9\u5411 \u5e73\u79fb   M \u5185\u5bb9\u6a21\u5f0f   r \u91cd\u7f6e   = \u5e73\u8861",
	"FLOAT (Ctrl-O)",
	"  n new  o overview  f pick  x close  z/m hide  v all",
	"  c center  = fit  s auto-fit  a owner  1-9 summon",
	"  h/j/k/l move  H/J/K/L / ,.;/ resize",
	"TAB / WORKSPACE",
	"  c create  n/p/[/] next/prev  r rename  1-9 jump",
	"  x close  k/X kill tab  t/f/s workbench tree",
	"COPY",
	"  j/k \u79fb\u52a8  space \u6807\u8bb0  y \u590d\u5236  enter \u590d\u5236\u5e76\u9000\u51fa",
	"  / \u641c\u7d22  tab \u6a21\u5f0f  n/N \u4e0a\u4e0b\u5339\u914d  u/d \u534a\u9875",
	"  PgUp/PgDn \u7ffb\u9875  g \u6700\u8001  G \u56de\u5230live  H \u526a\u8d34\u677f  p/P \u7c98\u8d34",
	"PICKER / POOL",
	"  \u2190/\u2192 endpoint  Shift+\u2190/\u2192 status  Ctrl-T tags",
	"  Ctrl-O endpoints  Ctrl-E rename  Ctrl-K kill  Ctrl-X del",
	"  POOL: ^T new tab  ^O new float  ^R restart  ^N create",
	"CLIPBOARD / WORKBENCH / CONNECTIONS",
	"  CLIP: Enter paste  ^N new  ^E edit  ^X del  type filter",
	"  TREE: \u2190/\u2192 fold  Enter jump  ^N new  ^R rename  ^X del",
	"  CONN: Enter/t test or pair  r reconnect  Space sync",
	"SYSTEM (Ctrl-G)",
	"  p/m/t pool  e connections  w tree  o/: command",
	"  h header  f footer  l keylock  g logs  ? help  q quit",
	"LOGS / \u6d88\u606f\u65e5\u5fd7",
	"  g \u6216 :logs \u6253\u5f00 \u00b7 \u2191/\u2193/PgUp/PgDn \u6eda\u52a8 \u00b7 \u4e0a\u9650 200 \u884c",
	"\u2191/\u2193/PgUp/PgDn \u6eda\u52a8 \u00b7 esc/q \u5173\u95ed \u00b7 Ctrl-Q \u9000\u51fa",
}
