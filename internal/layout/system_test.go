package layout

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

// A layout on a real tmux server: this test's own (never the layouts' server, never the default one), ended when
// the test ends. A stand-in plays iroost in the panes and the hooks: it notes how it was called, and waits.
func realLayout(t *testing.T) (*box, string, func(args ...string) string) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	t.Setenv("TMUX", "")
	os.Unsetenv("TMUX")
	os.Unsetenv("TMUX_PANE")
	socket := fmt.Sprintf("iroost-p3-layout-%d", os.Getpid())
	dir := t.TempDir()
	app := filepath.Join(dir, "my app") // a path with a space: every command line that names it must quote it
	paths := profile.Paths{Config: filepath.Join(dir, "config"), Profiles: filepath.Join(dir, "config/profiles"),
		State: filepath.Join(dir, "cache/iroost")}
	for _, d := range []string{app, paths.Profiles, paths.State} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	self, log := filepath.Join(app, "iroost"), filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$* config=$IROOST_CONFIG cache=$XDG_CACHE_HOME width=$IROOST_PANEL_WIDTH narrow=$IROOST_NARROW socket=$IROOST_TMUX_SOCKET\" >>" +
		sh(log) + "\ncase $1 in _panel|_viewer) exec sleep 300 ;; esac\n"
	if err := os.WriteFile(self, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	getenv := env("IROOST_TMUX_SOCKET", socket, "TERM_PROGRAM", "test-term")
	e := &cli.Env{Getenv: getenv, Stdout: io.Discard, Stderr: os.Stderr, Paths: paths, Home: dir, Self: self}
	b := system(e)
	b.goos, b.pid = "linux", 31337
	b.sizes = sizes{panelW: 56, narrow: 86}
	b.columns, b.lines = func() int { return 60 }, func() int { return 30 }
	// Never this computer's real processes, Ghostty or layouts: tmux is named with this test's socket here, not
	// through the function a real layout asks.
	b.procs = func() []proc { return nil }
	b.adopter = func() int { return 1 }
	b.signal = func(int, syscall.Signal) error { return nil }
	b.osascript = func(string) (string, error) { return "", os.ErrPermission }
	b.tmux = func(args ...string) (string, error) {
		return output(nil, append([]string{"tmux", "-L", socket}, args...)...)
	}
	tm := func(args ...string) string {
		out, _ := exec.Command("tmux", append([]string{"-L", socket}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() {
		tm("kill-server")
		tmp := os.Getenv("TMUX_TMPDIR")
		if tmp == "" {
			tmp = "/tmp"
		}
		os.Remove(filepath.Join(tmp, fmt.Sprintf("tmux-%d", os.Getuid()), socket)) // the server's socket file
		if out, err := exec.Command("tmux", "-L", socket, "ls").CombinedOutput(); err == nil {
			t.Errorf("the test's tmux server is still there: %s", out)
		}
	})
	return b, log, tm
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("never: %s", what)
}

func TestARealTmuxLayout(t *testing.T) {
	b, log, tm := realLayout(t)
	var became, env []string
	b.replace = func(argv, e []string) int { became, env = argv, e; return 0 }
	if code := b.open(nil); code != 0 {
		t.Fatalf("open: %d", code)
	}
	id, session := "31337", "iroost-31337"

	// Two panes: the panel on the left, 56 columns, started as this iroost's _panel; the viewer on the right.
	panes := tm("list-panes", "-t", session, "-F", "#{pane_id} #{pane_left} #{pane_width}")
	me, viewer := b.read(id, "me"), b.read(id, "vterm")
	if panes != me+" 0 56\n"+viewer+" 57 3" || me == "" || viewer == "" || b.mode(id) != "tmux" || b.read(id, "term") != "test-term" {
		t.Fatalf("panes %q, panel %q, viewer %q, mode %q", panes, me, viewer, b.mode(id))
	}
	waitFor(t, "the panes run this iroost", func() bool {
		said := readRaw(log)
		return strings.Contains(said, "_viewer 31337 ") && strings.Contains(said, "_panel 31337 ")
	})
	// The server: no prefix key, the mouse on, no status line.
	for option, want := range map[string]string{"prefix": "None", "mouse": "on", "status": "off", "window-size": "smallest"} {
		if got := tm("show", "-gv", option); got != want {
			t.Errorf("%s is %q, want %q", option, got, want)
		}
	}
	if hooks := tm("show-hooks", "-t", session); !strings.Contains(hooks, "client-attached") || !strings.Contains(hooks, "client-resized") {
		t.Errorf("hooks: %s", hooks)
	}
	if keys := tm("list-keys", "-T", "root"); !strings.Contains(keys, "MouseDown1StatusDefault") || !strings.Contains(keys, "_back") {
		t.Errorf("binds: %s", keys)
	}
	if n := len(became); n < 9 || became[n-9] != "attach" || env[len(env)-1] != "TMUX=" {
		t.Errorf("became %q", became)
	}

	// The fit hook runs this iroost, whatever its path, with the folders and widths of the panel that set it.
	tm("set-hook", "-R", "-t", session, "client-resized")
	want := "_fit 31337 config=" + b.e.Paths.Config + " cache=" + filepath.Dir(b.e.Paths.State) + " width=56 narrow=86 socket=" +
		b.e.Getenv("IROOST_TMUX_SOCKET")
	waitFor(t, "the hook ran: "+want, func() bool { return strings.Contains(readRaw(log), want) })

	zoom := func() string { return tm("display", "-p", "-t", session, "#{window_zoomed_flag} #{pane_id}") }
	// 60 columns is under 86: the panel alone.
	if b.fit([]string{id}); zoom() != "1 "+me || !b.exists(id, "narrow") {
		t.Fatalf("narrow: zoom %q", zoom())
	}
	// Focus: the viewer alone, with the line that brings the panel back.
	if b.focus([]string{id}); zoom() != "1 "+viewer || tm("show", "-v", "-t", session, "status") != "on" {
		t.Fatalf("focus: zoom %q, status %q", zoom(), tm("show", "-v", "-t", session, "status"))
	}
	if got := tm("show", "-v", "-t", session, "status-left"); got != "◀ panel · tap here" {
		t.Errorf("status line %q", got)
	}
	// A tap on that line: the panel alone again, the line gone.
	if b.back([]string{session}); zoom() != "1 "+me || tm("show", "-v", "-t", session, "status") != "off" {
		t.Fatalf("back: zoom %q", zoom())
	}
	// A browser's narrow layout names what it shows in its title.
	b.write(id, "remote", "0a-1")
	os.MkdirAll(b.state("remote"), 0o755)
	os.WriteFile(b.state("raw-mac"), []byte("s1\x1fwait\n"), 0o644)
	b.fit([]string{id})
	b.remoteLast(id, "mac/s1")
	title := func() string { return tm("display", "-p", "-t", session, "#{T:set-titles-string}") }
	if got := title(); got != "iroost|list|id=31337" {
		t.Errorf("the list's title %q", got)
	}
	b.focus([]string{id})
	if got := title(); got != "iroost|view|mac/s1|wait|id=31337" {
		t.Errorf("a session's title %q", got)
	}
	if tm("show", "-v", "-t", session, "status") != "off" {
		t.Error("a browser's layout shows no status line: its page has a back button")
	}
	// Wide: side by side again, the panel 56 columns.
	tm("resize-window", "-t", session, "-x", "200", "-y", "50")
	b.fit([]string{id})
	if got := tm("list-panes", "-t", session, "-F", "#{window_zoomed_flag} #{pane_width}"); !strings.HasPrefix(got, "0 56\n") || b.exists(id, "narrow") {
		t.Fatalf("wide: %q", got)
	}
	if got := title(); got != "iroost|wide|mac/s1|wait|id=31337" {
		t.Errorf("a wide browser's title %q", got)
	}
	// full: the viewer alone; back: beside the panel again.
	b.full([]string{id})
	if zoom() != "1 "+viewer {
		t.Fatalf("full: %q", zoom())
	}
	b.back([]string{session})
	if got := zoom(); !strings.HasPrefix(got, "0 ") {
		t.Fatalf("back after full: %q", got)
	}

	// The viewer pane was closed: a new one opens right of the panel.
	tm("kill-pane", "-t", viewer)
	if b.respawn([]string{id}); b.read(id, "vterm") == viewer || b.read(id, "vterm") == "" {
		t.Fatalf("respawn: viewer %q", b.read(id, "vterm"))
	}
	if got := tm("list-panes", "-t", session, "-F", "#{pane_id}"); got != me+"\n"+b.read(id, "vterm") {
		t.Errorf("panes after respawn: %q", got)
	}

	// quit ends the layout; close ends the server.
	b.quit([]string{id})
	if got := tm("has-session", "-t", "="+session); got == "" {
		t.Error("quit left the layout")
	}
	tm("new-session", "-d", "-s", "iroost-9")
	b.close(nil)
	if _, err := exec.Command("tmux", "-L", b.e.Getenv("IROOST_TMUX_SOCKET"), "ls").CombinedOutput(); err == nil {
		t.Error("close left the layouts' server")
	}
}
