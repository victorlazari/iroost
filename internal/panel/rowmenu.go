package panel

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/viewer"
	"github.com/victorlazari/iroost/scripts"
)

// rowMenu is a row's menu (m, the right button, enter on a heading): a session's, a profile's, a pull request's,
// or the pull requests' section's.
func (m *Model) rowMenu(key string) tea.Cmd {
	prof, name, session := viewer.SplitKey(key)
	switch {
	case session:
		if s, ok := m.board.Find(prof, name); ok {
			m.sessionMenu(key, m.profiles[prof], s)
		}
	case key == "+pr/":
		m.sectionMenu()
	case strings.HasPrefix(key, "+pr/"):
		if p, ok := m.pullRequest(strings.TrimPrefix(key, "+pr/")); ok {
			m.prMenu(p)
		}
	case profileOf(key) != "":
		if _, ok := m.profiles[prof]; ok {
			m.profileMenu(prof)
		}
	}
	return nil
}

func (m *Model) pullRequest(url string) (prs.PR, bool) {
	if m.prs != nil {
		for _, p := range m.prs.PRs {
			if p.URL == url {
				return p, true
			}
		}
	}
	return prs.PR{}, false
}

// The models a session starts with; term is a plain shell with no agent.
var models = map[string]bool{"opus": true, "sonnet": true, "agy": true, "opencode": true, "term": true}

// layoutActs are the menu lines that change the layout of the row they were opened on.
var layoutActs = map[string]func(*Model, string) bool{
	"prdn":     func(m *Model, _ string) bool { m.layout.MovePRs(+1); return true },
	"prup":     func(m *Model, _ string) bool { m.layout.MovePRs(-1); return true },
	"prless":   func(m *Model, _ string) bool { m.layout.StepPRMax(-1); return true },
	"prmore":   func(m *Model, _ string) bool { m.layout.StepPRMax(+1); return true },
	"prtoggle": func(m *Model, _ string) bool { m.togglePRs(); return true },
	"pup":      func(m *Model, p string) bool { return m.moveProfile(p, -1) },
	"pdn":      func(m *Model, p string) bool { return m.moveProfile(p, +1) },
	"pginc":    func(m *Model, p string) bool { m.layout.StepProfileGap(m.names, p, +1); return true },
	"pgdec":    func(m *Model, p string) bool { m.layout.StepProfileGap(m.names, p, -1); return true },
}

func (m *Model) sectionMenu() {
	c := []render.Choice{
		plain("prdn", "↓ move pull requests section down   (Alt-↓)"),
		plain("prup", "↑ move pull requests section up     (Alt-↑)"),
		plain("prless", "- fewer visible PR rows (scrollbar) (-)"),
		plain("prmore", "+ more visible PR rows              (+)"),
		plain("scrolldn", "▼ scroll pull requests down         (])"),
		plain("scrollup", "▲ scroll pull requests up           ([)"),
		plain("prtoggle", "⊟ collapse / expand pull requests"),
		plain("layout", "⇅ full sidebar layout & spacing     (l)"),
		plain("all", "open all your pull requests on GitHub"),
		plain("refresh", "refresh the list now"),
		cancelChoice,
	}
	m.menu(fmt.Sprintf("pull requests · gap %dL · max %d", m.layout.PRGap, m.layout.PRMax), c, func(m *Model, act string) tea.Cmd {
		switch act {
		case "scrolldn":
			return m.scroll("+pr/", +1)
		case "scrollup":
			return m.scroll("+pr/", -1)
		case "layout":
			return m.layoutMenu()
		case "all":
			return m.browse("https://github.com/pulls")
		case "refresh":
			return m.startRefresh(loud)
		}
		return m.layoutLine(act, "")
	})
}

func (m *Model) layoutLine(act, prof string) tea.Cmd {
	if f, ok := layoutActs[act]; ok {
		return m.arrange(f(m, prof))
	}
	return nil
}

func (m *Model) profileMenu(prof string) {
	c := []render.Choice{
		plain("pup", "↑ move profile up in sidebar        (Alt-↑)"),
		plain("pdn", "↓ move profile down in sidebar      (Alt-↓)"),
		plain("pginc", "+ add space above this profile      (+)"),
		plain("pgdec", "- reduce space above this profile   (-)"),
		plain("layout", "⇅ full sidebar layout & spacing     (l)"),
		plain("opus", "+ new Opus session here"),
		plain("sonnet", "+ new Sonnet session here"),
		plain("agy", "+ new Agy session here"),
		plain("opencode", "+ new opencode session here"),
		plain("term", "+ new terminal session here (no agent)"),
		plain("test", "test this machine"),
		plain("edit", "edit this profile…"),
		styled("remove", "remove this profile…", render.Red),
		plain("reload", "refresh"),
		cancelChoice,
	}
	gap := m.layout.Gap(prof, slices.Index(m.names, prof)+1)
	m.menu(fmt.Sprintf("%s · space above: %dL", prof, gap), c, func(m *Model, act string) tea.Cmd {
		switch {
		case models[act]:
			return m.newSession(newAsk{model: act, key: prof + "/", picked: true})
		case act == "layout":
			return m.layoutMenu()
		case act == "test":
			return m.iroost("testing "+prof+"…", "profile", "test", prof)
		case act == "edit":
			return m.opts.Exec(m.world.Edit(prof), func(error) tea.Msg { return editedMsg{} })
		case act == "remove":
			return m.removeProfile(prof)
		case act == "reload":
			return m.changed()
		}
		return m.layoutLine(act, prof)
	})
}

// editedMsg: `iroost profile edit` gave the terminal back.
type editedMsg struct{}

// iroost runs a bin/iroost command and shows what it printed.
func (m *Model) iroost(text string, args ...string) tea.Cmd {
	w := m.world
	return m.busy(text, func() func(*Model) tea.Cmd {
		out := w.Iroost(context.Background(), args...)
		return func(m *Model) tea.Cmd { m.note(lines(out)...); return m.changed() }
	})
}

// removeProfile takes a profile off the panel, after asking. The viewer moves first, to the first session of
// another profile (or to none), so it never stays on a session the panel no longer lists.
func (m *Model) removeProfile(prof string) tea.Cmd {
	m.ask("Remove profile "+prof+"? Its sessions keep running in tmux; the panel stops listing them.", func(m *Model) tea.Cmd {
		var cmds []tea.Cmd
		w, cur := m.world, m.target
		if profileOf(cur) == prof {
			if next := m.firstSession(func(key string) bool { return profileOf(key) != prof }); next != "" {
				m.want(next)
				cmds = append(cmds, m.show(next, true, false))
			} else {
				cmds = append(cmds, func() tea.Msg { w.Clear(cur); return nil })
			}
		}
		cmds = append(cmds, func() tea.Msg { w.RemoveProfile(prof); return nil }, m.changed())
		return tea.Sequence(cmds...)
	})
	return nil
}

// firstSession is the first listed session that keep accepts.
func (m *Model) firstSession(keep func(key string) bool) string {
	for _, it := range m.list.Items {
		if _, _, ok := viewer.SplitKey(it.Key); ok && keep(it.Key) {
			return it.Key
		}
	}
	return ""
}

func (m *Model) prMenu(p prs.PR) {
	c := []render.Choice{plain("open", "open in the browser"), plain("checks", "open its checks"), plain("files", "open its files"),
		plain("copy", "copy its link")}
	if p.Branch != "" {
		c = append(c, plain("copybranch", "copy its branch"))
	}
	c = append(c, plain("session", "new session on "+p.RepoName()), plain("review", "ask Claude to review it"))
	failing := p.Checks == "FAILURE" || p.Checks == "ERROR"
	if failing {
		c = append(c, plain("fix", "ask Claude to fix the failing checks"), plain("rerun", "re-run the failed checks"))
	}
	if p.Draft {
		c = append(c, plain("ready", "mark it ready for review"))
	}
	if p.Checks == "SUCCESS" && !p.Draft && p.Review != "CHANGES_REQUESTED" && p.Review != "REVIEW_REQUIRED" {
		c = append(c, styled("merge", "merge it (squash)…", render.Red))
	}
	c = append(c, styled("close", "close it…", render.Red), cancelChoice)
	m.menu("#"+p.Number+" "+p.Title, c, func(m *Model, act string) tea.Cmd { return m.prAct(act, p) })
}

const (
	reviewPrompt = "Review pull request #%[1]s of %[2]s (%[3]s). If this folder is not a clone of %[2]s, clone it first. " +
		"Check it out with gh pr checkout %[1]s, read the diff and the discussion, and report what you find, most severe first."
	fixPrompt = "The checks of pull request #%[1]s of %[2]s (%[3]s) are failing. If this folder is not a clone of %[2]s, clone it first. " +
		"Check it out with gh pr checkout %[1]s, find out why with gh pr checks %[1]s, fix it and push."
)

func (m *Model) prAct(act string, p prs.PR) tea.Cmd {
	if f, ok := prActs[act]; ok {
		return f(m, p)
	}
	return nil
}

// prActs are the lines of a pull request's menu.
var prActs = map[string]func(*Model, prs.PR) tea.Cmd{
	"open":       func(m *Model, p prs.PR) tea.Cmd { return m.browse(p.URL) },
	"checks":     func(m *Model, p prs.PR) tea.Cmd { return m.browse(p.URL + "/checks") },
	"files":      func(m *Model, p prs.PR) tea.Cmd { return m.browse(p.URL + "/files") },
	"copy":       func(m *Model, p prs.PR) tea.Cmd { return m.copy(p.URL) },
	"copybranch": func(m *Model, p prs.PR) tea.Cmd { return m.copy(p.Branch) },
	"session": func(m *Model, p prs.PR) tea.Cmd {
		return m.newSession(newAsk{model: "opus", key: "+pr/", name: p.RepoName()})
	},
	"review": func(m *Model, p prs.PR) tea.Cmd { return m.sessionOn(p, reviewPrompt) },
	"fix":    func(m *Model, p prs.PR) tea.Cmd { return m.sessionOn(p, fixPrompt) },
	"rerun": func(m *Model, p prs.PR) tea.Cmd {
		return m.gh("re-running the failed checks of #"+p.Number, func(ctx context.Context, w World) string {
			run := strings.TrimSpace(w.Output(ctx, "gh", "run", "list", "--repo", p.Repo, "--branch", p.Branch, "--status", "failure",
				"-L", "1", "--json", "databaseId", "-q", ".[0].databaseId"))
			return w.Output(ctx, "gh", "run", "rerun", run, "--failed", "--repo", p.Repo)
		})
	},
	"ready": func(m *Model, p prs.PR) tea.Cmd {
		return m.gh("marking #"+p.Number+" ready for review", ghRun("pr", "ready", p.Number, "--repo", p.Repo))
	},
	"merge": func(m *Model, p prs.PR) tea.Cmd {
		m.ask("Merge #"+p.Number+" of "+p.Repo+" (squash)?", func(m *Model) tea.Cmd {
			return m.gh("merging #"+p.Number, ghRun("pr", "merge", p.Number, "--repo", p.Repo, "--squash"))
		})
		return nil
	},
	"close": func(m *Model, p prs.PR) tea.Cmd {
		m.ask("Close #"+p.Number+" of "+p.Repo+" without merging?", func(m *Model) tea.Cmd {
			return m.gh("closing #"+p.Number, ghRun("pr", "close", p.Number, "--repo", p.Repo))
		})
		return nil
	},
}

// sessionOn starts an Opus session named after the pull request, with a prompt about it.
func (m *Model) sessionOn(p prs.PR, prompt string) tea.Cmd {
	return m.newSession(newAsk{model: "opus", key: "+pr/", name: p.RepoName() + "-pr" + p.Number,
		prompt: fmt.Sprintf(prompt, p.Number, p.Repo, p.URL)})
}

func ghRun(args ...string) func(context.Context, World) string {
	return func(ctx context.Context, w World) string { return w.Output(ctx, "gh", args...) }
}

// gh makes a change on GitHub where its answer can be read; the pull requests are asked for again after it.
func (m *Model) gh(what string, run func(context.Context, World) string) tea.Cmd {
	w := m.world
	return m.busy(what+" ...", func() func(*Model) tea.Cmd {
		out := run(context.Background(), w)
		return func(m *Model) tea.Cmd {
			m.note(append([]string{what + " ..."}, lines(out)...)...)
			return m.startRefresh(loud)
		}
	})
}

func (m *Model) sessionMenu(key string, p profile.Profile, s collect.Session) {
	c := []render.Choice{plain("view", "view it here"), plain("focus", "view it and type in it")}
	add := func(when bool, more ...render.Choice) {
		if when {
			c = append(c, more...)
		}
	}
	add(m.world.Mode() == "ghostty", plain("tab", "open it in a new Ghostty tab"))
	add(s.URL != "", plain("rc", "open its Remote Control link"), plain("copyrc", "copy its Remote Control link"))
	pr, hasPR := m.pullRequestOf(s)
	add(hasPR, plain("pr", "open its pull request #"+pr.Number))
	add(s.Dir != "", plain("github", "open its repository on GitHub"))
	add(m.world.Theme().Mode != "off", plain("pokemon", "choose its Pokémon"))
	add(true, plain("attach", "copy the attach command"))
	add(p.Type == profile.Local && s.Dir != "", plain("folder", "open its folder"))
	add(s.Dir != "", plain("termhere", "+ new terminal in this folder (no agent)"), plain("opushere", "+ another Opus session in this folder"),
		plain("sonnethere", "+ another Sonnet session in this folder"), plain("agyhere", "+ another Agy session in this folder"),
		plain("opencodehere", "+ another opencode session in this folder"))
	add(true, plain("term", "new terminal on this machine"), plain("opus", "new session on this machine"),
		plain("agy", "new Agy session on this machine"), plain("opencode", "new opencode session on this machine"))
	own := s.Model == "opencode" || s.Model == "agy"
	if s.State == collect.Work {
		add(own, plain("esc", "interrupt it (Esc)"))
		add(!own, plain("esc", "interrupt Claude (Esc)"))
	}
	end := "end it: close its tmux session…"
	switch {
	case own:
		end = "end it: stop " + s.Model + " and close its tmux session…"
	case s.Model != "shell":
		end = "end it: stop Claude and close its tmux session…"
	}
	add(true, plain("rename", "rename it"), styled("end", end, render.Red), cancelChoice)
	m.menu(s.Name, c, func(m *Model, act string) tea.Cmd { return m.sessionAct(act, onSession{key, p, s, pr}) })
}

// pullRequestOf is a session's pull request: one of yours on the same branch, in a repository named like its folder.
func (m *Model) pullRequestOf(s collect.Session) (prs.PR, bool) {
	if s.Branch == "" || m.prs == nil {
		return prs.PR{}, false
	}
	for _, p := range m.prs.PRs {
		if p.Branch == s.Branch && p.RepoName() == s.Repo() {
			return p, true
		}
	}
	return prs.PR{}, false
}

func (m *Model) sessionAct(act string, on onSession) tea.Cmd {
	if model, here := strings.CutSuffix(act, "here"); here {
		return m.start(Start{Profile: on.p, Model: model, Name: sessionName(path.Base(on.s.Dir)), Dir: on.s.Dir})
	}
	if models[act] {
		return m.newSession(newAsk{model: act, key: on.key, picked: true})
	}
	if f, ok := sessionActs[act]; ok {
		return f(m, on)
	}
	return nil
}

// onSession is the row a session's menu was opened on: its key, its machine, the session and its pull request.
type onSession struct {
	key string
	p   profile.Profile
	s   collect.Session
	pr  prs.PR
}

// sessionActs are the lines of a session's menu, but for the ones that start a session.
var sessionActs = map[string]func(*Model, onSession) tea.Cmd{
	"view":    func(m *Model, on onSession) tea.Cmd { return m.show(on.key, true, false) },
	"focus":   func(m *Model, on onSession) tea.Cmd { return m.show(on.key, true, true) },
	"tab":     func(m *Model, on onSession) tea.Cmd { return m.tab(on.key) },
	"rc":      func(m *Model, on onSession) tea.Cmd { return m.browse(on.s.URL) },
	"copyrc":  func(m *Model, on onSession) tea.Cmd { return m.copy(on.s.URL) },
	"pr":      func(m *Model, on onSession) tea.Cmd { return m.browse(on.pr.URL) },
	"github":  func(m *Model, on onSession) tea.Cmd { return m.openRepository(on.p, on.s.Dir) },
	"pokemon": func(m *Model, on onSession) tea.Cmd { return m.choosePokemon(on.key) },
	"attach":  func(m *Model, on onSession) tea.Cmd { return m.copy(attachCommand(on.p, on.s.Name)) },
	"folder":  func(m *Model, on onSession) tea.Cmd { return m.browse(on.s.Dir) },
	"esc": func(m *Model, on onSession) tea.Cmd {
		return m.onMachine(on.p, scripts.Interrupt, on.s.Name, on.s.Model)
	},
	"rename": func(m *Model, on onSession) tea.Cmd { return m.rename(on.key, on.p, on.s.Name) },
	"end":    func(m *Model, on onSession) tea.Cmd { return m.endSession(on.key) },
}

// attachCommand is what attaches a terminal of yours to the session, from this computer.
func attachCommand(p profile.Profile, session string) string {
	cmd := "tmux attach -t =" + session
	if p.Type == profile.Local {
		return cmd
	}
	ssh := "ssh "
	if p.Key != "" {
		ssh += "-i " + p.Key + " "
	}
	if p.Port != "" {
		ssh += "-p " + p.Port + " "
	}
	return ssh + "-t " + p.Host + " " + cmd
}

// onMachine runs a script on a profile's machine, off the event loop, and shows nothing.
func (m *Model) onMachine(p profile.Profile, script string, args ...string) tea.Cmd {
	w := m.world
	return func() tea.Msg { _, _ = w.Run(context.Background(), p, script, args...); return nil }
}

// openRepository opens the GitHub page of the repository a folder is a clone of.
func (m *Model) openRepository(p profile.Profile, dir string) tea.Cmd {
	w := m.world
	return func() tea.Msg {
		out, _ := w.Run(context.Background(), p, scripts.Origin, dir)
		if url := githubURL(strings.TrimSpace(out)); url != "" {
			w.Browse(url)
		}
		return nil
	}
}

// githubURL is the web address of a Git remote on GitHub; empty for any other remote.
func githubURL(remote string) string {
	remote = strings.TrimSuffix(remote, ".git")
	for _, pre := range []string{"git@github.com:", "ssh://git@github.com/"} {
		if rest, ok := strings.CutPrefix(remote, pre); ok {
			remote = "https://github.com/" + rest
		}
	}
	if !strings.HasPrefix(remote, "https://") {
		return ""
	}
	return remote
}

// tab is t: the session in a new Ghostty tab; in the tmux layout, in the viewer with the keyboard.
func (m *Model) tab(key string) tea.Cmd {
	if _, _, ok := viewer.SplitKey(key); !ok {
		return nil
	}
	if m.world.Mode() == "ghostty" {
		return m.quietly("_tab", m.opts.ID, key)
	}
	return m.show(key, true, true)
}

// openLink is o: a session's Remote Control link, or a pull request, in the browser.
func (m *Model) openLink(key string) tea.Cmd {
	if url, ok := strings.CutPrefix(key, "+pr/"); ok {
		return m.browse(url)
	}
	prof, name, _ := viewer.SplitKey(key)
	s, _ := m.board.Find(prof, name)
	return m.browse(s.URL)
}
