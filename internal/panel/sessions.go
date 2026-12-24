package panel

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/viewer"
	"github.com/victorlazari/iroost/scripts"
)

// newAsk is a request for a new session, as far as the person has answered it.
type newAsk struct {
	model  string
	key    string // the row it was asked from: its profile is the first machine offered
	picked bool   // asked from a row's own menu: its profile is the machine, with no second question
	name   string // empty: ask for it
	prompt string // the agent's first message
}

// newSession starts a session: on which machine (asked when several answer and no row's menu named one), under
// which name (typed, or a repository clicked), then it shows in the viewer.
func (m *Model) newSession(a newAsk) tea.Cmd {
	all := m.answering()
	prof := profileOf(a.key)
	_, known := m.profiles[prof]
	if !known {
		prof = first(all)
	}
	switch {
	case prof == "":
		m.note("no profiles yet: iroost profile add")
		return nil
	case len(all) > 1 && !(a.picked && known):
		// Several machines: confirm which one, starting from the highlighted row's.
		c := []render.Choice{plain(prof, prof)}
		for _, p := range all {
			if p != prof {
				c = append(c, plain(p, p))
			}
		}
		m.open(overlay{Overlay: render.Overlay{Input: true, Prompt: "new " + a.model + " on › ", Choices: c,
			Title: []string{"click a machine · esc cancels"}}, done: func(m *Model, prof string) tea.Cmd { return m.nameSession(a, prof) }})
		return nil
	}
	return m.nameSession(a, prof)
}

// answering is the machines that answered a refresh, or every profile before the first answer.
func (m *Model) answering() []string {
	var all []string
	for _, r := range m.rows() {
		// A machine listed only to say it does not answer has nothing to start a session on.
		if m.board.Heard(r.Profile) {
			all = append(all, r.Profile)
		}
	}
	if len(all) == 0 {
		return m.names
	}
	return all
}

func first(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// nameSession asks the session's name: type one and press enter, or click a repository. Enter with nothing typed
// takes the highlighted one; tab copies it to edit.
func (m *Model) nameSession(a newAsk, prof string) tea.Cmd {
	p := m.profiles[prof]
	if a.name != "" {
		return m.start(Start{Profile: p, Model: a.model, Name: a.name, Prompt: a.prompt})
	}
	w := m.world
	return m.busy("repositories on "+prof+"…", func() func(*Model) tea.Cmd {
		out, _ := w.Run(context.Background(), p, scripts.Exp+scripts.Repos, p.Repos)
		return func(m *Model) tea.Cmd {
			var c []render.Choice
			for _, repo := range strings.Fields(out) {
				c = append(c, plain(repo, repo))
			}
			m.open(overlay{Overlay: render.Overlay{Input: true, Prompt: "new " + a.model + " on " + prof + " › ", Choices: c,
				Title: []string{"type a name ↵ or click a repo", "repos open in their own folder"}}, free: true,
				done: func(m *Model, name string) tea.Cmd {
					return m.start(Start{Profile: p, Model: a.model, Name: name, Prompt: a.prompt})
				}})
			return nil
		}
	})
}

const badName = `.:/|` // tmux's own separators, and the row key's

// sessionName is a folder's name as a session's: tmux's separators become dashes.
func sessionName(folder string) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(badName, r) {
			return '-'
		}
		return r
	}, folder)
	if name == "" {
		return "session"
	}
	return name
}

// start starts a session in the background and goes back to the list as soon as tmux has it: the viewer shows the
// agent starting in it, and the highlight moves to its row once a refresh lists it.
func (m *Model) start(s Start) tea.Cmd {
	if strings.ContainsAny(s.Name, badName) {
		m.note(`session names cannot contain ".", ":", "/" or "|"`)
		return nil
	}
	w := m.world
	return m.busy("starting "+s.Name+" on "+s.Profile.Name+"…", func() func(*Model) tea.Cmd {
		key, log, err := w.Start(context.Background(), s)
		return func(m *Model) tea.Cmd {
			if err != nil {
				m.note(append([]string{"could not start " + s.Name + ":"}, lines(log)...)...)
				return nil
			}
			m.want(key)
			return tea.Sequence(m.show(key, true, false), m.changed())
		}
	})
}

// rename asks a session's new name and gives it; the viewer and the highlight follow the session.
func (m *Model) rename(key string, p profile.Profile, name string) tea.Cmd {
	m.open(overlay{Overlay: render.Overlay{Input: true, Prompt: "Rename " + name + " to: ", Title: []string{"enter renames it · esc cancels"}},
		free: true, done: func(m *Model, to string) tea.Cmd { return m.renameTo(key, p, name, to) }})
	return nil
}

func (m *Model) renameTo(key string, p profile.Profile, name, to string) tea.Cmd {
	switch {
	case to == name:
		return nil
	case strings.ContainsAny(to, badName):
		m.note(`names cannot contain ".", ":", "/" or "|"`)
		return nil
	}
	w, renamed := m.world, p.Name+"/"+to
	return m.busy("renaming "+name+"…", func() func(*Model) tea.Cmd {
		_, err := w.Run(context.Background(), p, scripts.Rename, name, to)
		if err != nil {
			return func(m *Model) tea.Cmd { m.note("could not rename " + name + " to " + to); return nil }
		}
		w.Renamed(key, renamed)
		return func(m *Model) tea.Cmd {
			if m.selKey == key {
				m.want(renamed)
			}
			return m.changed()
		}
	})
}

// endSession is x and the menu's "end it": after a yes, the viewer moves to the first session left, the row goes
// at once, and the machine is told in the background; the refresh that follows shows what it really has.
func (m *Model) endSession(key string) tea.Cmd {
	prof, name, ok := viewer.SplitKey(key)
	if !ok {
		return nil
	}
	m.ask("End '"+name+"' on "+prof+"? Claude stops and its tmux session closes.", func(m *Model) tea.Cmd {
		w, p := m.world, m.profiles[prof]
		next := m.firstSession(func(k string) bool { return k != key })
		m.board.Drop(prof, name)
		end := func() tea.Msg { w.End(context.Background(), p, name); return refreshMsg{again} }
		if next == "" {
			return tea.Batch(m.rebuild(), end)
		}
		m.want(next)
		// The viewer moves first, so it is never left on a session that is gone.
		return tea.Sequence(m.show(next, true, false), tea.Batch(m.rebuild(), end))
	})
	return nil
}
