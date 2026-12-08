package render

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"
)

// Line is one styled horizontal text run at an absolute cell position. Y is
// a row, X is the starting column. Text is plain UTF-8; ANSI bytes are never
// embedded (the host renderer owns all escape output).
type Line struct {
	X     int
	Y     int
	Text  string
	Style Token
}

// Cell is one framebuffer cell. Text holds exactly one grapheme cluster
// (a single rune for ASCII, a whole cluster for emoji); Width is still
// reported for wide cells. The second half of a wide cluster is a
// Continuation cell with empty text.
type Cell struct {
	Text         string
	Width        int
	Continuation bool
	Style        Token
}

// Blank reports whether the cell carries no content or style.
func (c Cell) Blank() bool {
	return c.Text == "" && !c.Continuation && c.Style == ""
}

// Frame is a fixed-size cell grid plus a cursor. Blit styled lines into it,
// then call Bytes(prev) to obtain the minimal ANSI update for the TTY. The
// zero value is not usable; use NewFrame.
type Frame struct {
	cols  int
	rows  int
	cells []Cell

	cursorX       int
	cursorY       int
	cursorVisible bool
	cursorShape   string

	theme Theme
}

// ScrollRect identifies a panel content rectangle that may have moved
// vertically since the previous frame. The renderer uses it only when the rows
// inside the rectangle prove that they are a real scroll; ordinary frame diffs
// remain unchanged.
type ScrollRect struct {
	X, Y          int
	Width, Height int
}

// DeclaredScroll states that a panel's viewport content moved by DY rows since
// the previous frame. DY > 0 means the content moved DOWN (the terminal
// scrolled down / the user scrolled back in history), DY < 0 means it moved
// UP. Rect is the panel's content rectangle in absolute cells. Unlike the
// regionShift heuristic, a declaration is authoritative: the frame scrolls it
// and repaints the exposed rows without guessing from the cell contents.
type DeclaredScroll struct {
	Rect ScrollRect
	DY   int
}

// NewFrame allocates an empty cols×rows framebuffer with the default theme.
func NewFrame(cols, rows int) *Frame {
	if cols < 0 {
		cols = 0
	}
	if rows < 0 {
		rows = 0
	}
	return &Frame{
		cols:  cols,
		rows:  rows,
		cells: make([]Cell, cols*rows),
		theme: DefaultTheme(),
	}
}

// Reset clears the framebuffer for reuse. A size change replaces the cell
// storage; an unchanged size only clears the existing cells and cursor state.
// The theme is reset to the default, matching NewFrame.
func (f *Frame) Reset(cols, rows int) {
	if f == nil {
		return
	}
	if cols < 0 {
		cols = 0
	}
	if rows < 0 {
		rows = 0
	}
	if f.cols != cols || f.rows != rows {
		f.cols = cols
		f.rows = rows
		f.cells = make([]Cell, cols*rows)
	} else {
		f.Clear()
	}
	f.cursorX = 0
	f.cursorY = 0
	f.cursorVisible = false
	f.cursorShape = ""
	f.theme = DefaultTheme()
}

// Cols returns the grid width in cells.
func (f *Frame) Cols() int { return f.cols }

// Rows returns the grid height in rows.
func (f *Frame) Rows() int { return f.rows }

// SetTheme sets the palette used when resolving host-internal tokens.
// Program styles are explicit and ignore the palette entirely.
func (f *Frame) SetTheme(theme Theme) { f.theme = theme.WithFallback() }

// Theme returns the effective palette.
func (f *Frame) Theme() Theme { return f.theme.WithFallback() }

// Clear resets every cell and hides the cursor.
func (f *Frame) Clear() {
	for i := range f.cells {
		f.cells[i] = Cell{}
	}
	f.cursorVisible = false
	f.cursorShape = ""
}

// CellAt returns the cell at (x, y), or the zero Cell when out of bounds.
func (f *Frame) CellAt(x, y int) Cell {
	if f == nil || x < 0 || y < 0 || x >= f.cols || y >= f.rows {
		return Cell{}
	}
	return f.cells[y*f.cols+x]
}

// SetCursor places the visible cursor at the zero-based cell (x, y), clipped
// to the framebuffer. An empty framebuffer cannot carry a visible cursor.
func (f *Frame) SetCursor(x, y int) {
	if f == nil || f.cols <= 0 || f.rows <= 0 {
		if f != nil {
			f.cursorVisible = false
		}
		return
	}
	if x < 0 {
		x = 0
	} else if x >= f.cols {
		x = f.cols - 1
	}
	if y < 0 {
		y = 0
	} else if y >= f.rows {
		y = f.rows - 1
	}
	f.cursorX = x
	f.cursorY = y
	f.cursorVisible = true
}

// SetCursorShape selects the hardware cursor shape. An empty shape leaves the
// terminal's current/default shape unchanged; unknown values are ignored.
func (f *Frame) SetCursorShape(shape string) {
	if f == nil {
		return
	}
	switch shape {
	case "block", "underline", "bar":
		f.cursorShape = shape
	case "":
		f.cursorShape = ""
	}
}

// HideCursor hides the cursor.
func (f *Frame) HideCursor() { f.cursorVisible = false }

// Cursor returns the cursor position and visibility.
func (f *Frame) Cursor() (x, y int, visible bool) {
	return f.cursorX, f.cursorY, f.cursorVisible
}

// CursorShape returns the optional shape requested for the hardware cursor.
func (f *Frame) CursorShape() string {
	if f == nil {
		return ""
	}
	return f.cursorShape
}

// Blit draws lines in order; later lines overwrite earlier ones.
func (f *Frame) Blit(lines ...Line) {
	for _, line := range lines {
		f.BlitLine(line)
	}
}

// BlitLine draws one styled run at its absolute position. The run is clipped
// to the grid; a wide grapheme is dropped rather than split when only one of
// its two cells fits. Overwriting half of a wide grapheme clears the other
// half so the grid never contains orphaned continuation cells.
func (f *Frame) BlitLine(line Line) {
	if f == nil || line.Y < 0 || line.Y >= f.rows {
		return
	}
	text := VisibleText(line.Text)
	if simpleASCII(text) {
		f.blitASCII(line, text)
		return
	}
	x := line.X
	lastHead := -1
	g := uniseg.NewGraphemes(text)
	for g.Next() {
		clusterText := g.Str()
		clusterWidth := uniseg.StringWidth(clusterText)
		if clusterWidth == 0 {
			// Zero-width clusters never advance; glue them to the previous
			// head cell so combining marks survive a blit.
			if lastHead >= 0 {
				f.cells[lastHead].Text += clusterText
			}
			continue
		}
		if x >= f.cols {
			break
		}
		if x < 0 {
			x += clusterWidth
			lastHead = -1
			continue
		}
		if x+clusterWidth > f.cols {
			// A wide grapheme cannot be split across the right edge.
			break
		}
		head := line.Y*f.cols + x
		dest := f.cells[head]
		f.clearAt(x, line.Y)
		style := inheritBackground(line.Style, dest)
		if clusterWidth > 1 {
			f.clearAt(x+1, line.Y)
			f.cells[head] = Cell{Text: clusterText, Width: clusterWidth, Style: style}
			f.cells[head+1] = Cell{Continuation: true, Style: style}
		} else {
			f.cells[head] = Cell{Text: clusterText, Width: 1, Style: style}
		}
		lastHead = head
		x += clusterWidth
	}
}

func simpleASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			return false
		}
	}
	return true
}

func (f *Frame) blitASCII(line Line, text string) {
	x := line.X
	for i := 0; i < len(text); i++ {
		if x >= f.cols {
			break
		}
		if x < 0 {
			x++
			continue
		}
		idx := line.Y*f.cols + x
		dest := f.cells[idx]
		f.clearAt(x, line.Y)
		f.cells[idx] = Cell{Text: text[i : i+1], Width: 1, Style: inheritBackground(line.Style, dest)}
		x++
	}
}

// FillRect writes one blank cell per grid cell in the rectangle with the given
// style. Unlike BlitLine it never inherits the destination background: a
// surface fill must replace whatever is beneath it, otherwise the app's
// coloured blocks stay visible through the panel.
func (f *Frame) FillRect(x, y, width, height int, style Token) {
	if f == nil || width <= 0 || height <= 0 {
		return
	}
	x0, y0 := max(0, x), max(0, y)
	x1, y1 := min(f.cols, x+width), min(f.rows, y+height)
	for row := y0; row < y1; row++ {
		for col := x0; col < x1; col++ {
			idx := row*f.cols + col
			f.blankWidePartner(idx, col)
			f.cells[idx] = Cell{Text: " ", Width: 1, Style: style}
		}
	}
}

// blankWidePartner removes the other half of a wide grapheme when only one of
// its two cells is about to be rewritten by a rectangle fill. Leaving an
// orphaned head makes the terminal paint the app glyph (and its background)
// across the panel edge, while leaving an orphaned continuation makes the row
// render one cell early. The partner cell keeps its own style, so the app's
// colour band survives outside the fill instead of turning into a black hole.
func (f *Frame) blankWidePartner(idx, col int) {
	cell := f.cells[idx]
	if cell.Continuation && col > 0 {
		head := idx - 1
		f.cells[head] = Cell{Text: " ", Width: 1, Style: f.cells[head].Style}
		return
	}
	if cell.Width > 1 && col+1 < f.cols {
		cont := idx + 1
		f.cells[cont] = Cell{Text: " ", Width: 1, Style: f.cells[cont].Style}
	}
}

// ClearKeep replaces every cell in the rectangle with a blank that keeps the
// cell's existing style. A panel surface uses it to hide the glyphs beneath
// without painting a colour of its own: the panel's background is exactly the
// app's background, so it cannot read as a black block against it.
func (f *Frame) ClearKeep(x, y, width, height int) {
	if f == nil || width <= 0 || height <= 0 {
		return
	}
	x0, y0 := max(0, x), max(0, y)
	x1, y1 := min(f.cols, x+width), min(f.rows, y+height)
	for row := y0; row < y1; row++ {
		for col := x0; col < x1; col++ {
			idx := row*f.cols + col
			style := f.cells[idx].Style
			f.blankWidePartner(idx, col)
			f.cells[idx] = Cell{Text: " ", Width: 1, Style: style}
		}
	}
}

// ScrimRect blends every cell's foreground and background toward base by
// alpha (0..1) while keeping the glyphs and the attributes. Cells without an
// explicit background receive the base background, so the terminal default
// (black on most terminals) cannot punch through the scrim. Explicit hex,
// ansi:N / idx:N colours and raw SGR cells are blended; named host tokens are
// left alone because they belong to chrome, not to the app content.
func (f *Frame) ScrimRect(x, y, width, height int, base Token, alpha float64) {
	if f == nil || width <= 0 || height <= 0 || alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	baseStyle, ok := ParseStyle(string(base))
	if !ok || baseStyle.BG == "" {
		return
	}
	br, bg, bb, ok := scrimColorRGB(baseStyle.BG)
	if !ok {
		return
	}
	permille := int(alpha*1000 + 0.5)
	baseHex := hexRGB(br, bg, bb)
	theme := f.theme.WithFallback()
	fgFallback := ""
	if r, g, b, ok := scrimColorRGB(theme.Foreground); ok {
		fgFallback = hexRGB(blendChannel(r, br, permille), blendChannel(g, bg, permille), blendChannel(b, bb, permille))
	}
	x0, y0 := max(0, x), max(0, y)
	x1, y1 := min(f.cols, x+width), min(f.rows, y+height)
	for row := y0; row < y1; row++ {
		for col := x0; col < x1; col++ {
			cell := &f.cells[row*f.cols+col]
			style := string(cell.Style)
			switch {
			case style == "" || style == "default":
				st := Style{BG: baseHex, FG: fgFallback}
				cell.Style = Token(st.String())
			default:
				// Raw ansi: tokens carry their SGR parameters, often including a
				// background; ParseStyle would mistake the colon for the explicit
				// "fg:/bg:" syntax and silently drop the colours.
				if raw, rawOK := cell.Style.RawSGR(); rawOK {
					st, parsed := parseRawSGR(raw)
					if !parsed {
						continue
					}
					scrimStyle(&st, br, bg, bb, permille, baseHex)
					cell.Style = Token(st.String())
					continue
				}
				if st, explicit := ParseStyle(style); explicit {
					scrimStyle(&st, br, bg, bb, permille, baseHex)
					cell.Style = Token(st.String())
				}
				// A named host token is chrome (border, overlay, ...): leave it.
			}
		}
	}
}

func scrimStyle(st *Style, br, bg, bb, permille int, baseHex string) {
	if st.BG == "" {
		st.BG = baseHex
	} else if r, g, b, ok := scrimColorRGB(st.BG); ok {
		st.BG = hexRGB(blendChannel(r, br, permille), blendChannel(g, bg, permille), blendChannel(b, bb, permille))
	}
	if st.FG != "" {
		if r, g, b, ok := scrimColorRGB(st.FG); ok {
			st.FG = hexRGB(blendChannel(r, br, permille), blendChannel(g, bg, permille), blendChannel(b, bb, permille))
		}
	}
}

func blendChannel(value, base, permille int) int {
	return (value*(1000-permille) + base*permille + 500) / 1000
}

func hexRGB(r, g, b int) string {
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// scrimColorRGB resolves the colour spellings used by program styles and raw
// terminal SGR to RGB: #rrggbb, ansi:0..15 and idx:0..255 (xterm palette).
func scrimColorRGB(value string) (int, int, int, bool) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "#") && len(value) == 7 {
		r, err1 := strconv.ParseUint(value[1:3], 16, 8)
		g, err2 := strconv.ParseUint(value[3:5], 16, 8)
		b, err3 := strconv.ParseUint(value[5:7], 16, 8)
		if err1 == nil && err2 == nil && err3 == nil {
			return int(r), int(g), int(b), true
		}
	}
	for _, prefix := range []string{"ansi:", "idx:"} {
		if strings.HasPrefix(value, prefix) {
			index, err := strconv.Atoi(strings.TrimPrefix(value, prefix))
			if err == nil {
				return xtermRGB(index)
			}
		}
	}
	return 0, 0, 0, false
}

func xtermRGB(index int) (int, int, int, bool) {
	if index < 0 || index > 255 {
		return 0, 0, 0, false
	}
	ansi16 := [16][3]int{
		{0, 0, 0}, {128, 0, 0}, {0, 128, 0}, {128, 128, 0},
		{0, 0, 128}, {128, 0, 128}, {0, 128, 128}, {192, 192, 192},
		{128, 128, 128}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
		{0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
	}
	if index < 16 {
		c := ansi16[index]
		return c[0], c[1], c[2], true
	}
	if index < 232 {
		steps := [6]int{0, 95, 135, 175, 215, 255}
		n := index - 16
		return steps[n/36], steps[(n/6)%6], steps[n%6], true
	}
	gray := 8 + 10*(index-232)
	return gray, gray, gray, true
}

// parseRawSGR translates the raw SGR parameters of an ansi: token into the
// explicit style subset the framebuffer can blend. Unknown parameters are
// skipped; the parser returning false means the token carried no parameters.
func parseRawSGR(raw string) (Style, bool) {
	var st Style
	parts := strings.Split(strings.TrimSpace(raw), ";")
	seen := false
	for i := 0; i < len(parts); i++ {
		part := strings.TrimSpace(parts[i])
		if part == "" {
			continue
		}
		code, err := strconv.Atoi(part)
		if err != nil {
			continue
		}
		seen = true
		switch {
		case code == 0:
			st = Style{}
		case code == 1:
			st.Bold = true
		case code == 2:
			st.Dim = true
		case code == 3:
			st.Italic = true
		case code == 4:
			st.Underline = true
		case code == 5:
			st.Blink = true
		case code == 7:
			st.Reverse = true
		case code == 9:
			st.Strikethrough = true
		case code == 22:
			st.Bold, st.Dim = false, false
		case code == 23:
			st.Italic = false
		case code == 24:
			st.Underline = false
		case code == 25:
			st.Blink = false
		case code == 27:
			st.Reverse = false
		case code == 29:
			st.Strikethrough = false
		case code == 39:
			st.FG = ""
		case code == 49:
			st.BG = ""
		case code >= 30 && code <= 37:
			st.FG = "ansi:" + strconv.Itoa(code-30)
		case code >= 40 && code <= 47:
			st.BG = "ansi:" + strconv.Itoa(code-40)
		case code >= 90 && code <= 97:
			st.FG = "ansi:" + strconv.Itoa(code-90+8)
		case code >= 100 && code <= 107:
			st.BG = "ansi:" + strconv.Itoa(code-100+8)
		case code == 38 || code == 48:
			color, next, ok := parseSGRColor(parts, i)
			if !ok {
				continue
			}
			if code == 38 {
				st.FG = color
			} else {
				st.BG = color
			}
			i = next
		}
	}
	return st, seen
}

func parseSGRColor(parts []string, start int) (string, int, bool) {
	if start+1 >= len(parts) {
		return "", start, false
	}
	mode, err := strconv.Atoi(strings.TrimSpace(parts[start+1]))
	if err != nil {
		return "", start, false
	}
	switch mode {
	case 2:
		if start+4 >= len(parts) {
			return "", start, false
		}
		r, err1 := strconv.Atoi(strings.TrimSpace(parts[start+2]))
		g, err2 := strconv.Atoi(strings.TrimSpace(parts[start+3]))
		b, err3 := strconv.Atoi(strings.TrimSpace(parts[start+4]))
		if err1 != nil || err2 != nil || err3 != nil {
			return "", start, false
		}
		return hexRGB(r, g, b), start + 4, true
	case 5:
		if start+2 >= len(parts) {
			return "", start, false
		}
		index, err := strconv.Atoi(strings.TrimSpace(parts[start+2]))
		if err != nil || index < 0 || index > 255 {
			return "", start, false
		}
		return "idx:" + strconv.Itoa(index), start + 2, true
	}
	return "", start, false
}

// parseANSIBackground walks semicolon-separated SGR parameters (without the
// "ansi:" prefix) and returns the final explicit background SGR parameter
// sequence (16-color 40..47/100..107, 256-color 48;5;N, or truecolor
// 48;2;r;g;b). Extended foreground parameters (38;5;N, 38;2;r;g;b) are
// skipped properly so an index value of 48 never false-positives as a
// background code.
func parseANSIBackground(raw string) (string, bool) {
	raw = strings.TrimPrefix(raw, "ansi:")
	if raw == "" {
		return "", false
	}
	parts := strings.Split(raw, ";")
	var bg string
	hasBG := false
	for i := 0; i < len(parts); i++ {
		code, err := strconv.Atoi(parts[i])
		if err != nil {
			continue
		}
		switch {
		case code == 0 || code == 49:
			bg = ""
			hasBG = false
		case (code >= 40 && code <= 47) || (code >= 100 && code <= 107):
			bg = parts[i]
			hasBG = true
		case code == 38 || code == 58:
			// Extended foreground or underline color: skip sub-arguments.
			if i+1 < len(parts) {
				switch parts[i+1] {
				case "5":
					i += 2
				case "2":
					i += 4
				}
			}
		case code == 48:
			if i+1 < len(parts) {
				switch parts[i+1] {
				case "5":
					if i+2 < len(parts) {
						bg = "48;5;" + parts[i+2]
						hasBG = true
					}
					i += 2
				case "2":
					if i+4 < len(parts) {
						bg = "48;2;" + parts[i+2] + ";" + parts[i+3] + ";" + parts[i+4]
						hasBG = true
					}
					i += 4
				}
			}
		}
	}
	return bg, hasBG
}

// backgroundToken returns the destination's background as a token attribute
// ("bg:#rrggbb", "bg:idx:N", or "bg:ansi:N"), accepting both token backgrounds
// and raw ansi SGR backgrounds.
func backgroundToken(style string) string {
	for _, part := range strings.Split(style, ";") {
		if strings.HasPrefix(part, "bg:") && len(part) > 3 {
			return part
		}
	}
	if bg, ok := parseANSIBackground(style); ok {
		parts := strings.Split(bg, ";")
		if len(parts) == 5 && parts[0] == "48" && parts[1] == "2" {
			r, err1 := strconv.Atoi(parts[2])
			g, err2 := strconv.Atoi(parts[3])
			b, err3 := strconv.Atoi(parts[4])
			if err1 == nil && err2 == nil && err3 == nil {
				return fmt.Sprintf("bg:#%02x%02x%02x", r, g, b)
			}
		}
		if len(parts) == 3 && parts[0] == "48" && parts[1] == "5" {
			return "bg:idx:" + parts[2]
		}
		if len(parts) == 1 {
			if code, err := strconv.Atoi(parts[0]); err == nil {
				switch {
				case code >= 40 && code <= 47:
					return "bg:ansi:" + strconv.Itoa(code-40)
				case code >= 100 && code <= 107:
					return "bg:ansi:" + strconv.Itoa(code-100+8)
				}
			}
		}
	}
	return ""
}

// backgroundRGB turns a cell style's background into raw SGR parameters
// ("48;2;r;g;b", "48;5;N", or 16-color "40".."107"). It understands both token
// backgrounds and raw ansi tokens.
func backgroundRGB(style string) string {
	for _, part := range strings.Split(style, ";") {
		if strings.HasPrefix(part, "bg:#") && len(part) == 10 {
			r, err1 := strconv.ParseUint(part[4:6], 16, 8)
			g, err2 := strconv.ParseUint(part[6:8], 16, 8)
			b, err3 := strconv.ParseUint(part[8:10], 16, 8)
			if err1 == nil && err2 == nil && err3 == nil {
				return "48;2;" + strconv.Itoa(int(r)) + ";" + strconv.Itoa(int(g)) + ";" + strconv.Itoa(int(b))
			}
		}
		if strings.HasPrefix(part, "bg:idx:") {
			if n, err := strconv.Atoi(strings.TrimPrefix(part, "bg:idx:")); err == nil && n >= 0 && n <= 255 {
				return "48;5;" + strconv.Itoa(n)
			}
		}
		if strings.HasPrefix(part, "bg:ansi:") {
			if n, err := strconv.Atoi(strings.TrimPrefix(part, "bg:ansi:")); err == nil {
				if n >= 0 && n <= 7 {
					return strconv.Itoa(40 + n)
				}
				if n >= 8 && n <= 15 {
					return strconv.Itoa(100 + n - 8)
				}
			}
		}
	}
	if bg, ok := parseANSIBackground(style); ok {
		return bg
	}
	return ""
}

// inheritBackground keeps the destination cell's background when the source
// run names only a foreground. A run that does not set a background is
// transparent for the background in a terminal; without this merge it would
// reset the cell to the terminal default and punch a black hole in the panel
// surface painted underneath (the v3 FillStyle model).
func inheritBackground(style Token, dest Cell) Token {
	if strings.Contains(string(style), "bg:") {
		return style
	}
	// A terminal app's cell carries a raw SGR token ("ansi:..."), background
	// included. Appending a token attribute after it would make the raw
	// sequence invalid and the cell would lose its background (the black
	// blocks at the panel edge). If it already sets any explicit background
	// (16-color, 256-color, or truecolor), keep it intact; otherwise append
	// the destination background as raw SGR parameters.
	if strings.HasPrefix(string(style), "ansi:") {
		if _, hasBG := parseANSIBackground(string(style)); hasBG {
			return style
		}
		if rgb := backgroundRGB(string(dest.Style)); rgb != "" {
			return Token(string(style) + ";" + rgb)
		}
		return style
	}
	bg := backgroundToken(string(dest.Style))
	if bg == "" {
		return style
	}
	if style == "" || style == TokenDefault {
		// "default" is the reset token, not a colour: merging it with a bg
		// would produce an unparsable token ("default;bg:...") and the cell
		// would lose the surface. Treat it as transparent.
		return Token(bg)
	}
	return Token(string(style) + ";" + bg)
}

// BlitFrame copies src into f with its top-left corner at (x, y). Blank src
// cells overwrite (components are opaque), styled blanks keep their style,
// continuation halves are rebuilt at the destination and a wide grapheme that
// falls off any edge is dropped, never split. Out-of-bounds source columns
// are clipped.
func (f *Frame) BlitFrame(src *Frame, x, y int) {
	if f == nil || src == nil {
		return
	}
	for sy := 0; sy < src.rows; sy++ {
		dy := y + sy
		if dy < 0 || dy >= f.rows {
			continue
		}
		for sx := 0; sx < src.cols; sx++ {
			srcCell := src.cells[sy*src.cols+sx]
			if srcCell.Continuation {
				continue
			}
			dx := x + sx
			if dx >= f.cols {
				break
			}
			if dx < 0 {
				// A cell clipped on the left leaves nothing to draw; the
				// visible half of a wide head is still blanked so the layer
				// stays opaque.
				if srcCell.Width > 1 && dx+1 >= 0 && dx+1 < f.cols {
					f.clearAt(dx+1, dy)
				}
				continue
			}
			if srcCell.Text == "" && srcCell.Style == "" {
				f.clearAt(dx, dy)
				continue
			}
			f.clearAt(dx, dy)
			if srcCell.Width > 1 {
				if dx+1 >= f.cols {
					continue
				}
				f.clearAt(dx+1, dy)
				f.cells[dy*f.cols+dx] = Cell{Text: srcCell.Text, Width: srcCell.Width, Style: srcCell.Style}
				f.cells[dy*f.cols+dx+1] = Cell{Continuation: true, Style: srcCell.Style}
				continue
			}
			f.cells[dy*f.cols+dx] = Cell{Text: srcCell.Text, Width: 1, Style: srcCell.Style}
		}
	}
}

// clearAt empties one cell, cleaning up the partner cell of a wide grapheme:
// a continuation clears its head, a head clears its continuation.
func (f *Frame) clearAt(x, y int) {
	idx := y*f.cols + x
	if f.cells[idx].Continuation && x > 0 {
		f.cells[idx-1] = Cell{}
	}
	if f.cells[idx].Width > 1 && x+1 < f.cols {
		f.cells[idx+1] = Cell{}
	}
	f.cells[idx] = Cell{}
}

// Equal reports whether two frames have identical dimensions, cells and
// cursor state.
func (f *Frame) Equal(o *Frame) bool {
	if f == nil || o == nil {
		return f == o
	}
	if f.cols != o.cols || f.rows != o.rows {
		return false
	}
	if f.cursorX != o.cursorX || f.cursorY != o.cursorY || f.cursorVisible != o.cursorVisible || f.cursorShape != o.cursorShape {
		return false
	}
	for i := range f.cells {
		if f.cells[i] != o.cells[i] {
			return false
		}
	}
	return true
}

// Bytes returns the minimal ANSI update that turns prev into f. A nil prev
// (or a size change) yields a full repaint. When nothing changed — content,
// styles and cursor alike — it returns nil.
func (f *Frame) Bytes(prev *Frame) []byte {
	return f.bytes(prev, false, nil, true, nil)
}

// BytesWithoutPhysicalScroll emits a regular cell diff and never changes the
// terminal's scroll region. This is used for live PTY applications whose own
// full-screen redraw can resemble a translated viewport; moving the host
// terminal in that case would apply the same update twice.
func (f *Frame) BytesWithoutPhysicalScroll(prev *Frame) []byte {
	return f.bytes(prev, false, nil, false, nil)
}

// BytesWithoutPhysicalScrollSynchronized emits the live-terminal diff inside
// one DEC synchronized-output transaction. Live PTY applications redraw many
// rows at once; keeping the host's diff atomic prevents the terminal emulator
// from displaying each row while the redraw is still being written. It still
// never changes the terminal's scroll region.
func (f *Frame) BytesWithoutPhysicalScrollSynchronized(prev *Frame) []byte {
	return wrapSynchronizedOutput(f.BytesWithoutPhysicalScroll(prev))
}

// BytesWithSynchronizedScroll returns the same minimal update as Bytes, but
// wraps a physical scroll-region optimization in DEC synchronized output.
// This keeps a history viewport from briefly showing the intermediate state
// after CSI S/T and before its newly exposed row is painted.
func (f *Frame) BytesWithSynchronizedScroll(prev *Frame) []byte {
	return f.bytes(prev, true, nil, true, nil)
}

// BytesWithSynchronizedScrollRegions emits a diff that understands scrolling
// inside individual panel content rectangles. A partial-width panel is
// rewritten only within its content rect; a full-width rect uses the terminal
// scroll region and repaints its exposed row. Both paths are emitted as one
// synchronized update so no intermediate viewport is visible.
func (f *Frame) BytesWithSynchronizedScrollRegions(prev *Frame, regions []ScrollRect) []byte {
	return f.bytes(prev, true, regions, true, nil)
}

// BytesWithDeclaredScroll applies the host-declared viewport scrolls first and
// then diffs every cell outside them. Declared regions never take part in the
// regionShift heuristic: the declaration wins even when the same rows would
// also look like a translated viewport. Undeclared regions keep the heuristic
// fallback. The whole update is emitted as one synchronized transaction.
func (f *Frame) BytesWithDeclaredScroll(prev *Frame, scrolls []DeclaredScroll) []byte {
	return f.bytes(prev, true, nil, true, scrolls)
}

// BytesWithDeclaredScrollWithoutHeuristic is BytesWithDeclaredScroll with the
// regionShift fallback disabled for undeclared regions. It exists for frames
// that mix a host-owned history declaration with a live PTY panel: the
// declaration must still execute, but the live panel's own redraw must not be
// mistaken for a host scroll.
func (f *Frame) BytesWithDeclaredScrollWithoutHeuristic(prev *Frame, scrolls []DeclaredScroll) []byte {
	return f.bytes(prev, true, nil, false, scrolls)
}

type scrollRegionPlan struct {
	rect     ScrollRect
	dir      int // -1: current rows are previous rows shifted up; +1: down
	distance int
	physical bool
}

// declaredScrollPlan is a normalized DeclaredScroll. dir follows the heuristic
// convention (-1 = ScrollUpN, +1 = ScrollDownN) so both paths share one emitter.
type declaredScrollPlan struct {
	rect     ScrollRect
	dir      int
	distance int
	physical bool
}

func (f *Frame) bytes(prev *Frame, synchronizeScroll bool, regions []ScrollRect, allowPhysicalScroll bool, declared []DeclaredScroll) []byte {
	if f == nil {
		return nil
	}
	if prev == nil || prev.cols != f.cols || prev.rows != f.rows {
		return f.fullBytes()
	}
	declaredPlans := f.declaredScrollPlans(declared)
	var plans []scrollRegionPlan
	if allowPhysicalScroll {
		plans = f.scrollPlans(prev, regions, declaredPlans)
	}
	skipped := f.scrollSkipMask(plans, declaredPlans)
	var b []byte
	body := false
	synchronizedScroll := (len(plans) > 0 || len(declaredPlans) > 0) && synchronizeScroll
	if synchronizedScroll {
		b = append(b, BeginSynchronizedOutput...)
	}
	hide := func() {
		if body {
			return
		}
		b = append(b, HideCursor...)
		body = true
	}
	// Declarations run before any cell diff: the terminal moves the panel
	// content first, then only the newly exposed rows are painted. The rest of
	// the declared rect is excluded from the ordinary diff below.
	for _, plan := range declaredPlans {
		hide()
		b = f.appendDeclaredScroll(b, plan)
	}
	firstDiff, lastDiff := -1, -1
	for y := 0; y < f.rows; y++ {
		if f.rowChangedOutside(prev, y, skipped) {
			if firstDiff < 0 {
				firstDiff = y
			}
			lastDiff = y
		}
	}
	if firstDiff >= 0 {
		shifted := false
		// The whole-viewport heuristic must not run once a region is declared:
		// it would move the same content a second time.
		if len(declaredPlans) == 0 && allowPhysicalScroll && len(plans) == 0 && lastDiff-firstDiff >= 2 {
			if start, end, ok := f.shiftedUpWindow(prev); ok {
				if synchronizeScroll && !synchronizedScroll {
					b = append(b, BeginSynchronizedOutput...)
					synchronizedScroll = true
				}
				hide()
				b = append(b, ScrollRegion(start, end)...)
				b = append(b, CursorPosition(0, end)...)
				b = append(b, ScrollUp...)
				b = append(b, ResetScrollRegion...)
				b = append(b, CursorPosition(0, end)...)
				b = append(b, f.rowBytes(end)...)
				shifted = true
			} else if start, end, ok := f.shiftedDownWindow(prev); ok {
				if synchronizeScroll && !synchronizedScroll {
					b = append(b, BeginSynchronizedOutput...)
					synchronizedScroll = true
				}
				hide()
				b = append(b, ScrollRegion(start, end)...)
				b = append(b, CursorPosition(0, start)...)
				b = append(b, ScrollDown...)
				b = append(b, ResetScrollRegion...)
				b = append(b, CursorPosition(0, start)...)
				b = append(b, f.rowBytes(start)...)
				shifted = true
			}
		}
		if !shifted {
			hide()
			for y := firstDiff; y <= lastDiff; y++ {
				if !f.rowChangedOutside(prev, y, skipped) {
					continue
				}
				b = append(b, f.rowDiffBytes(prev, y, skipped)...)
			}
		}
	}
	for _, plan := range plans {
		hide()
		if plan.physical {
			b = f.appendPhysicalScroll(b, plan.rect, plan.dir, plan.distance)
			continue
		}
		for y := plan.rect.Y; y < plan.rect.Y+plan.rect.Height; y++ {
			b = append(b, CursorPosition(plan.rect.X, y)...)
			b = append(b, f.rowBytesRange(y, plan.rect.X, plan.rect.X+plan.rect.Width)...)
		}
	}
	cursorMoved := f.cursorVisible != prev.cursorVisible ||
		(f.cursorVisible && (f.cursorX != prev.cursorX || f.cursorY != prev.cursorY))
	cursorShapeChanged := f.cursorVisible && f.cursorShape != prev.cursorShape
	if !body && !cursorMoved && !cursorShapeChanged {
		return nil
	}
	if f.cursorVisible {
		b = append(b, cursorShapeBytes(f.cursorShape)...)
		b = append(b, CursorPosition(f.cursorX, f.cursorY)...)
		b = append(b, ShowCursor...)
	} else if prev.cursorVisible && !body {
		b = append(b, HideCursor...)
	}
	if synchronizedScroll {
		b = append(b, EndSynchronizedOutput...)
	}
	return b
}

// appendDeclaredScroll applies one normalized declaration. A full-width rect
// uses the terminal's scroll region and repaints every exposed row. A
// partial-width rect cannot be scrolled without moving the neighbouring panels,
// so all of its rows are repainted instead; the declaration still suppresses
// the ordinary diff for those cells.
func (f *Frame) appendDeclaredScroll(b []byte, plan declaredScrollPlan) []byte {
	if plan.physical {
		return f.appendPhysicalScroll(b, plan.rect, plan.dir, plan.distance)
	}
	for y := plan.rect.Y; y < plan.rect.Y+plan.rect.Height; y++ {
		b = append(b, CursorPosition(plan.rect.X, y)...)
		b = append(b, f.rowBytesRange(y, plan.rect.X, plan.rect.X+plan.rect.Width)...)
	}
	return b
}

// appendPhysicalScroll emits a scroll-region transaction and repaints every
// row the scroll exposed. P0-D: after CSI nS/T the exposed rows hold stale or
// blank cells that the scroll region never filled, so all n of them must be
// rewritten.
func (f *Frame) appendPhysicalScroll(b []byte, rect ScrollRect, dir, distance int) []byte {
	start, end := rect.Y, rect.Y+rect.Height-1
	x0, x1 := rect.X, rect.X+rect.Width
	if dir < 0 {
		b = append(b, ScrollRegion(start, end)...)
		b = append(b, CursorPosition(0, end)...)
		b = append(b, ScrollUpN(distance)...)
		b = append(b, ResetScrollRegion...)
		for y := end - distance + 1; y <= end; y++ {
			b = append(b, CursorPosition(0, y)...)
			b = append(b, f.rowBytesRange(y, x0, x1)...)
		}
		return b
	}
	b = append(b, ScrollRegion(start, end)...)
	b = append(b, CursorPosition(0, start)...)
	b = append(b, ScrollDownN(distance)...)
	b = append(b, ResetScrollRegion...)
	for y := start; y < start+distance; y++ {
		b = append(b, CursorPosition(0, y)...)
		b = append(b, f.rowBytesRange(y, x0, x1)...)
	}
	return b
}

// declaredScrollPlans normalizes host declarations: clamp to the viewport,
// drop zero deltas and duplicates, and give the earliest declaration priority
// when two otherwise distinct rects overlap (scrolling twice would double the
// distance). The distance never exceeds the rect height.
func (f *Frame) declaredScrollPlans(scrolls []DeclaredScroll) []declaredScrollPlan {
	if len(scrolls) == 0 {
		return nil
	}
	out := make([]declaredScrollPlan, 0, len(scrolls))
	seen := make(map[ScrollRect]struct{}, len(scrolls))
	for _, s := range scrolls {
		if s.DY == 0 {
			continue
		}
		r := clampScrollRect(s.Rect, f.cols, f.rows)
		if r.Width <= 0 || r.Height <= 0 {
			continue
		}
		if _, duplicate := seen[r]; duplicate {
			continue
		}
		overlaps := false
		for _, p := range out {
			if scrollRectsOverlap(p.rect, r) {
				overlaps = true
				break
			}
		}
		if overlaps {
			continue
		}
		seen[r] = struct{}{}
		dir, distance := 1, s.DY
		if distance < 0 {
			dir, distance = -1, -distance
		}
		if distance > r.Height {
			distance = r.Height
		}
		out = append(out, declaredScrollPlan{
			rect:     r,
			dir:      dir,
			distance: distance,
			physical: r.X == 0 && r.Width == f.cols && r.Height >= 2,
		})
	}
	return out
}

// scrollSkipMask marks every cell the scroll paths already handled so the
// ordinary row diff never writes it a second time.
func (f *Frame) scrollSkipMask(plans []scrollRegionPlan, declared []declaredScrollPlan) []bool {
	if len(plans) == 0 && len(declared) == 0 {
		return nil
	}
	skipped := make([]bool, f.cols*f.rows)
	mark := func(r ScrollRect) {
		for y := r.Y; y < r.Y+r.Height; y++ {
			for x := r.X; x < r.X+r.Width; x++ {
				skipped[y*f.cols+x] = true
			}
		}
	}
	for _, plan := range plans {
		mark(plan.rect)
	}
	for _, plan := range declared {
		mark(plan.rect)
	}
	return skipped
}

func clampScrollRect(r ScrollRect, cols, rows int) ScrollRect {
	if r.X < 0 {
		r.Width += r.X
		r.X = 0
	}
	if r.Y < 0 {
		r.Height += r.Y
		r.Y = 0
	}
	if r.X+r.Width > cols {
		r.Width = cols - r.X
	}
	if r.Y+r.Height > rows {
		r.Height = rows - r.Y
	}
	return r
}

func wrapSynchronizedOutput(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	b := make([]byte, 0, len(BeginSynchronizedOutput)+len(data)+len(EndSynchronizedOutput))
	b = append(b, BeginSynchronizedOutput...)
	b = append(b, data...)
	b = append(b, EndSynchronizedOutput...)
	return b
}

func (f *Frame) scrollPlans(prev *Frame, regions []ScrollRect, declared []declaredScrollPlan) []scrollRegionPlan {
	if len(regions) == 0 {
		return nil
	}
	candidates := make([]scrollRegionPlan, 0, len(regions))
	seen := make(map[ScrollRect]struct{}, len(regions))
	for _, raw := range regions {
		r := clampScrollRect(raw, f.cols, f.rows)
		if r.Width <= 0 || r.Height < 2 {
			continue
		}
		// Two placements can resolve to the same content rectangle. Scrolling
		// that rectangle twice in one frame would move the content by twice
		// the intended distance, so keep only the first (identical) plan.
		if _, duplicate := seen[r]; duplicate {
			continue
		}
		seen[r] = struct{}{}
		// A host declaration owns its rectangle. The heuristic must not
		// produce a second scroll for the same cells.
		declaredOverlap := false
		for _, plan := range declared {
			if scrollRectsOverlap(plan.rect, r) {
				declaredOverlap = true
				break
			}
		}
		if declaredOverlap {
			continue
		}
		dir, distance, ok := f.regionShift(prev, r)
		if !ok {
			continue
		}
		candidates = append(candidates, scrollRegionPlan{
			rect:     r,
			dir:      dir,
			distance: distance,
			physical: r.X == 0 && r.Width == f.cols,
		})
	}
	// Overlapping (but not identical) regions are ambiguous: the same cells
	// would be shifted by two different plans and the result would depend on
	// plan order. Downgrade every participant to the ordinary cell diff, which
	// is always correct, instead of trying to merge rectangles.
	conflicted := make([]bool, len(candidates))
	for i := range candidates {
		for j := i + 1; j < len(candidates); j++ {
			if scrollRectsOverlap(candidates[i].rect, candidates[j].rect) {
				conflicted[i] = true
				conflicted[j] = true
			}
		}
	}
	plans := make([]scrollRegionPlan, 0, len(candidates))
	for i, plan := range candidates {
		if conflicted[i] {
			continue
		}
		plans = append(plans, plan)
	}
	if len(plans) == 0 {
		return nil
	}
	return plans
}

// scrollRectsOverlap reports whether two rectangles share at least one cell.
func scrollRectsOverlap(a, b ScrollRect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width &&
		a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// regionShift returns the direction and distance when the rows in r are a
// vertical translation of the previous frame. It matches the overlap and
// verifies that both newly exposed edges changed, allowing wheel-sized and
// page-sized history movement without mistaking repeated rows for a shift.
func (f *Frame) regionShift(prev *Frame, r ScrollRect) (int, int, bool) {
	same := true
	for y := r.Y; y < r.Y+r.Height && same; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			if f.cells[y*f.cols+x] != prev.cells[y*prev.cols+x] {
				same = false
				break
			}
		}
	}
	if same {
		return 0, 0, false
	}
	for _, dir := range []int{-1, 1} {
		for distance := 1; distance < r.Height; distance++ {
			// The overlap alone is not enough evidence of a scroll: repeated
			// rows (blank/grey rows are common in full-screen TUIs) can make a
			// one-row append look exactly like a translated viewport. Require
			// both exposed edges to change before emitting CSI S/T. If either
			// edge is unchanged, fall back to ordinary cell diffs; that is a
			// little more work but cannot move the terminal viewport twice.
			if f.cellsEqualRange(prev, r.Y, f, r.Y, r.X, r.X+r.Width) ||
				f.cellsEqualRange(prev, r.Y+r.Height-1, f, r.Y+r.Height-1, r.X, r.X+r.Width) {
				continue
			}
			matched := true
			start, end := 0, r.Height-distance-1
			if dir > 0 {
				start = distance
				end = r.Height - 1
			}
			for y := start; y <= end; y++ {
				cy := r.Y + y
				py := cy - dir*distance
				if !f.cellsEqualRange(prev, py, f, cy, r.X, r.X+r.Width) {
					matched = false
					break
				}
			}
			if matched {
				return dir, distance, true
			}
		}
	}
	return 0, 0, false
}

func (f *Frame) cellsEqualRange(a *Frame, ay int, b *Frame, by, x0, x1 int) bool {
	if ay < 0 || by < 0 || ay >= a.rows || by >= b.rows {
		return false
	}
	for x := x0; x < x1; x++ {
		if a.cells[ay*a.cols+x] != b.cells[by*b.cols+x] {
			return false
		}
	}
	return true
}

func (f *Frame) rowChangedOutside(prev *Frame, y int, skipped []bool) bool {
	if len(skipped) == 0 {
		return !f.rowEqual(prev, y)
	}
	start := y * f.cols
	for x := 0; x < f.cols; x++ {
		if skipped[start+x] {
			continue
		}
		if f.cells[start+x] != prev.cells[start+x] {
			return true
		}
	}
	return false
}

func (f *Frame) rowDiffBytes(prev *Frame, y int, skipped []bool) []byte {
	if len(skipped) == 0 {
		var out []byte
		out = append(out, CursorPosition(0, y)...)
		return append(out, f.rowBytes(y)...)
	}
	var out []byte
	start := y * f.cols
	for x := 0; x < f.cols; {
		for x < f.cols && skipped[start+x] {
			x++
		}
		seg := x
		for x < f.cols && !skipped[start+x] {
			x++
		}
		if seg == x {
			continue
		}
		changed := false
		for i := seg; i < x; i++ {
			if f.cells[start+i] != prev.cells[start+i] {
				changed = true
				break
			}
		}
		if changed {
			// Keep the cursor and the glyph on the same head cell: starting a
			// segment on a wide grapheme's continuation would drop its head
			// and shift the rest of the row one column to the left.
			x0, x1 := f.alignCellRange(y, seg, x)
			out = append(out, CursorPosition(x0, y)...)
			out = append(out, f.rowBytesRange(y, x0, x1)...)
		}
	}
	return out
}

// alignCellRange expands [x0,x1) so it never starts on a wide grapheme's
// continuation or ends between a wide head and its continuation. Both halves
// of a grapheme are rewritten together; otherwise a partial row repaint would
// emit the trailing cells one column early.
func (f *Frame) alignCellRange(y, x0, x1 int) (int, int) {
	if x0 < 0 {
		x0 = 0
	}
	if x1 > f.cols {
		x1 = f.cols
	}
	if x1 < x0 {
		x1 = x0
	}
	if y < 0 || y >= f.rows {
		return x0, x1
	}
	start := y * f.cols
	if x0 > 0 && x0 < f.cols && f.cells[start+x0].Continuation {
		x0--
	}
	if x1 > 0 && x1 < f.cols && f.cells[start+x1-1].Width > 1 {
		x1++
	}
	return x0, x1
}

// shiftedUpWindow reports a one-row upward shift inside [start,end]. Rows
// outside the window must remain identical; the caller can therefore use the
// terminal's scroll region and repaint only the newly exposed row.
func (f *Frame) shiftedUpWindow(prev *Frame) (start, end int, ok bool) {
	start = 0
	for start < f.rows && f.rowEqual(prev, start) {
		start++
	}
	end = f.rows - 1
	for end >= start && f.rowEqual(prev, end) {
		end--
	}
	if end-start < 2 {
		return 0, 0, false
	}
	for y := start; y < end; y++ {
		if !f.rowEqualAtFrame(prev, y+1, f, y) {
			return 0, 0, false
		}
	}
	return start, end, true
}

// shiftedDownWindow is the inverse of shiftedUpWindow.
func (f *Frame) shiftedDownWindow(prev *Frame) (start, end int, ok bool) {
	start = 0
	for start < f.rows && f.rowEqual(prev, start) {
		start++
	}
	end = f.rows - 1
	for end >= start && f.rowEqual(prev, end) {
		end--
	}
	if end-start < 2 {
		return 0, 0, false
	}
	for y := start + 1; y <= end; y++ {
		if !f.rowEqualAtFrame(prev, y-1, f, y) {
			return 0, 0, false
		}
	}
	return start, end, true
}

func (f *Frame) rowEqualAtFrame(a *Frame, ay int, b *Frame, by int) bool {
	if a == nil || b == nil || ay < 0 || by < 0 || ay >= a.rows || by >= b.rows || a.cols != b.cols {
		return false
	}
	aStart, bStart := ay*a.cols, by*b.cols
	for x := 0; x < a.cols; x++ {
		if a.cells[aStart+x] != b.cells[bStart+x] {
			return false
		}
	}
	return true
}

// FullBytes returns an unconditional full repaint.
func (f *Frame) FullBytes() []byte {
	if f == nil {
		return nil
	}
	return f.fullBytes()
}

func (f *Frame) fullBytes() []byte {
	var b []byte
	b = append(b, HideCursor...)
	b = append(b, ResetSGR...)
	for y := 0; y < f.rows; y++ {
		b = append(b, CursorPosition(0, y)...)
		b = append(b, f.rowBytes(y)...)
	}
	if f.cursorVisible {
		b = append(b, cursorShapeBytes(f.cursorShape)...)
		b = append(b, CursorPosition(f.cursorX, f.cursorY)...)
		b = append(b, ShowCursor...)
	}
	return b
}

func cursorShapeBytes(shape string) []byte {
	switch shape {
	case "block":
		return []byte(CursorShapeBlock)
	case "underline":
		return []byte(CursorShapeUnderline)
	case "bar":
		return []byte(CursorShapeBar)
	default:
		return nil
	}
}

func (f *Frame) rowEqual(o *Frame, y int) bool {
	start := y * f.cols
	for i := start; i < start+f.cols; i++ {
		if f.cells[i] != o.cells[i] {
			return false
		}
	}
	return true
}

// rowBytes renders one row as SGR runs. Every style change starts from a
// reset so the output is independent of what the TTY had before; blank cells
// are emitted as spaces because the cursor may sit anywhere.
func (f *Frame) rowBytes(y int) []byte {
	return f.rowBytesRange(y, 0, f.cols)
}

// glyphMayDrift reports whether the terminal may render this cell with a
// different width than the frame's cell model: CJK/Hangul, emoji, and Private
// Use Area icons (Nerd Font). Box drawing and ASCII are safe.
func glyphMayDrift(cell Cell) bool {
	if cell.Width > 1 {
		return true
	}
	for _, r := range cell.Text {
		switch {
		case r >= 0xF0000:
			return true
		case r >= 0x1F000 && r <= 0x1FAFF:
			return true
		case r >= 0xE000 && r <= 0xF8FF:
			return true
		case r >= 0x1100 && r <= 0x11FF:
			return true
		case r >= 0x2000 && r <= 0x24FF:
			return true
		case r >= 0x2580 && r <= 0x27FF:
			return true
		case r >= 0x2E80 && r <= 0xA4CF:
			return true
		case r >= 0xAC00 && r <= 0xD7A3:
			return true
		case r >= 0xF900 && r <= 0xFAFF:
			return true
		case r >= 0xFE30 && r <= 0xFE6F:
			return true
		case r >= 0xFF00 && r <= 0xFF60:
			return true
		}
	}
	return false
}

func (f *Frame) rowBytesRange(y, x0, x1 int) []byte {
	var b bytes.Buffer
	current := Token("\x00unset")
	x0, x1 = f.alignCellRange(y, x0, x1)
	start := y * f.cols
	// drifted records that the row has emitted a glyph whose real terminal
	// width may differ from the cell model (CJK/emoji, Nerd Font PUA icons).
	// The next style change re-positions the cursor to the frame's column so a
	// width disagreement cannot shift the rest of the row and leave stale cells
	// at its tail (the black blocks that only an app repaint fixed).
	drifted := false
	for i := start + x0; i < start+x1; i++ {
		cell := f.cells[i]
		if cell.Continuation {
			continue
		}
		// Re-anchor before the next cell after a glyph whose terminal width can
		// disagree with the cell model (CJK/emoji, Nerd Font PUA icons). Doing
		// this per glyph, not only at style changes, keeps drift from shortening
		// the tail of a long same-style run (coloured blocks ending in wide
		// glyphs) and leaving stale cells there.
		if drifted {
			b.WriteString(CursorPosition(i-start, y))
			drifted = false
		}
		style := cell.Style
		if style == "" {
			style = TokenDefault
		}
		if style != current {
			b.WriteString(ResetSGR)
			b.WriteString(style.SGR(f.theme))
			current = style
		}
		if cell.Text == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(cell.Text)
		}
		if glyphMayDrift(cell) {
			drifted = true
		}
	}
	b.WriteString(ResetSGR)
	return b.Bytes()
}
