package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// paneTmux is a tmux server of the test's own, reached by a tmux stand-in first on PATH: never the person's.
func paneTmux(t *testing.T) (run func(args ...string) string, sh func(args ...string) (string, error)) {
	real, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("no tmux")
	}
	dir, err := os.MkdirTemp("/tmp", "ipt") // a socket's path has a short limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s")
	stand := filepath.Join(dir, "bin", "tmux")
	_ = os.MkdirAll(filepath.Dir(stand), 0o755)
	if err := os.WriteFile(stand, []byte("#!/bin/sh\nexec "+real+" -S "+sock+" -f /dev/null \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "PATH="+filepath.Dir(stand)+":"+os.Getenv("PATH"), "HOME="+dir, "TMUX=")
	run = func(args ...string) string {
		t.Helper()
		c := exec.Command(stand, args...)
		c.Env = env
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() { c := exec.Command(stand, "kill-server"); c.Env = env; _ = c.Run() }) // runs before RemoveAll
	sh = func(args ...string) (string, error) {
		c := exec.Command("/bin/sh", append([]string{"-c", PaneTheme, "pane-theme"}, args...)...)
		c.Env = env
		out, err := c.CombinedOutput()
		return string(out), err
	}
	return run, sh
}

func TestPaneThemeColorsEveryPaneOfTheNamedSessionsOnly(t *testing.T) {
	tmux, sh := paneTmux(t)
	tmux("new-session", "-d", "-s", "a", "sleep 60")
	tmux("split-window", "-t", "=a:", "sleep 60")
	tmux("new-session", "-d", "-s", "b c", "sleep 60") // a name with a space
	tmux("new-session", "-d", "-s", "mine", "sleep 60")
	palette := "#15161e #f7768e #9ece6a #e0af68 #7aa2f7 #bb9af7 #7dcfff #a9b1d6 #414868 #f7768e #9ece6a #e0af68 #7aa2f7 #bb9af7 #7dcfff #c0caf5"
	if out, err := sh("bg=#1a1b26,fg=#c0caf5", palette, "a", "b c", "gone"); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	panes := strings.Split(tmux("list-panes", "-a", "-F", "#{session_name}|#{pane_id}|#{pane_bg}|#{pane_fg}"), "\n")
	for _, p := range panes {
		f := strings.Split(p, "|")
		colored := f[2] == "#1a1b26" && f[3] == "#c0caf5"
		if (f[0] == "mine") == colored {
			t.Errorf("%s: bg %s fg %s", f[0], f[2], f[3])
		}
		if f[0] != "mine" && !strings.Contains(tmux("show-options", "-p", "-t", f[1], "pane-colours"), "pane-colours[15] \"#c0caf5\"") &&
			!strings.Contains(tmux("show-options", "-p", "-t", f[1], "pane-colours"), "pane-colours[15] #c0caf5") {
			t.Errorf("%s: %s", f[0], tmux("show-options", "-p", "-t", f[1], "pane-colours"))
		}
	}
	if out, err := sh("-", "-", "a", "b c"); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for _, p := range strings.Split(tmux("list-panes", "-a", "-F", "#{pane_id}|#{pane_bg}"), "\n") {
		f := strings.Split(p, "|")
		if f[1] != "default" || tmux("show-options", "-p", "-t", f[0]) != "" {
			t.Errorf("given back: %s %q", p, tmux("show-options", "-p", "-t", f[0]))
		}
	}
	if tmux("list-sessions", "-F", "#{session_name}") != "a\nb c\nmine" {
		t.Fatal("the sessions are all still there")
	}
}

func TestPaneThemeRefusesWhatIsNotAColor(t *testing.T) {
	_, sh := paneTmux(t)
	ok := "bg=#1a1b26,fg=#c0caf5"
	for _, args := range [][]string{{"bg=#1a1b26;kill-server", "-", "a"}, {ok, "#123456 \"x", "a"}, {"rm", "-"},
		{ok, "#123456", "a"}, {"-", "#123456", "a"}, {"bg=#1a1b26,fg=#c0caf5\nkill-server", "-", "a"}} {
		if out, err := sh(args...); err == nil {
			t.Errorf("%q passed: %s", args, out)
		}
	}
}
