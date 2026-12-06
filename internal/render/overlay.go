package render

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Choice is one line of a menu.
type Choice struct {
	ID   string
	Line Line
}

// Overlay is a menu, a prompt or a message: it takes the panel's whole window while it is open, as the fzf menus
// did. From the top: what is being typed (Input), the title, a rule, the text, the choices; a preview at the bottom.
type Overlay struct {
	Title    []string
	Input    bool
	Prompt   string
	Query    string
	Body     []string // text; a line longer than the window wraps
	Scroll   int      // the first line of Body shown
	Choices  []Choice
	Selected int
	Preview  []string // lines already drawn (a sprite)
}

// OverlayFrame is an overlay's screen.
type OverlayFrame struct {
	Lines []string
	rows  []int // for each screen line, the choice drawn there, or -1
}

const cursor = "\x1b[7m \x1b[m"

// top is the overlay's lines above its text and choices.
func (o Overlay) top(width int) []string {
	var out []string
	if o.Input {
		// What is typed stays in sight: a line longer than the window loses its start.
		typed := "  " + o.Prompt + o.Query
		if over := ansi.StringWidth(typed) + 1 - width; over > 0 {
			typed = ansi.TruncateLeft(typed, over+1, "…")
		}
		out = append(out, clip(typed+cursor, width))
	}
	for _, t := range o.Title {
		out = append(out, clip("  "+paint(t, "1"), width))
	}
	return append(out, rule(width, ""))
}

// bottom is the preview, under a rule.
func (o Overlay) bottom(width int) []string {
	if len(o.Preview) == 0 {
		return nil
	}
	out := []string{rule(width, "")}
	for _, p := range o.Preview {
		out = append(out, clip("  "+p, width))
	}
	return out
}

func (o Overlay) body(width int) []string {
	var out []string
	for _, b := range o.Body {
		out = append(out, strings.Split(ansi.Wrap(b, max(width-2, 1), " "), "\n")...)
	}
	return out
}

// room is how many lines the text and the choices get.
func (o Overlay) room(width, height int) int {
	return max(height-len(o.top(width))-len(o.bottom(width)), 0)
}

// MaxScroll is the scroll position that shows the text's last line.
func (o Overlay) MaxScroll(width, height int) int {
	return max(len(o.body(width))-o.room(width, height), 0)
}

// Frame draws the overlay in a window.
func (o Overlay) Frame(width, height int) OverlayFrame {
	f := OverlayFrame{}
	add := func(line string, choice int) {
		f.Lines = append(f.Lines, line)
		f.rows = append(f.rows, choice)
	}
	for _, l := range o.top(width) {
		add(l, -1)
	}
	bottom := o.bottom(width)
	room := o.room(width, height)
	body := o.body(width)
	for _, l := range body[min(max(o.Scroll, 0), len(body)):] {
		if room == 0 {
			break
		}
		add(clip("  "+l, width), -1)
		room--
	}
	// The highlighted choice always shows: the list starts as late as that takes.
	for i := max(o.Selected-room+1, 0); i < len(o.Choices) && room > 0; i++ {
		add(row(o.Choices[i].Line, "", width, i == o.Selected), i)
		room--
	}
	for ; room > 0; room-- {
		add("", -1)
	}
	for _, l := range bottom {
		add(l, -1)
	}
	for len(f.Lines) < height {
		add("", -1)
	}
	f.Lines, f.rows = f.Lines[:max(height, 0)], f.rows[:max(height, 0)]
	return f
}

// ChoiceAt returns the choice drawn on screen line y.
func (f OverlayFrame) ChoiceAt(y int) (int, bool) {
	if y < 0 || y >= len(f.rows) || f.rows[y] < 0 {
		return 0, false
	}
	return f.rows[y], true
}
