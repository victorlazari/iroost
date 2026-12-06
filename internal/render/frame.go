package render

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// View is the window a frame is drawn for.
type View struct {
	Width    int
	Height   int
	Selected int    // the item holding the highlight; -1: none
	Offset   int    // the first line of the list shown
	Status   string // the footer's button: ↻, a spinner, or "✓ refreshed"
	Locked   bool   // the keyboard shortcuts are locked
	Music    *Music // what Spotify plays; nil: nothing
}

// Frame is one screen: the header's two lines, the list, the footer's two lines.
type Frame struct {
	Lines  []string
	Offset int   // the offset used, kept inside the list
	rows   []int // for each screen line, the item drawn there, or -1
	music  block // the music's block, and
	musicY int   // the screen line it starts on
}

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

// MaxOffset is the offset that shows the list's last screenful.
func (l List) MaxOffset(height int) int { return max(l.Height()-ListHeight(height), 0) }

type sgr string

const (
	reset     = "\x1b[m"
	selection = "48;5;236" // the highlighted row's background, as fzf's
)

var styles = map[Style]sgr{Dim: "90", Bold: "1", Cyan: "36", Yellow: "33", Green: "32", Red: "31", White: "37", BoldYellow: "1;33"}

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
// The highlighted row gets the pointer, bold text and a background across the whole width.
// art, when the line has any, is drawn as it is between the gutter and the line: it brings its own colors.
func row(ln Line, art string, width int, selected bool) string {
	room := width - 2
	if art != "" {
		art, room = art+reset, room-ArtWidth
	}
	if !selected {
		if art != "" {
			art += " "
		}
		return clip("  "+art+spans(ln, ""), width)
	}
	if art != "" {
		art += paint(" ", selection)
	}
	body := clip(spans(ln, sgr("1;"+selection)), room)
	pad := strings.Repeat(" ", max(room-ansi.StringWidth(body), 0))
	return clip(paint("▌", "1;33", selection)+paint(" ", selection)+art, width) + body + paint(pad, selection)
}

func spans(ln Line, extra sgr) string {
	var b strings.Builder
	for _, s := range ln {
		b.WriteString(paint(s.Text, styles[s.Style], extra))
	}
	return b.String()
}

func clip(s string, width int) string { return ansi.Truncate(s, max(width, 0), "") }

func rule(width int, label string) string {
	if label == "" || ansi.StringWidth(label) > width {
		return paint(strings.Repeat("─", max(width, 0)), "90")
	}
	left := (width - ansi.StringWidth(label)) / 2
	right := width - left - ansi.StringWidth(label)
	return paint(strings.Repeat("─", left), "90") + label + paint(strings.Repeat("─", right), "90")
}

// Frame draws the list in a window.
func (l List) Frame(v View) Frame {
	f := Frame{Lines: make([]string, 0, v.Height), rows: make([]int, 0, v.Height)}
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
	add(rule(v.Width, label), -1)

	// The music's block takes its lines from the list.
	room := v.Height - MusicLines(v.Width, v.Music)
	height := ListHeight(room)
	f.Offset = min(max(v.Offset, 0), l.MaxOffset(room))
	l.window(f.Offset, height, func(item, i int, ln Line) {
		if ln == nil {
			add("", item) // an item's gap: never highlighted
			return
		}
		art := ""
		if i < len(l.Items[item].Art) {
			art = l.Items[item].Art[i]
		}
		add(row(ln, art, v.Width, item == v.Selected), item)
	})
	for len(f.Lines) < min(headerLines+height, v.Height) {
		add("", -1)
	}
	add(rule(v.Width, ""), -1)
	if v.Music != nil {
		f.music, f.musicY = v.Music.layout(v.Width), len(f.Lines)
		for _, line := range f.music.lines {
			add(clip(line, v.Width), -1)
		}
	}
	add(clip("  "+paint(" [≡ menu]  ["+v.Status+"] ", "33"), v.Width), -1)
	return f
}

// window calls emit for each of the list's lines from offset on, height of them at most, with the item it belongs
// to and which of the item's lines it is. A blank line above an item (its gap) is a nil line of that item.
func (l List) window(offset, height int, emit func(item, i int, ln Line)) {
	n := 0
	for i, it := range l.Items {
		lines := append(make([]Line, it.Gap, it.Gap+len(it.Lines)), it.Lines...)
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
	if line := y - f.musicY; f.musicY > 0 && line >= 0 && line < len(f.music.lines) && y < len(f.Lines) {
		return f.music.hit(x, line)
	}
	return NotMusic, 0
}
