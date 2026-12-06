package setup

import (
	"context"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// model is the full-screen front end: one screen at a time, drawn again only when the person does something. It
// has no clock: nothing moves, nothing times out.
type model struct {
	ctx    context.Context
	o      Outside
	s      *Session
	color  bool
	buf    string // what is typed after the prompt
	cursor int    // the box the keyboard is on, on a Ticks screen
	busy   bool   // an Effect is running: keys wait
	doing  string // its one line
	// exec hands the terminal to a command line and reports how it ended.
	exec func(command string, done func(error) tea.Msg) tea.Cmd
}

type (
	effectMsg struct{ update Update }
	shellMsg  struct {
		eff *Effect
		err error
	}
)

// onTerminal is a command line that borrows the terminal. Its own output would vanish with the screen that comes
// back, so it waits for Enter first.
type onTerminal struct {
	ctx     context.Context
	o       Outside
	command string
}

const pause = `; s=$?; printf '\nPress Enter to go back to setup: '; read -r _; exit $s`

func (c onTerminal) Run() error          { return c.o.System.Shell(c.ctx, "( "+c.command+"\n)"+pause) }
func (c onTerminal) SetStdin(io.Reader)  {}
func (c onTerminal) SetStdout(io.Writer) {}
func (c onTerminal) SetStderr(io.Writer) {}

func newModel(ctx context.Context, o Outside, s *Session, color bool) *model {
	m := &model{ctx: ctx, o: o, s: s, color: color}
	m.exec = func(command string, done func(error) tea.Msg) tea.Cmd {
		return tea.Exec(onTerminal{ctx, o, command}, done)
	}
	return m
}

func (m *model) Init() tea.Cmd {
	if eff := m.s.Start(); eff != nil {
		return m.start(eff)
	}
	return nil
}

// start runs an Effect beside the screen: its command on the terminal first, then the rest.
func (m *model) start(eff *Effect) tea.Cmd {
	m.busy, m.doing = true, eff.Doing
	if eff.Shell != "" {
		return m.exec(eff.Shell, func(err error) tea.Msg { return shellMsg{eff, err} })
	}
	return m.rest(eff, nil)
}

func (m *model) rest(eff *Effect, shellErr error) tea.Cmd {
	return func() tea.Msg { return effectMsg{eff.Run(m.ctx, m.o, shellErr)} }
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shellMsg:
		return m, m.rest(msg.eff, msg.err)
	case effectMsg:
		m.busy, m.doing = false, ""
		m.s.Apply(msg.update)
		return m, m.ended()
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

func (m *model) ended() tea.Cmd {
	if m.s.Quit || m.s.Done {
		return tea.Quit
	}
	return nil
}

// submit is one answer.
func (m *model) submit(line string) tea.Cmd {
	page := m.s.W.Page
	eff := m.s.Input(line)
	m.buf = ""
	if m.s.W.Page != page {
		m.cursor = 0
	}
	if eff != nil {
		return m.start(eff)
	}
	return m.ended()
}

func (m *model) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch {
	case k == "ctrl+c":
		return m.submit("q")
	case m.busy:
		return nil
	case k == "enter":
		return m.submit(m.buf)
	case k == "esc":
		return m.submit("b")
	case k == "backspace":
		_, size := utf8.DecodeLastRuneInString(m.buf)
		m.buf = m.buf[:len(m.buf)-size]
		return nil
	}
	return m.answerKey(m.s.Screen(), k, msg.Text)
}

// answerKey is a key that is part of the answer, by what the screen asks for.
func (m *model) answerKey(sc Screen, k, text string) tea.Cmd {
	switch {
	case sc.Kind == Text:
		m.buf += text // b, q and ? are letters here: alone on the line, then Enter, they are the controls
	case k == "b" || k == "q" || k == "?":
		return m.submit(k)
	case sc.Kind == Choice:
		m.choose(sc, k)
	case sc.Kind == Ticks:
		return m.tick(sc, k)
	}
	return nil
}

// choose: a digit is the answer, and the arrows move it; Enter takes it.
func (m *model) choose(sc Screen, k string) {
	n, err := strconv.Atoi(m.buf)
	if err != nil {
		n = sc.Suggested + 1
	}
	switch {
	case k == "up":
		n--
	case k == "down":
		n++
	case len(k) == 1 && k >= "1" && k <= "9":
		n = int(k[0] - '0')
	default:
		return
	}
	m.buf = strconv.Itoa(max(1, min(n, len(sc.Options))))
}

// tick: the arrows move between the boxes, space ticks the one the keyboard is on, a digit ticks its own.
func (m *model) tick(sc Screen, k string) tea.Cmd {
	switch {
	case k == "up":
		m.cursor = max(m.cursor-1, 0)
	case k == "down":
		m.cursor = min(m.cursor+1, len(sc.Ticks)-1)
	case k == "space":
		return m.submit(strconv.Itoa(m.cursor + 1))
	case len(k) == 1 && k >= "1" && k <= "9":
		return m.submit(k)
	}
	return nil
}

// Frame is the screen as lines: the same Render the line-by-line front end prints, then the prompt with what is
// typed, then the controls.
func (m *model) Frame() []string {
	st := Style{Color: m.color}
	sc := m.s.Screen()
	if m.doing != "" {
		return []string{"Step " + strconv.Itoa(sc.Step) + " of " + strconv.Itoa(Steps), "", m.doing}
	}
	cursor := -1
	if sc.Kind == Ticks {
		cursor = m.cursor
	}
	lines := Render(sc, st, cursor)
	if prompt := sc.Prompt(st); prompt != "" {
		lines = append(lines, strings.TrimRight(prompt+m.buf, " "), "")
	}
	return append(lines, Controls()...)
}

func (m *model) View() tea.View {
	v := tea.NewView(strings.Join(m.Frame(), "\n"))
	v.AltScreen = true
	v.WindowTitle = "iroost setup"
	return v
}
