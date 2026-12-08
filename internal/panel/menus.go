package panel

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/scripts"
)

// keysHelp is the ? key: the keys, until a key is pressed.
func (m *Model) keysHelp() tea.Cmd {
	m.note(strings.Split(strings.Trim(scripts.Keys, "\n"), "\n")...)
	return nil
}

// footerMenu is [≡ menu]: what the footer's buttons would be, as a list, so a narrow panel never cuts them.
func (m *Model) footerMenu() tea.Cmd {
	lock := "🔒 lock keyboard shortcuts & typing"
	if m.locked {
		lock = "🔓 unlock keyboard shortcuts & typing"
	}
	c := []render.Choice{
		plain("opus", "+ new Opus session          (n)"),
		plain("sonnet", "+ new Sonnet session        (s)"),
		plain("agy", "+ new Agy session           (a)"),
		plain("opencode", "+ new opencode session      (c)"),
		plain("term", "+ new terminal (no agent)"),
		plain("layout", "⇅ layout: sections & gaps   (l)"),
		plain("refresh", "↻ refresh list now          (r)"),
		plain("web", "⇄ remote panel in browser   (w)"),
		plain("keylock", lock),
		plain("clickfocus", m.clickFocusChoice()),
	}
	if m.world.Mode() == "tmux" {
		c = append(c, plain("full", "⤢ full viewer (hide panel)  (f)"))
	}
	c = append(c, plain("colors", "🎨 color theme: "+m.colors.Name),
		plain("theme", "◐ Enable / disable theme"),
		plain("keys", "? keyboard shortcuts        (?)"),
		styled("quit", "✕ quit panel                (q)", render.Red), cancelChoice)
	m.menu("iroost menu", c, (*Model).footerAct)
	return nil
}

var footerActs = map[string]func(*Model) tea.Cmd{
	"layout":     (*Model).layoutMenu,
	"refresh":    func(m *Model) tea.Cmd { return m.startRefresh(loud) },
	"web":        (*Model).webMenu,
	"keylock":    (*Model).toggleLock,
	"full":       func(m *Model) tea.Cmd { return m.quietly("_full", m.opts.ID) },
	"colors":     (*Model).colorsMenu,
	"clickfocus": (*Model).toggleClickFocus,
	"theme":      (*Model).themeMenu,
	"keys":       (*Model).keysHelp,
	"quit":       func(*Model) tea.Cmd { return tea.Quit },
}

func (m *Model) footerAct(act string) tea.Cmd {
	if models[act] {
		return m.newSession(newAsk{model: act, key: m.selKey})
	}
	if f, ok := footerActs[act]; ok {
		return f(m)
	}
	return nil
}

// toggleLock locks or unlocks the keyboard shortcuts: locked, only the mouse works, and this menu unlocks.
func (m *Model) toggleLock() tea.Cmd {
	m.locked = !m.locked
	w, locked := m.world, m.locked
	return func() tea.Msg { w.SetLocked(locked); return nil }
}

// themeMenu turns the Pokémon theme on (sprites or text tags) or off, for good.
func (m *Model) themeMenu() tea.Cmd {
	th := m.world.Theme()
	title := "Enable / disable theme"
	if th.Forced != "" {
		title += " (IROOST_POKEMON=" + th.Forced + " in your shell wins over this)"
	}
	var c []render.Choice
	for _, o := range [][2]string{{"sprite", "on, with sprites"}, {"text", "on, text tags only"}, {"off", "off"}} {
		mark := render.Span{Text: "  "}
		if o[0] == th.Mode {
			mark = render.Span{Text: "● ", Style: render.Green}
		}
		c = append(c, render.Choice{ID: o[0], Line: render.Line{mark, {Text: o[1]}}})
	}
	m.menu(title, append(c, cancelChoice), func(m *Model, mode string) tea.Cmd {
		if mode == "cancel" {
			return nil
		}
		w := m.world
		return tea.Sequence(func() tea.Msg { w.SetTheme(mode); return nil }, m.retheme())
	})
	return nil
}

// layoutMenu is l: the sidebar's sections, order and spacing. It stays open, on the same line, until done.
func (m *Model) layoutMenu() tea.Cmd { m.openLayout("prdn"); return nil }

// openLayout opens it with the highlight on line at, or on the line that took its place (the one the last menu
// was left on).
func (m *Model) openLayout(at string) {
	l := m.layout
	cap := "auto-fit"
	if l.SessMax != 0 {
		cap = fmt.Sprintf("%d rows", l.SessMax)
	}
	fold := "collapse"
	if l.PRMax == 0 {
		fold = "expand"
	}
	hint := func(mark render.Style, glyph, text, note string) render.Line {
		return render.Line{{Text: glyph, Style: mark}, {Text: " " + text}, {Text: note, Style: render.Dim}}
	}
	prs := fmt.Sprintf("(gap %dL, max %d PRs · Alt-", l.PRGap, l.PRMax)
	c := []render.Choice{
		{ID: "prdn", Line: hint(render.Cyan, "↓", "move pull requests down   ", prs+"↓)")},
		{ID: "prup", Line: hint(render.Cyan, "↑", "move pull requests up     ", prs+"↑)")},
		{ID: "prless", Line: hint(render.Cyan, "-", "fewer visible PR rows     ", fmt.Sprintf("(now %d · adds scrollbar · -)", l.PRMax))},
		{ID: "prmore", Line: hint(render.Cyan, "+", "more visible PR rows      ", fmt.Sprintf("(now %d · +)", l.PRMax))},
		plain("prtoggle", "⊟ "+fold+" pull requests"),
		{ID: "sesscap", Line: render.Line{{Text: "↕ max visible sessions: " + cap + " "}, {Text: "(cycle auto / 3 / 5 / 8)", Style: render.Dim}}},
	}
	for i, p := range m.names {
		g, nth := l.Gap(p, i+1), fmt.Sprintf("(#%d in sidebar)", i+1)
		if i > 0 {
			c = append(c, render.Choice{ID: "pup:" + p, Line: hint(render.Green, "↑", "move profile "+p+" up       ", nth)})
		}
		if i < len(m.names)-1 {
			c = append(c, render.Choice{ID: "pdn:" + p, Line: hint(render.Green, "↓", "move profile "+p+" down     ", nth)})
		}
		now := fmt.Sprintf("(now %dL)", g)
		c = append(c, render.Choice{ID: "pginc:" + p, Line: hint(render.Plain, "+", "more space above "+p+"      ", now)},
			render.Choice{ID: "pgdec:" + p, Line: hint(render.Plain, "-", "less space above "+p+"      ", now)})
	}
	c = append(c, plain("reset", "↺ reset layout & spacing to defaults"), styled("done", "✓ done", render.Dim))
	m.menu(fmt.Sprintf("sidebar layout · PR gap:%dL max:%d · sessions:%s", l.PRGap, l.PRMax, cap), c, (*Model).layoutAct)
	m.ov.move(m.ovLine)
	m.ov.highlight(at)
}

var sessCaps = map[int]int{0: 3, 3: 5, 5: 8}

// layoutAct applies one line of the layout menu and opens the menu again, where it was.
func (m *Model) layoutAct(act string) tea.Cmd {
	if act == "done" {
		return nil
	}
	what, prof, _ := strings.Cut(act, ":")
	step, ok := layoutSteps[what]
	cmd := m.arrange(ok && step(m, prof))
	m.openLayout(act)
	return cmd
}

// layoutSteps are the layout menu's lines: each changes the layout, and says whether the list's order changed.
var layoutSteps = map[string]func(m *Model, prof string) bool{
	"prdn":     func(m *Model, _ string) bool { m.layout.MovePRs(+1); return true },
	"prup":     func(m *Model, _ string) bool { m.layout.MovePRs(-1); return true },
	"prless":   func(m *Model, _ string) bool { m.layout.StepPRMax(-1); return true },
	"prmore":   func(m *Model, _ string) bool { m.layout.StepPRMax(+1); return true },
	"prtoggle": func(m *Model, _ string) bool { m.togglePRs(); return true },
	"sesscap": func(m *Model, _ string) bool {
		m.layout.SessMax, m.sessScroll = sessCaps[m.layout.SessMax], 0
		return true
	},
	"pup":   func(m *Model, prof string) bool { return m.moveProfile(prof, -1) },
	"pdn":   func(m *Model, prof string) bool { return m.moveProfile(prof, +1) },
	"pginc": func(m *Model, prof string) bool { m.layout.StepProfileGap(m.names, prof, +1); return true },
	"pgdec": func(m *Model, prof string) bool { m.layout.StepProfileGap(m.names, prof, -1); return true },
	"reset": func(m *Model, _ string) bool {
		m.layout, m.sessScroll, m.prScroll = profile.Layout{PRGap: 3, PRMax: 10}, 0, 0
		return true
	},
}

// togglePRs collapses the pull requests, or shows them again.
func (m *Model) togglePRs() {
	if m.layout.PRMax == 0 {
		m.layout.PRMax = 10
	} else {
		m.layout.PRMax = 0
	}
}

func (m *Model) moveProfile(prof string, delta int) bool {
	if !m.layout.MoveProfile(m.names, prof, delta) {
		return false
	}
	m.names = append([]string(nil), m.layout.Order...)
	return true
}

// webMenu is w: the panel in a browser. Off: turn it on, after asking who may open it. On: copy the URL or the
// password, see who is connected, rotate the password, turn it off. A browser's own panel copies and sees who, never
// more: it cannot switch off the remote it is using.
func (m *Model) webMenu() tea.Cmd {
	w := m.world
	return m.busy("remote panel…", func() func(*Model) tea.Cmd {
		r := w.Remote()
		return func(m *Model) tea.Cmd { return m.openWeb(r) }
	})
}

func (m *Model) openWeb(r Remote) tea.Cmd {
	browser := m.world.Browser()
	switch {
	case !r.On && browser:
		m.note("remote is off")
		return nil
	case !r.On:
		m.open(overlay{Overlay: render.Overlay{Input: true, Prompt: "allowed in › ", Query: r.Allow,
			Title: []string{"Tailscale logins allowed in (comma-separated)", "enter turns the remote on · esc cancels",
				"nothing typed: this machine's own Tailscale login"}},
			free: true, empty: "-", done: func(m *Model, allow string) tea.Cmd {
				if allow == "-" {
					return m.remote("on") // iroost remote on then takes this machine's login
				}
				return m.remote("on", "--allow", allow)
			}})
		return nil
	}
	n := "1 browser"
	if r.Browsers != 1 {
		n = fmt.Sprintf("%d browsers", r.Browsers)
	}
	c := []render.Choice{plain("url", "copy the URL"), plain("password", "copy the password"), plain("who", "who is connected")}
	if !browser {
		c = append(c, styled("rotate", "rotate the password: logs every browser out…", render.Red), styled("off", "turn it off…", render.Red))
	}
	m.menu("web · on until "+r.Expires.Format("15:04")+" · "+n, append(c, cancelChoice), func(m *Model, act string) tea.Cmd {
		return m.webAct(act, r, n)
	})
	return nil
}

func (m *Model) webAct(act string, r Remote, browsers string) tea.Cmd {
	switch act {
	case "url":
		return tea.Batch(m.copy(r.URL), m.flash("copied the URL"))
	case "password":
		return tea.Batch(m.copy(r.Password), m.flash("copied the password"))
	case "who":
		return m.remote("who")
	case "rotate", "off":
		if r.Browsers == 0 {
			return m.remote(act)
		}
		q := browsers + " will be logged out. Turn it off?"
		if act == "rotate" {
			q = browsers + " will be logged out. Rotate the password?"
		}
		m.ask(q, func(m *Model) tea.Cmd { return m.remote(act) })
	}
	return nil
}

// remote runs `iroost remote ...` and shows what it printed.
func (m *Model) remote(args ...string) tea.Cmd {
	w := m.world
	return m.busy("iroost remote "+args[0]+"…", func() func(*Model) tea.Cmd {
		out := w.Iroost(context.Background(), append([]string{"remote"}, args...)...)
		return func(m *Model) tea.Cmd { m.note(lines(out)...); return m.changed() }
	})
}

// lines is a command's output as a message's lines, without the control characters a terminal would act on.
func lines(out string) []string {
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' || r == 0x7f {
			return -1
		}
		return r
	}, out)
	return strings.Split(strings.TrimRight(clean, "\n"), "\n")
}

// flash shows a word in the footer for a moment (copied…).
func (m *Model) flash(text string) tea.Cmd {
	m.status = text
	return m.opts.After(doneFor*2, settleMsg{})
}

// copy puts text on the clipboard of the computer in front of the person: this one's, or the browser's (a
// browser's panel, and wherever only the terminal can copy: OSC 52, through the renderer).
func (m *Model) copy(text string) tea.Cmd {
	w := m.world
	if w.Browser() {
		return tea.SetClipboard(text)
	}
	return func() tea.Msg {
		if w.Copy(text) {
			return nil
		}
		return tea.SetClipboard(text)()
	}
}

func (m *Model) browse(url string) tea.Cmd {
	if url == "" {
		return nil
	}
	w := m.world
	return func() tea.Msg { w.Browse(url); return nil }
}
