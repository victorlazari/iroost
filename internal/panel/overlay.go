package panel

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/render"
)

// overlayKind says what an overlay waits for.
type overlayKind int

const (
	menuKind overlayKind = iota // a choice; with Input, typing filters the choices
	askKind                     // a yes or no: y does it, any other key does not
	noteKind                    // text, until a key is pressed
	waitKind                    // text, while something runs; esc stops waiting
)

// overlay is a menu, a prompt, a question or a message over the list. One at a time: an action that asks again
// opens the next one. While it is open the list behind it keeps refreshing, and the keys and the mouse are its own.
type overlay struct {
	render.Overlay
	kind    overlayKind
	all     []render.Choice                    // every choice; Choices holds the ones the typed text keeps
	free    bool                               // enter with text typed answers that text, not the highlighted choice
	empty   string                             // the answer when nothing is typed and nothing is listed; "": a cancel
	preview func(id string, step int) []string // drawn under the choices, for the highlighted one; step counts its animation
	done    func(*Model, string) tea.Cmd       // the answer: a choice's ID, the typed text, or y
	step    int                                // how far the preview's animation has gone
	themes  bool                               // its choices are color themes: the panel is drawn in the highlighted one
}

// doneMsg brings back what a wait was for; then runs on the model unless the person left the wait meanwhile.
type doneMsg struct {
	seq  int
	then func(*Model) tea.Cmd
}

func plain(id, label string) render.Choice {
	return render.Choice{ID: id, Line: render.Line{{Text: label}}}
}

func styled(id, label string, st render.Style) render.Choice {
	return render.Choice{ID: id, Line: render.Line{{Text: label, Style: st}}}
}

var cancelChoice = styled("cancel", "cancel", render.Dim)

func (m *Model) open(ov overlay) {
	m.ovSeq++
	ov.all = ov.Choices
	m.ov = &ov
	m.ov.filter()
}

// menu opens a list of choices under a title; done gets the chosen one's ID.
func (m *Model) menu(title string, choices []render.Choice, done func(*Model, string) tea.Cmd) {
	m.open(overlay{Overlay: render.Overlay{Title: []string{" " + title}, Choices: choices}, done: done})
}

// ask opens a yes or no question; yes runs on y.
func (m *Model) ask(question string, yes func(*Model) tea.Cmd) {
	m.open(overlay{kind: askKind, Overlay: render.Overlay{Body: []string{question + " [y/N]"}},
		done: func(m *Model, _ string) tea.Cmd { return yes(m) }})
}

// note shows text until a key is pressed.
func (m *Model) note(lines ...string) {
	m.open(overlay{kind: noteKind, Overlay: render.Overlay{Title: []string{" press a key · ↑ ↓ scroll"}, Body: lines}})
}

// busy shows text while job runs off the event loop. What job returns then runs on the model.
func (m *Model) busy(text string, job func() func(*Model) tea.Cmd) tea.Cmd {
	m.open(overlay{kind: waitKind, Overlay: render.Overlay{Title: []string{" " + text}, Body: []string{"esc stops waiting"}}})
	seq := m.ovSeq
	return func() tea.Msg { return doneMsg{seq, job()} }
}

func (m *Model) finished(msg doneMsg) tea.Cmd {
	if m.ov == nil || msg.seq != m.ovSeq { // every overlay opened has its own number
		return nil // the person left: what came back is not shown
	}
	m.ov = nil
	if msg.then == nil {
		return nil
	}
	return msg.then(m)
}

// filter keeps the choices that hold the typed text, and the highlight on its choice when it is still there.
func (ov *overlay) filter() {
	id := ""
	if ov.Selected < len(ov.Choices) {
		id = ov.Choices[ov.Selected].ID
	}
	ov.Choices = nil
	q := strings.ToLower(ov.Query)
	for _, c := range ov.all {
		if strings.Contains(strings.ToLower(c.Line.Text()), q) {
			ov.Choices = append(ov.Choices, c)
		}
	}
	ov.Selected = 0
	for i, c := range ov.Choices {
		if c.ID == id {
			ov.Selected = i
		}
	}
	ov.show()
}

// show draws the highlighted choice's preview.
func (ov *overlay) show() {
	if ov.preview != nil && ov.Selected < len(ov.Choices) {
		ov.Preview = ov.preview(ov.Choices[ov.Selected].ID, ov.step)
	}
}

func (ov *overlay) move(to int) {
	ov.Selected = max(min(to, len(ov.Choices)-1), 0)
	ov.show()
}

func (ov *overlay) highlight(id string) {
	for i, c := range ov.Choices {
		if c.ID == id {
			ov.move(i)
		}
	}
}

// answer closes the overlay and hands its answer on. No answer (nothing typed, nothing listed) is a cancel.
func (m *Model) answer(a string) tea.Cmd {
	ov := m.ov
	m.ov, m.ovLine = nil, ov.Selected
	if a == "" || ov.done == nil {
		return nil
	}
	return ov.done(m, a)
}

func (ov *overlay) picked() string {
	switch {
	case ov.free && ov.Query != "":
		return ov.Query
	case ov.Selected < len(ov.Choices):
		return ov.Choices[ov.Selected].ID
	}
	return ov.empty
}

// overlayKey is a key while an overlay is open.
func (m *Model) overlayKey(msg tea.KeyPressMsg) tea.Cmd {
	ov, k := m.ov, msg.String()
	switch ov.kind {
	case askKind:
		if k == "y" || k == "Y" {
			return m.answer("y")
		}
		m.ov = nil
	case noteKind:
		if !m.scrollNote(k) {
			m.ov = nil
		}
	case waitKind:
		if k == "esc" {
			m.ov = nil
		}
	default:
		return m.menuKey(k, msg.Text)
	}
	return nil
}

var noteSteps = map[string]int{"up": -1, "down": 1, "pgup": -10, "pgdown": 10}

func (m *Model) scrollNote(k string) bool {
	step, ok := noteSteps[k]
	if ok {
		m.scrollText(step)
	}
	return ok
}

// scrollText moves a message's text, between its first line and the position that shows its last.
func (m *Model) scrollText(step int) {
	m.ov.Scroll = min(max(m.ov.Scroll+step, 0), m.ov.MaxScroll(m.width, m.height))
}

var menuSteps = map[string]int{"up": -1, "down": 1, "pgup": -10, "pgdown": 10, "home": -1 << 20, "end": 1 << 20}

func (m *Model) menuKey(k, text string) tea.Cmd {
	ov := m.ov
	if step, ok := menuSteps[k]; ok {
		ov.move(ov.Selected + step)
		return nil
	}
	switch {
	case k == "enter":
		return m.answer(ov.picked())
	case k == "esc", k == "q" && !ov.Input:
		m.ov = nil
	case ov.Input:
		ov.edit(k, text)
	}
	return nil
}

// edit is a key in the typed text: tab takes the highlighted choice's text, as fzf's replace-query.
func (ov *overlay) edit(k, text string) {
	q := []rune(ov.Query)
	switch {
	case k == "backspace" && len(q) > 0:
		q = q[:len(q)-1]
	case k == "ctrl+u":
		q = nil
	case k == "tab" && ov.Selected < len(ov.Choices):
		ov.Query = ov.Choices[ov.Selected].Line.Text()
		return
	case !strings.ContainsAny(text, "\n\r\t"): // a key with no text adds none
		q = append(q, []rune(text)...)
	default:
		return
	}
	ov.Query = string(q)
	ov.filter()
}

// overlayClick is a click while an overlay is open: the left button takes the choice under it, the right one
// closes a menu, and any click closes a message.
func (m *Model) overlayClick(y int, button tea.MouseButton) tea.Cmd {
	ov := m.ov
	switch {
	case ov.kind == noteKind:
		m.ov = nil
	case ov.kind != menuKind:
	case button == tea.MouseRight:
		m.ov = nil
	case button == tea.MouseLeft:
		if i, ok := ov.Frame(m.width, m.height).ChoiceAt(y); ok {
			ov.Selected = i
			return m.answer(ov.Choices[i].ID)
		}
	}
	return nil
}

func (m *Model) overlayWheel(button tea.MouseButton) {
	step := map[tea.MouseButton]int{tea.MouseWheelUp: -1, tea.MouseWheelDown: 1}[button]
	if m.ov.kind == noteKind {
		m.scrollText(step)
		return
	}
	m.ov.move(m.ov.Selected + step)
}
