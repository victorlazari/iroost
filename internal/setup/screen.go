package setup

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Width is the widest line a screen may have.
const Width = 72

// Mark is what kind of line a body line is.
type Mark int

const (
	Plain   Mark = iota // a sentence
	Bold                // the question
	Code                // a command or a path, shown exactly, indented
	OK                  // ✓ OK
	Problem             // ✗ PROBLEM
	Missing             // ✗ MISSING
	Yes                 // ✓, a line of the last screen's summary
	No                  // –, the same for what was left out
)

// Line is one line of a screen's body. An empty Plain line is the blank line between blocks. A tab in Text makes two
// columns: what stands before it is kept as written, and what follows wraps under itself.
type Line struct {
	Mark Mark
	Text string
}

// Kind is what a screen asks for.
type Kind int

const (
	Info   Kind = iota // nothing: Enter goes on
	Choice             // one of the numbered options
	Text               // a typed answer
	Ticks              // any of the boxes
)

// Tick is one box of a Ticks screen.
type Tick struct {
	Label string
	On    bool
}

// Screen is everything one screen shows. Both front ends draw it with Render.
type Screen struct {
	Step      int // 1 to 9
	Body      []Line
	Kind      Kind
	Options   []string // Choice
	Suggested int      // Choice: the option Enter takes, from 0
	Field     string   // Text: what is asked for, in a word or two
	Default   string   // Text: what Enter takes; empty: an answer must be typed
	Ticks     []Tick
	Help      []Line // what ? shows
	Note      string // what was wrong with the last answer
}

// Steps is how many steps setup has.
const Steps = 9

const (
	controls1 = "Enter = continue    b = back    ? = what is this"
	controls2 = "q = quit (your progress is saved)"
)

// Style is how a front end wants a screen drawn.
type Style struct {
	Color bool // green for OK, red for a problem, bold for the question; never grey
	Lines bool // the line-by-line front end: the prompt comes last, with nothing after it
}

func (st Style) paint(code, text string) string {
	if !st.Color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// wrap breaks text at spaces so that no line passes Width; lines after the first start with indent. A first column
// (the text before a tab) joins first, and the rest wraps under where it ended.
func wrap(text, first, indent string) []string {
	if left, right, two := strings.Cut(text, "\t"); two {
		first, text = first+left, right
		indent = strings.Repeat(" ", utf8.RuneCountInString(first))
	}
	var out []string
	line := first
	for i, word := range strings.Fields(text) {
		switch {
		case i == 0:
			line += word
		case utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) > Width:
			out = append(out, line)
			line = indent + word
		default:
			line += " " + word
		}
	}
	return append(out, line)
}

// command shows a command exactly as it can be typed: a long one is continued with a backslash, as a shell reads it.
func command(text string) []string {
	const indent = "    "
	var out []string
	line := indent
	for i, word := range strings.Fields(text) {
		switch {
		case i == 0:
			line += word
		case utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) > Width-2:
			out = append(out, line+` \`)
			line = indent + word
		default:
			line += " " + word
		}
	}
	return append(out, line)
}

var words = map[Mark][3]string{ // the sign, the word, the colour
	OK: {"✓", "OK", "32"}, Problem: {"✗", "PROBLEM", "31"}, Missing: {"✗", "MISSING", "31"},
	Yes: {"✓", "", "32"}, No: {"–", "", ""},
}

func (st Style) line(l Line) []string {
	switch l.Mark {
	case Plain:
		if strings.Contains(l.Text, "\t") {
			return wrap(l.Text, "", "")
		}
		lead := l.Text[:len(l.Text)-len(strings.TrimLeft(l.Text, " "))]
		return wrap(l.Text, lead, lead)
	case Bold:
		lines := wrap(l.Text, "", "")
		for i := range lines {
			lines[i] = st.paint("1", lines[i])
		}
		return lines
	case Code:
		return command(l.Text)
	}
	return st.marked(l)
}

// marked is a line that starts with a sign: ✓ OK, ✗ PROBLEM, or the bare ✓ and – of the last screen.
func (st Style) marked(l Line) []string {
	w := words[l.Mark]
	sign, pad := w[0], "    "
	if w[1] != "" {
		sign, pad = sign+" "+w[1], strings.Repeat(" ", 14)
	}
	// The sign and its word are what is coloured; the sentence stays in the terminal's own colour.
	first := "  " + sign + strings.Repeat(" ", utf8.RuneCountInString(pad)-2-utf8.RuneCountInString(sign))
	lines := wrap(l.Text, first, pad)
	if w[2] != "" {
		lines[0] = "  " + st.paint(w[2], sign) + strings.TrimPrefix(lines[0], "  "+sign)
	}
	return lines
}

// Prompt is the last line of a screen: what the person answers after.
func (s Screen) Prompt(st Style) string {
	switch s.Kind {
	case Choice:
		return fmt.Sprintf("Your answer [%d]: ", s.Suggested+1)
	case Text:
		if s.Default != "" {
			return fmt.Sprintf("%s [%s]: ", s.Field, s.Default)
		}
		return s.Field + ": "
	case Ticks:
		if st.Lines {
			return "A number ticks or unticks it. Enter = continue: "
		}
		return "Space = tick or untick     Enter = continue "
	}
	if st.Lines {
		return "Press Enter to continue: "
	}
	return ""
}

// Render draws a screen as lines of at most Width columns, without its prompt. cursor is the box the keyboard is on
// (a Ticks screen in the full-screen front end), or -1.
func Render(s Screen, st Style, cursor int) []string {
	out := []string{fmt.Sprintf("Step %d of %d", s.Step, Steps), ""}
	for _, l := range s.Body {
		out = append(out, st.line(l)...)
	}
	if len(s.Options) > 0 {
		out = append(out, "")
	}
	out = append(out, options(s)...)
	if len(s.Ticks) > 0 {
		out = append(out, "")
	}
	for i, t := range s.Ticks {
		box, lead := "[ ]", "  "
		if t.On {
			box = "[x]"
		}
		if i == cursor {
			lead = "> "
		}
		out = append(out, fmt.Sprintf("%s%d) %s %s", lead, i+1, box, t.Label))
	}
	if s.Note != "" {
		out = append(out, "")
		out = append(out, st.line(Line{Problem, s.Note})...)
	}
	return append(out, "")
}

// options are the numbered answers. What stands after four spaces in an option is a note about it: the notes line
// up in a column, as "(suggested)" does. A note that would pass Width goes under its option.
func options(s Screen) []string {
	labels, notes := make([]string, len(s.Options)), make([]string, len(s.Options))
	column := 0
	for i, o := range s.Options {
		labels[i], notes[i], _ = strings.Cut(o, "    ")
		notes[i] = strings.TrimSpace(notes[i])
		if i == s.Suggested && !strings.Contains(notes[i], "suggested") {
			notes[i] = strings.TrimSpace(notes[i] + "    (suggested)")
		}
		column = max(column, utf8.RuneCountInString(labels[i]))
	}
	var out []string
	for i, label := range labels {
		lead := fmt.Sprintf("  %d) ", i+1)
		line := lead + label + strings.Repeat(" ", column-utf8.RuneCountInString(label)+4) + notes[i]
		switch {
		case notes[i] == "":
			out = append(out, wrap(label, lead, "     ")...)
		case utf8.RuneCountInString(line) > Width:
			out = append(append(out, wrap(label, lead, "     ")...), "     "+notes[i])
		default:
			out = append(out, line)
		}
	}
	return out
}

// Controls are the keys every screen answers, at the bottom of each.
func Controls() []string { return []string{controls1, controls2} }
