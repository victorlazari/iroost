package render

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/theme"
)

// View is the window a frame is drawn for.
type View struct {
	Width    int
	Height   int
	Selected int         // the item holding the highlight; -1: none
	Offset   int         // the first line of the list shown
	Status   string      // the footer's button: ↻, a spinner, or "✓ refreshed"
	Locked   bool        // the keyboard shortcuts are locked
	Music    *Music      // what Spotify plays; nil: nothing
	Theme    theme.Theme // the colors; the zero Theme is the terminal's own
}

// Frame is one screen: the header's two lines, the list, the footer's two lines.
type Frame struct {
	Lines  []string
	Offset int   // the offset used, kept inside the list
	rows   []int // for each screen line, the item drawn there, or -1
	music  block // the music's block, and
	musicY int   // the screen line it starts on
	prTop  int   // the screen line the pull requests start on; 0: none shows
	prEnd  int   // and the line after the list
}

// OverPRs says whether screen line y is in the pull requests' part of the list.
func (f Frame) OverPRs(y int) bool { return f.prTop > 0 && y >= f.prTop && y < f.prEnd }

// FooterPart is what a click on the footer hits.
type FooterPart int

const (
	NotFooter FooterPart = iota
	FooterMenu
	FooterRefresh
)

const (
	headerLines = 2
	footerLines = 2
	// The footer reads "   [≡ menu]  [↻] ": from this column on, a click is the refresh button's.
	refreshColumn = 12
)

// ListHeight is how many lines of the list a window of height lines shows.
func ListHeight(height int) int { return max(height-headerLines-footerLines, 0) }

// Height is the number of lines the whole list takes.
func (l List) Height() int {
	n := 0
	for _, it := range l.Items {
		n += it.Gap + len(it.Lines)
	}
	return n
}

// Span is the first and last line of item i (not counting the blank lines above it).
func (l List) Span(i int) (top, bottom int) {
	n := 0
	for j, it := range l.Items {
		if j == i {
			return n + it.Gap, n + it.Gap + len(it.Lines) - 1
		}
		n += it.Gap + len(it.Lines)
	}
	return 0, 0
}

// Fit returns the offset, nearest to offset, at which lines top to bottom show in a list of height lines.
func Fit(offset, top, bottom, height int) int {
	offset = max(offset, bottom-height+1) // down until the last line shows
	return min(offset, top)               // and never past the first
}

// scrolling is the items the sidebar's offset moves, and the lines they have in a list of height lines.
func (l List) scrolling(height int) (List, int) {
	if l.PinHeight == 0 || height <= l.PinHeight {
		return l, height
	}
	return List{Items: l.Items[:l.Pin]}, height - l.PinHeight
}

// MaxOffset is the offset that shows the last screenful of what scrolls.
func (l List) MaxOffset(height int) int {
	s, h := l.scrolling(ListHeight(height))
	return max(s.Height()-h, 0)
}

// Reveal returns the offset, nearest to offset, at which item i shows in a window of height lines. A pinned item
// always shows; the first item brings the lines above it.
func (l List) Reveal(offset, i, height int) int {
	if l.PinHeight > 0 && i >= l.Pin {
		return offset
	}
	top, bottom := l.Span(i)
	if i == 0 {
		top = 0
	}
	_, h := l.scrolling(ListHeight(height))
	return min(max(Fit(offset, top, bottom, h), 0), l.MaxOffset(height))
}

type sgr string

const reset = "\x1b[m"

// colors is the theme to draw with: the zero Theme is the terminal's own.
func colors(t theme.Theme) theme.Theme {
	if t.Name == "" {
		return theme.Terminal
	}
	return t
}

// fg is the SGR of a text style in a theme.
func fg(t theme.Theme, s Style) sgr {
	switch s {
	case Dim:
		return sgr(t.Dim.FG())
	case Bold:
		return "1"
	case Cyan:
		return sgr(t.Cyan.FG())
	case Yellow:
		return sgr(t.Yellow.FG())
	case Green:
		return sgr(t.Green.FG())
	case Red:
		return sgr(t.Red.FG())
	case White:
		return sgr(t.White.FG())
	case BoldYellow:
		return sgr("1;" + t.Yellow.FG())
	}
	return ""
}

func paint(text string, codes ...sgr) string {
	var on []string
	for _, c := range codes {
		if c != "" {
			on = append(on, string(c))
		}
	}
	if len(on) == 0 || text == "" {
		return text
	}
	return "\x1b[" + strings.Join(on, ";") + "m" + text + reset
}

// row draws one line of the list in width cells: two cells of gutter, then the line, cut at the window's edge.
// The highlighted row gets the pointer, bold text and the theme's highlight across the whole width; a theme without
// a highlight color draws it in reverse video, in the terminal's own colors, so it reads on any background.
// art, when the line has any, is drawn as it is between the gutter and the line: it brings its own colors.
func row(t theme.Theme, ln Line, art string, width int, selected bool) string {
	room := width - 2
	if art != "" {
		art, room = art+reset, room-ArtWidth
	}
	if !selected {
		if art != "" {
			art += " "
		}
		return clip("  "+art+spans(t, ln, ""), width)
	}
	band, pointer, body := sgr(t.Selection.BG()), sgr(""), ""
	if band == "" {
		band, body = "7", clip(paint(ln.Text(), "1;7"), room) // the pointer stays out of the reversed band
	} else {
		pointer, body = band, clip(spans(t, ln, "1;"+band), room)
	}
	if art != "" {
		art += paint(" ", band)
	}
	pad := strings.Repeat(" ", max(room-ansi.StringWidth(body), 0))
	return clip(paint("▌", "1", sgr(t.Yellow.FG()), pointer)+paint(" ", band)+art, width) + body + paint(pad, band)
}

func spans(t theme.Theme, ln Line, extra sgr) string {
	var b strings.Builder
	for _, s := range ln {
		b.WriteString(paint(s.Text, fg(t, s.Style), extra))
	}
	return b.String()
}

func clip(s string, width int) string { return ansi.Truncate(s, max(width, 0), "") }

func rule(t theme.Theme, width int, label string) string {
	line := sgr(t.Rule.FG())
	if label == "" || ansi.StringWidth(label) > width {
		return paint(strings.Repeat("─", max(width, 0)), line)
	}
	left := (width - ansi.StringWidth(label)) / 2
	right := width - left - ansi.StringWidth(label)
	return paint(strings.Repeat("─", left), line) + label + paint(strings.Repeat("─", right), line)
}

// Frame draws the list in a window.
func (l List) Frame(v View) Frame {
	f := Frame{Lines: make([]string, 0, v.Height), rows: make([]int, 0, v.Height)}
	t := colors(v.Theme)
	add := func(line string, item int) {
		if len(f.Lines) < v.Height {
			f.Lines = append(f.Lines, line)
			f.rows = append(f.rows, item)
		}
	}
	label := " iroost "
	if v.Locked {
		label = " iroost · 🔒 keys locked "
	}
	add(clip("  "+paint(l.Summary, "2"), v.Width), -1)
	add(rule(t, v.Width, label), -1)

	// The music's block takes its lines from the list.
	room := v.Height - MusicLines(v.Width, v.Music)
	height := ListHeight(room)
	f.Offset = min(max(v.Offset, 0), l.MaxOffset(room))
	draw := func(item, i int, ln Line) {
		if f.prTop == 0 && strings.HasPrefix(l.Items[item].Key, "+pr") {
			f.prTop = len(f.Lines)
		}
		if i < 0 { // an item's gap: never highlighted
			if ln != nil {
				add(clip("  "+spans(t, ln, ""), v.Width), item)
			} else {
				add("", item)
			}
			return
		}
		art := ""
		if i < len(l.Items[item].Art) {
			art = l.Items[item].Art[i]
		}
		add(row(t, ln, art, v.Width, item == v.Selected), item)
	}
	pad := func(n int) {
		for len(f.Lines) < min(headerLines+n, v.Height) {
			add("", -1)
		}
	}
	scrolled, h := l.scrolling(height)
	scrolled.window(f.Offset, h, draw)
	pad(h)
	if h < height { // the pinned pull requests, under what scrolls
		l.window(List{Items: l.Items[:l.Pin]}.Height(), height-h, draw)
		pad(height)
	}
	f.prEnd = headerLines + height
	add(rule(t, v.Width, ""), -1)
	if v.Music != nil {
		f.music, f.musicY = v.Music.layout(t, v.Width), len(f.Lines)
		for _, line := range f.music.lines {
			add(clip(line, v.Width), -1)
		}
	}
	add(clip("  "+paint(" [≡ menu]  ["+v.Status+"] ", sgr(t.Yellow.FG())), v.Width), -1)
	return f
}

// window calls emit for each of the list's lines from offset on, height of them at most, with the item it belongs
// to and which of the item's lines it is. A line above an item (its gap) has a negative number and is the item's
// GapLine.
func (l List) window(offset, height int, emit func(item, i int, ln Line)) {
	n := 0
	for i, it := range l.Items {
		lines := slices.Concat(slices.Repeat([]Line{it.GapLine}, it.Gap), it.Lines)
		for j, ln := range lines {
			if n >= offset && n < offset+height {
				emit(i, j-it.Gap, ln)
			}
			n++
		}
	}
}

// ItemAt returns the item drawn on screen line y.
func (f Frame) ItemAt(y int) (int, bool) { return at(f.rows, y) }

// at is what screen line y draws, from a frame's line-by-line record (-1: nothing to click).
func at(rows []int, y int) (int, bool) {
	if y < 0 || y >= len(rows) || rows[y] < 0 {
		return 0, false
	}
	return rows[y], true
}

// Footer says what a click at column x of screen line y hits on the footer's line.
func (f Frame) Footer(x, y int) FooterPart {
	if len(f.Lines) < headerLines+footerLines || y != len(f.Lines)-1 {
		return NotFooter
	}
	if x >= refreshColumn {
		return FooterRefresh
	}
	return FooterMenu
}

// Music says what a click at column x of screen line y hits on the music's block, and for its bar the second of the
// track that column stands for.
func (f Frame) Music(x, y int) (MusicPart, int) {
	return f.music.hit(x, y-f.musicY) // no music: a block with no bar and no buttons, so nothing to hit
}

// Sample is a session's card and its states drawn in a theme, for a menu that picks one.
func Sample(t theme.Theme, width int) []string {
	t = colors(t)
	lines := []Line{
		{{Text: "daily", Style: Bold}, {Text: "  "}, {Text: "opus", Style: Cyan}, {Text: " · 4m", Style: Dim}},
		{{Text: "✓ done", Style: Green}, {Text: "  "}, {Text: "❯ asks", Style: BoldYellow}, {Text: "  "},
			{Text: "✕ ended", Style: Red}, {Text: "  "}, {Text: "· idle", Style: Dim}},
	}
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = row(t, ln, "", width-2, i == 0)
	}
	return out
}
