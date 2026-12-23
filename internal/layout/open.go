package layout

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/victorlazari/iroost/internal/tmuxctl"
)

// open lays the window out: the panel on the left, the viewer on the right.
func (b *box) open([]string) int {
	id := itoa(b.pid)
	// A reused ID is a new panel: its first refresh only records, it starts wide, and it is not a browser's layout.
	b.sweep(nil)
	b.remove(id, "narrow", "fit", "remote", "goto")
	Splash(b.e, "open")
	if b.goos == "darwin" && isGhostty(b.e.Getenv) && b.e.Getenv("TMUX") == "" {
		return b.openGhostty(id)
	}
	return b.openTmux(id)
}

// openGhostty splits this pane; it becomes the viewer.
func (b *box) openGhostty(id string) int {
	term, err := b.ghostty("get id of focused terminal of selected tab of front window")
	if err != nil {
		return b.e.Die("cannot script Ghostty")
	}
	b.write(id, "mode", "ghostty")
	b.write(id, "vterm", term)
	me, err := b.ghostty(split(term, "left", b.me()+" _panel "+id, b.e.Getenv))
	if err != nil {
		return b.e.Die("cannot split the Ghostty pane")
	}
	b.write(id, "me", me)
	return b.replace([]string{b.e.Self, "_viewer", id}, b.environ())
}

// clipboard is the program that takes a copy on this computer; empty when only the terminal can.
func (b *box) clipboard() string {
	switch {
	case b.has("pbcopy"):
		return "pbcopy"
	case b.e.Getenv("WAYLAND_DISPLAY") != "" && b.has("wl-copy"):
		return "wl-copy"
	case b.e.Getenv("DISPLAY") != "" && b.has("xclip"):
		return "xclip -selection clipboard"
	}
	return ""
}

// chain joins tmux commands into one call.
func chain(commands ...[]string) []string {
	var argv []string
	for i, c := range commands {
		if i > 0 {
			argv = append(argv, ";")
		}
		argv = append(argv, c...)
	}
	return argv
}

// click is tmux's own double or triple click without its select-pane, which took the keyboard back from the viewer
// that a double-click on a row just gave it (a single click still selects the pane).
func click(button, what string) []string {
	return []string{"bind", "-n", button, "if", "-F", "#{||:#{pane_in_mode},#{mouse_any_flag}}", "send -M",
		"copy-mode -H ; send -X select-" + what + " ; run -d0.3 ; send -X copy-pipe-and-cancel"}
}

// serverOptions make the layout server one with no prefix key, so every key reaches the panel, the viewer or the
// agent, and the mouse picks a pane. Copies reach the terminal (set-clipboard).
func serverOptions() []string {
	return chain([]string{"set", "-g", "prefix", "None"}, []string{"set", "-g", "prefix2", "None"},
		[]string{"set", "-g", "mouse", "on"}, []string{"set", "-g", "status", "off"},
		[]string{"set", "-g", "escape-time", "10"}, []string{"set", "-g", "window-size", "smallest"},
		[]string{"set", "-g", "default-terminal", "tmux-256color"}, []string{"set", "-ga", "terminal-overrides", ",*:RGB"},
		[]string{"set", "-s", "set-clipboard", "on"}, []string{"set", "-s", "terminal-features[90]", "*:clipboard"},
		click("DoubleClick1Pane", "word"), click("TripleClick1Pane", "line"))
}

// hookEnv is what a hook's command starts with: tmux runs it in the server's environment, not this one's.
func (b *box) hookEnv() string {
	env := "IROOST_CONFIG=" + sh(b.e.Paths.Config) + " XDG_CACHE_HOME=" + sh(filepath.Dir(b.e.Paths.State)) +
		" IROOST_PANEL_WIDTH=" + itoa(b.sizes.panelW) + " IROOST_NARROW=" + itoa(b.sizes.narrow) + " "
	if s := b.e.Getenv("IROOST_TMUX_SOCKET"); s != "" {
		env += "IROOST_TMUX_SOCKET=" + sh(s) + " "
	}
	return env + b.me() + " "
}

func or(n, otherwise int) int {
	if n > 0 {
		return n
	}
	return otherwise
}

// startLayout starts the layout's session, with the viewer in it. The layout server exits with its last layout: a
// layout starting while it does (a browser reconnecting as its old layout ends) is refused ("server exited
// unexpectedly"), or its session goes with the server. So: try again.
func (b *box) startLayout(t func(...string) (string, error), session, id string) string {
	for try := 1; try <= 3; try++ {
		for n := 1; ; n++ {
			_, err := t("new-session", "-d", "-s", session, "-x", itoa(or(b.columns(), 200)), "-y", itoa(or(b.lines(), 50)),
				b.me()+" _viewer "+id)
			if err == nil {
				break
			}
			if n == 20 {
				return err.Error() + "; cannot start tmux"
			}
			b.sleep(250 * time.Millisecond)
		}
		_, _ = t(serverOptions()...)
		if _, err := t("has-session", "-t", "="+session); err == nil {
			return ""
		}
	}
	return "cannot start tmux"
}

// clearOld ends what an older layout left behind: its orphaned panels, and the layouts nobody is attached to, so
// their viewers stop holding sessions open.
func (b *box) clearOld(t func(...string) (string, error)) {
	b.reap(nil)
	idle, _ := t("list-sessions", "-F", "#{?session_attached,,#{session_name}}")
	for _, s := range strings.Fields(idle) {
		if layoutID(s) != "" {
			_, _ = t("kill-session", "-t", "="+s)
		}
	}
}

// hooks: narrow (a phone in a browser, a small terminal) shows one pane at a time, the panel first: fit runs on
// every attach and resize, so a phone turned sideways follows. A tap on the status line it shows over a session
// brings the panel back (back), also after `full` in a wide layout.
func (b *box) hooks(t func(...string) (string, error), session, id string) {
	if b.sizes.narrow > 0 {
		fit := "run-shell -b " + sh(b.hookEnv()+"_fit "+id)
		_, _ = t(chain([]string{"set-hook", "-t", session, "client-attached", fit},
			[]string{"set-hook", "-t", session, "client-resized", fit})...)
	}
	back := "run-shell " + sh(b.hookEnv()+"_back #{session_name}")
	var binds [][]string
	for _, where := range []string{"MouseDown1Status", "MouseDown1StatusLeft", "MouseDown1StatusRight", "MouseDown1StatusDefault"} {
		binds = append(binds, []string{"bind", "-n", where, back})
	}
	_, _ = t(chain(binds...)...)
}

// openTmux is a tmux layout on its own server; this terminal becomes its client.
func (b *box) openTmux(id string) int {
	if !b.has("tmux") {
		return b.e.Die("needs tmux")
	}
	t := func(args ...string) (string, error) { return b.tmux(append([]string{"-f", "/dev/null"}, args...)...) }
	session, remote := "iroost-"+id, b.e.Getenv("IROOST_REMOTE")
	b.clearOld(t)
	if why := b.startLayout(t, session, id); why != "" {
		return b.e.Die("%s", why)
	}
	// Copies made inside (the agent's own, or a session's tmux on any machine) arrive here as OSC 52: put them on
	// this computer's clipboard ourselves, since not every terminal does. This layout's own hook, not the server's:
	// a browser's layout on the same server sends them on to the browser's clipboard only.
	if clip := b.clipboard(); clip != "" && remote == "" {
		_, _ = t("set-hook", "-t", session, "pane-set-clipboard", "run-shell -b 'tmux save-buffer - | "+clip+"'")
	}
	// A browser's layout keeps its pick in the remote's .last, so a reconnecting browser comes back to it.
	if remote != "" {
		b.write(id, "remote", remote)
	}
	viewer, _ := t("display", "-p", "-t", session, "#{pane_id}")
	b.write(id, "mode", "tmux")
	b.write(id, "term", b.e.Getenv("TERM_PROGRAM"))
	b.write(id, "vterm", viewer)
	me, _ := t("split-window", "-hb", "-l", itoa(b.sizes.panelW), "-t", session, "-P", "-F", "#{pane_id}", b.me()+" _panel "+id)
	b.write(id, "me", me)
	b.hooks(t, session, id)
	// Closing the terminal window or the browser's tab ends this layout and detaches its viewer from any session.
	attach := [][]string{{"-f", "/dev/null", "attach", "-t", session}, {"set", "-t", session, "destroy-unattached", "on"}}
	if remote != "" {
		attach = append(attach, []string{"set", "-t", session, "@iroost_remote", remote})
	}
	return b.replace(tmuxctl.Argv(b.e.Getenv, chain(attach...)...), append(without(b.environ(), "TMUX"), "TMUX="))
}

// without is env without one variable.
func without(env []string, name string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, name+"=") {
			out = append(out, kv)
		}
	}
	return out
}
