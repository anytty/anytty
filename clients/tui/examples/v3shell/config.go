package main

import (
	"encoding/json"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// shellConfig captures user-configurable v3shell appearance and interaction
// settings loaded from -config (YAML or JSON) and ANYTTY_TUI_* environment
// variables.
type shellConfig struct {
	Theme                       string            `yaml:"theme" json:"theme"`
	IconMode                    string            `yaml:"icon_mode" json:"icon_mode"`
	PanelPresentation           string            `yaml:"panel_presentation" json:"panel_presentation"`
	DimInactivePanels           *bool             `yaml:"dim_inactive_panels" json:"dim_inactive_panels"`
	StickyPrefixTimeoutMs       int               `yaml:"sticky_prefix_timeout_ms" json:"sticky_prefix_timeout_ms"`
	ShortcutPassthroughMs       int               `yaml:"shortcut_passthrough_interval_ms" json:"shortcut_passthrough_interval_ms"`
	Colors                      map[string]string `yaml:"colors" json:"colors"`
	Shortcuts                   map[string]string `yaml:"shortcuts" json:"shortcuts"`
}

func loadShellConfig(path string) shellConfig {
	var cfg shellConfig
	if path == "" {
		path = strings.TrimSpace(os.Getenv("ANYTTY_TUI_CONFIG"))
	}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 {
			trimmed := strings.TrimSpace(string(raw))
			if strings.HasPrefix(trimmed, "{") {
				_ = json.Unmarshal(raw, &cfg)
			} else {
				_ = yaml.Unmarshal(raw, &cfg)
			}
		}
	}
	if v := strings.TrimSpace(os.Getenv("ANYTTY_TUI_THEME")); v != "" {
		cfg.Theme = v
	}
	if v := strings.TrimSpace(os.Getenv("ANYTTY_TUI_ICONS")); v != "" {
		cfg.IconMode = v
	}
	if v := strings.TrimSpace(os.Getenv("ANYTTY_TUI_PRESENTATION")); v != "" {
		cfg.PanelPresentation = v
	}
	return cfg
}

func (m *model) applyShellConfig(cfg shellConfig) {
	if cfg.Theme != "" {
		applyThemePreset(cfg.Theme)
	}
	if len(cfg.Colors) > 0 {
		applyColorOverrides(cfg.Colors)
	}
	if cfg.IconMode != "" {
		applyIconMode(cfg.IconMode)
	}
	if cfg.PanelPresentation == "split-line" || cfg.PanelPresentation == "card" {
		m.presentation = cfg.PanelPresentation
	}
	if cfg.DimInactivePanels != nil {
		m.dimInactivePanels = *cfg.DimInactivePanels
	}
	if cfg.StickyPrefixTimeoutMs > 0 {
		m.stickyTimeout = time.Duration(cfg.StickyPrefixTimeoutMs) * time.Millisecond
	} else if cfg.StickyPrefixTimeoutMs < 0 {
		m.stickyTimeout = 0
	}
	if cfg.ShortcutPassthroughMs > 0 {
		m.passthroughWindow = time.Duration(cfg.ShortcutPassthroughMs) * time.Millisecond
	}
	if len(cfg.Shortcuts) > 0 {
		if m.shortcutRemap == nil {
			m.shortcutRemap = map[string]string{}
		}
		for k, v := range cfg.Shortcuts {
			k = strings.TrimSpace(strings.ToLower(k))
			v = strings.TrimSpace(strings.ToLower(v))
			if k != "" && v != "" {
				m.shortcutRemap[k] = v
			}
		}
	}
}

func applyThemePreset(name string) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "light":
		colorFG = "#1e1b2e"
		colorPrimary = "#9333ea"
		colorSecondary = "#cbd5e1"
		colorBG = "#f8fafc"
		colorStatusBG = "#e2e8f0"
		colorWindowBG = "#ffffff"
		colorOverlayBG = "#e2e8f0"
		colorMuted = "#64748b"
		colorSuccess = "#16a34a"
		colorWarning = "#d97706"
		colorDanger = "#e11d48"
		colorInfo = "#0284c7"
		colorTabInactive = "#e2e8f0"
		colorTabInactiveF = "#475569"
		colorCreateBG = "#fbbf24"
		colorCreateFG = "#1e1b2e"
		colorWSFG = "#ffffff"
		colorFooterFloat = "#6366f1"
		colorFooterCopy = "#0d9488"
		colorFooterPick = "#ea580c"
		colorFooterGlob = "#db2777"
		colorExtentPlaceholder = "#cbd5e1"
	default: // "coralline-candy" / "dark"
		colorFG = "#f8f4ff"
		colorPrimary = "#f0abfc"
		colorSecondary = "#3b2f63"
		colorBG = "#070611"
		colorStatusBG = "#17132a"
		colorWindowBG = "#000000"
		colorOverlayBG = "#261b44"
		colorMuted = "#9ca3c9"
		colorSuccess = "#86efac"
		colorWarning = "#fde68a"
		colorDanger = "#fb7185"
		colorInfo = "#7dd3fc"
		colorTabInactive = "#261b44"
		colorTabInactiveF = "#c4b5fd"
		colorCreateBG = "#fde68a"
		colorCreateFG = "#1b1230"
		colorWSFG = "#1b1230"
		colorFooterFloat = "#bcbdfc"
		colorFooterCopy = "#83e5c8"
		colorFooterPick = "#fc9a87"
		colorFooterGlob = "#f5c0d4"
		colorExtentPlaceholder = "#3b2f63"
	}
	refreshThemeStyles()
}

func applyColorOverrides(overrides map[string]string) {
	for k, v := range overrides {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "fg", "foreground":
			colorFG = v
		case "primary", "accent":
			colorPrimary = v
		case "secondary", "border":
			colorSecondary = v
		case "bg", "background":
			colorBG = v
		case "status_bg":
			colorStatusBG = v
		case "window_bg":
			colorWindowBG = v
		case "overlay_bg":
			colorOverlayBG = v
		case "muted":
			colorMuted = v
		case "success":
			colorSuccess = v
		case "warning":
			colorWarning = v
		case "danger":
			colorDanger = v
		case "info":
			colorInfo = v
		}
	}
	refreshThemeStyles()
}

func refreshThemeStyles() {
	stWSL = style(colorPrimary, colorBG)
	stWSBody = style(colorWSFG, colorPrimary, "bold")
	stWSR = style(colorPrimary, colorSecondary)
	stTabL = style(colorSecondary, colorPrimary)
	stTabBody = style(colorWSFG, colorPrimary, "bold")
	stTabR = style(colorPrimary, colorSecondary)
	stTabSpace = style(colorFG, colorSecondary)
	stTabClose = style(colorDanger, colorSecondary)
	stITabL = style(colorSecondary, colorTabInactive)
	stITabBody = style(colorTabInactiveF, colorTabInactive, "bold")
	stITabR = style(colorTabInactive, colorSecondary)
	stITabSpace = style(colorTabInactiveF, colorSecondary)
	stITabClose = style(colorMuted, colorSecondary)
	stCreateL = style(colorSecondary, colorCreateBG)
	stCreateBody = style(colorCreateFG, colorCreateBG, "bold")
	stCreateR = style(colorCreateBG, colorBG)
	stHeaderFill = style(colorFG, colorBG)

	stAccent = style(colorPrimary, "")
	stAccentGroup = style(colorWSFG, colorPrimary, "bold")
	stPanelBorder = style(colorSecondary, "")
	stInactiveGroup = style(colorTabInactiveF, colorSecondary, "bold")
	stMuted = style(colorMuted, "")
	stSuccess = style(colorSuccess, "")
	stWarning = style(colorWarning, "")
	stDanger = style(colorDanger, "")
	stDangerStrong = style(colorDanger, "", "bold")
	stFooter = style(colorMuted, "")
	stFooterAccent = style(colorPrimary, "", "bold")

	stFooterKeyPane = style(colorPrimary, "", "bold")
	stFooterKeyResize = style(colorWarning, "", "bold")
	stFooterKeyTab = style(colorInfo, "", "bold")
	stFooterKeyWorkspace = style(colorSuccess, "", "bold")
	stFooterKeyFloat = style(colorFooterFloat, "", "bold")
	stFooterKeyCopy = style(colorFooterCopy, "", "bold")
	stFooterKeyPicker = style(colorFooterPick, "", "bold")
	stFooterKeyGlobal = style(colorFooterGlob, "", "bold")
	stFooterInfo = style(colorInfo, "")
	stFooterSuccess = style(colorSuccess, "")
	stFooterDanger = style(colorDanger, "")
	stFooterDangerStrong = style(colorDanger, "", "bold")
	stFooterFill = style(colorFG, "")

	stOverlay = style(colorFG, "")
	stEmptyCTA = style(colorFG, "")
	stSelectedRow = style(colorFG, colorOverlayBG, "bold")
	stContent = style(colorFG, "")
	stPickerMatch = style(colorWarning, "", "bold")
	stHistoryBorder = style(colorWarning, "", "bold")
	stOverflowStyle = style(colorMuted, "")
	stExtentPlaceholder = style(colorExtentPlaceholder, "")

	footerStyleTokens["footer-accent"] = stFooterAccent
	footerStyleTokens["footer-key-pane"] = stFooterKeyPane
	footerStyleTokens["footer-key-resize"] = stFooterKeyResize
	footerStyleTokens["footer-key-tab"] = stFooterKeyTab
	footerStyleTokens["footer-key-workspace"] = stFooterKeyWorkspace
	footerStyleTokens["footer-key-float"] = stFooterKeyFloat
	footerStyleTokens["footer-key-copy"] = stFooterKeyCopy
	footerStyleTokens["footer-key-picker"] = stFooterKeyPicker
	footerStyleTokens["footer-key-global"] = stFooterKeyGlobal
	footerStyleTokens["info"] = stFooterInfo
	footerStyleTokens["success"] = stFooterSuccess
	footerStyleTokens["warning"] = stWarning
	footerStyleTokens["danger"] = stFooterDanger
	footerStyleTokens["danger-strong"] = stFooterDangerStrong
}

func applyIconMode(mode string) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "ascii":
		wsIcon = "W"
		tabIcon = "#"
		tabClose = "x"
		tabCreate = "+"
		edgeL = "["
		edgeR = ">"
		edgeRoundR = "]"
		glyphLocked = "#"
		glyphUnlock = "-"
		glyphZoom = "^"
		glyphSplitV = "|"
		glyphSplitH = "-"
		glyphClose = "x"
		glyphRunning = "*"
		glyphCenter = "@"
		glyphCollaps = "v"
		glyphFloat = "F"
		glyphFloatHidden = "H"
		glyphKeyLock = "L"
		glyphTerm = "T"
		glyphTabs = "T"
		glyphPanes = "P"
		glyphGutter = "|"
		glyphLayoutAdjusted = "*"
		glyphOverflowLeft = "<"
		glyphOverflowRight = ">"
		glyphOverflowTop = "^"
		glyphOverflowBottom = "v"
		extentPlaceholder = "."
		modeIconLive = ">"
		modeIconCopy = "C"
		modeIconPane = "P"
		modeIconResize = "R"
		modeIconPicker = "F"
		modeIconPrompt = ":"
		modeIconHelp = "?"
		modeIconTab = "T"
		modeIconSystem = "S"
	case "unicode":
		wsIcon = "\u25a3"
		tabIcon = "\u2387"
		tabClose = "\u00d7"
		tabCreate = "+"
		edgeL = "\u258c"
		edgeR = "\u25b8"
		edgeRoundR = "\u2590"
		glyphLocked = "\u25a0"
		glyphUnlock = "\u25a1"
		glyphZoom = "\u2922"
		glyphSplitV = "\u2502"
		glyphSplitH = "\u2500"
		glyphClose = "\u00d7"
		glyphRunning = "\u25cf"
		glyphCenter = "\u25ce"
		glyphCollaps = "\u25be"
		glyphFloat = "\u25a7"
		glyphFloatHidden = "\u25a8"
		glyphKeyLock = "\u25c6"
		glyphTerm = "\u25b8"
		glyphTabs = "\u25eb"
		glyphPanes = "\u25a6"
		glyphGutter = "\u2503"
		glyphLayoutAdjusted = "\u25c7"
		glyphOverflowLeft = "\u25c2"
		glyphOverflowRight = "\u25b8"
		glyphOverflowTop = "\u25b4"
		glyphOverflowBottom = "\u25be"
		extentPlaceholder = "\u00b7"
		modeIconLive = "\u25b8"
		modeIconCopy = "\u2398"
		modeIconPane = "\u25a6"
		modeIconResize = "\u21c4"
		modeIconPicker = "\u2315"
		modeIconPrompt = ":"
		modeIconHelp = "?"
		modeIconTab = "\u2387"
		modeIconSystem = "\u2699"
	default: // "nerdfont"
		wsIcon = "\U000f0645"
		tabIcon = "\u2387"
		tabClose = "\U000f0156"
		tabCreate = "\U000f0415"
		edgeL = "\ue0b6"
		edgeR = "\ue0b0"
		edgeRoundR = "\ue0b4"
		glyphLocked = "\u25a0"
		glyphUnlock = "\u25a1"
		glyphZoom = "\U000f004c"
		glyphSplitV = "\ueb56"
		glyphSplitH = "\ueb57"
		glyphClose = "\U000f0156"
		glyphRunning = "\u25cf"
		glyphCenter = "\u25ce"
		glyphCollaps = "\u25be"
		glyphFloat = "\U000f0e59"
		glyphFloatHidden = "\U000f00c4"
		glyphKeyLock = "\U000f033e"
		glyphTerm = "\uf489"
		glyphTabs = "\U000f04e9"
		glyphPanes = "\uebeb"
		glyphGutter = "\u2503"
		glyphLayoutAdjusted = "\u25c7"
		glyphOverflowLeft = "\u25c2"
		glyphOverflowRight = "\u25b8"
		glyphOverflowTop = "\u25b4"
		glyphOverflowBottom = "\u25be"
		extentPlaceholder = "\u00b7"
		modeIconLive = "\U000f030c"
		modeIconCopy = "\U000f018f"
		modeIconPane = "\uebeb"
		modeIconResize = "\U000f0656"
		modeIconPicker = "\U000f0c7c"
		modeIconPrompt = "\U000f0627"
		modeIconHelp = "\U000f02d6"
		modeIconTab = "\U000f04e9"
		modeIconSystem = "\U000f0493"
	}
}
