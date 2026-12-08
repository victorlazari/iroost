package render

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/theme"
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
	Preview  []string    // lines already drawn (a sprite)
	Theme    theme.Theme // the colors; the zero Theme is the terminal's own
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
	return append(out, rule(colors(o.Theme), width, ""))
}

// minChoices is how many lines the choices keep when a preview is drawn.
const minChoices = 2

// bottom is the preview, under a rule. A preview that would leave the choices fewer than minChoices lines is left
// out whole: half a picture reads as a broken one.
func (o Overlay) bottom(width, height int) []string {
	if len(o.Preview) == 0 || height-len(o.top(width))-len(o.Preview)-1 < minChoices {
		return nil
	}
	out := []string{rule(colors(o.Theme), width, "")}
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
	return max(height-len(o.top(width))-len(o.bottom(width, height)), 0)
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
	bottom := o.bottom(width, height)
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
		add(row(colors(o.Theme), o.Choices[i].Line, "", width, i == o.Selected), i)
		room--
	}
	for ; room > 0; room-- {
		add("", -1)
	}
	for _, l := range bottom {
		add(l, -1)
	}
	n := max(height, 0) // a window too short for the top and the preview loses the end
	f.Lines, f.rows = f.Lines[:n], f.rows[:n]
	return f
}

// ChoiceAt returns the choice drawn on screen line y.
func (f OverlayFrame) ChoiceAt(y int) (int, bool) { return at(f.rows, y) }
