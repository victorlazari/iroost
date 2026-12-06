package layout

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
)

func TestOpenInGhosttySplitsThePaneAndBecomesTheViewer(t *testing.T) {
	w := fake(t, "TERM_PROGRAM", "ghostty", "GH_TOKEN", "t")
	w.goos = "darwin"
	w.osaOut = []string{"TERM-1", "PANEL-1"}
	splashed := ""
	Splash = func(_ *cli.Env, mode string) { splashed = mode }
	defer func() { Splash = func(*cli.Env, string) {} }()
	for _, stale := range []string{"narrow", "remote"} {
		w.write("4242", stale, "x")
	}
	os.Mkdir(w.file("4242", "fit"), 0o755)
	if code := w.open(nil); code != 0 {
		t.Fatal(code, w.errs.String())
	}
	want := []string{tell("get id of focused terminal of selected tab of front window"),
		tell(split("TERM-1", "left", "/opt/iroost _panel 4242", w.e.Getenv))}
	if !reflect.DeepEqual(w.scripts, want) {
		t.Fatalf("scripts:\n%s", strings.Join(w.scripts, "\n---\n"))
	}
	if w.mode("4242") != "ghostty" || w.read("4242", "vterm") != "TERM-1" || w.read("4242", "me") != "PANEL-1" {
		t.Errorf("mode %q, viewer %q, panel %q", w.mode("4242"), w.read("4242", "vterm"), w.read("4242", "me"))
	}
	if !reflect.DeepEqual(w.became, []string{"/opt/iroost", "_viewer", "4242"}) {
		t.Errorf("became %q", w.became)
	}
	if splashed != "open" {
		t.Errorf("splash: %q", splashed)
	}
	// A reused ID is a new panel: it starts wide, and it is not a browser's layout.
	for _, stale := range []string{"narrow", "remote", "fit"} {
		if w.exists("4242", stale) {
			t.Errorf("an earlier panel's %s was kept", stale)
		}
	}
	if len(w.calls) != 0 {
		t.Errorf("tmux: %q", w.calls)
	}
}

func TestOpenSaysWhenGhosttyCannotBeScriptedOrSplit(t *testing.T) {
	w := fake(t, "GHOSTTY_RESOURCES_DIR", "/r")
	w.goos = "darwin"
	w.osaErr = os.ErrPermission
	if code := w.open(nil); code != 1 || w.errs.String() != "iroost: cannot script Ghostty\n" || w.became != nil {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
	w = fake(t, "GHOSTTY_RESOURCES_DIR", "/r")
	w.goos = "darwin"
	n := 0
	w.box.osascript = func(string) (string, error) {
		if n++; n == 2 {
			return "", os.ErrPermission
		}
		return "T", nil
	}
	if code := w.open(nil); code != 1 || w.errs.String() != "iroost: cannot split the Ghostty pane\n" || w.became != nil {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
}

func TestOpenUsesATmuxLayoutOutsideGhosttyInsideTmuxAndOffAMac(t *testing.T) {
	for name, c := range map[string]struct {
		goos string
		env  []string
	}{
		"linux in ghostty":         {"linux", []string{"TERM_PROGRAM", "ghostty"}},
		"a mac in another":         {"darwin", []string{"TERM_PROGRAM", "Apple_Terminal"}},
		"ghostty, but inside tmux": {"darwin", []string{"TERM_PROGRAM", "ghostty", "TMUX", "/s,1,1"}},
	} {
		w := fake(t, c.env...)
		w.goos = c.goos
		w.box.has = func(...string) bool { return true }
		w.open(nil)
		if len(w.scripts) != 0 || !w.ran("new-session") {
			t.Errorf("%s: scripts %q, tmux %q", name, w.scripts, w.calls)
		}
	}
}

func TestOpenNeedsTmux(t *testing.T) {
	w := fake(t)
	if code := w.open(nil); code != 1 || w.errs.String() != "iroost: needs tmux\n" {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
}

func tmuxWorld(t *testing.T, kv ...string) *world {
	w := fake(t, kv...)
	w.box.has = func(names ...string) bool { return names[0] == "tmux" }
	w.answers["display -p -t iroost-4242 #{pane_id}"] = "%0"
	w.answers["split-window"] = "%1"
	w.box.columns = func() int { return 150 }
	w.box.lines = func() int { return 40 }
	return w
}

func TestOpenLaysThePanelLeftOfTheViewerOnTheLayoutServer(t *testing.T) {
	w := tmuxWorld(t, "TERM_PROGRAM", "Apple_Terminal")
	w.answers["list-sessions"] = "iroost-11\n\nmine\niroost-12"
	w.ps = []proc{{10, 1, "/opt/iroost _panel 5"}}
	if code := w.open(nil); code != 0 {
		t.Fatal(code, w.errs.String())
	}
	// What an older layout left: its orphans, and the layouts nobody is attached to (never another session).
	if !reflect.DeepEqual(w.killed, []string{"10 killed"}) {
		t.Errorf("reaped %q", w.killed)
	}
	w.mustRun("kill-session -t =iroost-11")
	w.mustRun("kill-session -t =iroost-12")
	w.mustNotRun("kill-session -t =mine")
	w.mustRun("-f /dev/null new-session -d -s iroost-4242 -x 150 -y 40 /opt/iroost _viewer 4242")
	w.mustRun("set -g prefix None ; set -g prefix2 None ; set -g mouse on ; set -g status off ; set -g escape-time 10 ; " +
		"set -g window-size smallest ; set -g default-terminal tmux-256color ; set -ga terminal-overrides ,*:RGB ; " +
		"set -s set-clipboard on ; set -s terminal-features[90] *:clipboard ; " +
		"bind -n DoubleClick1Pane if -F #{||:#{pane_in_mode},#{mouse_any_flag}} send -M " +
		"copy-mode -H ; send -X select-word ; run -d0.3 ; send -X copy-pipe-and-cancel ; " +
		"bind -n TripleClick1Pane if -F #{||:#{pane_in_mode},#{mouse_any_flag}} send -M " +
		"copy-mode -H ; send -X select-line ; run -d0.3 ; send -X copy-pipe-and-cancel")
	w.mustRun("split-window -hb -l 56 -t iroost-4242 -P -F #{pane_id} /opt/iroost _panel 4242")
	if w.mode("4242") != "tmux" || w.read("4242", "vterm") != "%0" || w.read("4242", "me") != "%1" ||
		w.read("4242", "term") != "Apple_Terminal" || w.exists("4242", "remote") {
		t.Errorf("mode %q, viewer %q, panel %q, term %q", w.mode("4242"), w.read("4242", "vterm"), w.read("4242", "me"), w.read("4242", "term"))
	}
	envs := "IROOST_CONFIG=" + sh(w.e.Paths.Config) + " XDG_CACHE_HOME=" + sh(w.e.Home) + " IROOST_PANEL_WIDTH=56 IROOST_NARROW=86 "
	w.mustRun("set-hook -t iroost-4242 client-attached run-shell -b " + sh(envs+"/opt/iroost _fit 4242") +
		" ; set-hook -t iroost-4242 client-resized run-shell -b " + sh(envs+"/opt/iroost _fit 4242"))
	for _, where := range []string{"MouseDown1Status ", "MouseDown1StatusLeft ", "MouseDown1StatusRight ", "MouseDown1StatusDefault "} {
		w.mustRun("bind -n " + where + "run-shell " + sh(envs+"/opt/iroost _back #{session_name}"))
	}
	// This terminal becomes the layout's client, never nested in the tmux it may have been started from.
	want := []string{"tmux", "-L", "iroost", "-f", "/dev/null", "attach", "-t", "iroost-4242", ";",
		"set", "-t", "iroost-4242", "destroy-unattached", "on"}
	if !reflect.DeepEqual(w.became, want) {
		t.Errorf("became %q", w.became)
	}
	if !reflect.DeepEqual(w.env, []string{"KEEP=1", "TMUX="}) {
		t.Errorf("its environment: %q", w.env)
	}
}

func TestOpenSendsCopiesToThisComputersClipboard(t *testing.T) {
	for _, c := range []struct {
		name string
		env  []string
		have string
		want string
	}{
		{"a mac", nil, "pbcopy", "tmux save-buffer - | pbcopy"},
		{"wayland", []string{"WAYLAND_DISPLAY", "w"}, "wl-copy", "tmux save-buffer - | wl-copy"},
		{"x11", []string{"DISPLAY", ":0"}, "xclip", "tmux save-buffer - | xclip -selection clipboard"},
		{"wl-copy without wayland", nil, "wl-copy", ""},
		{"xclip without a display", nil, "xclip", ""},
		{"nothing", nil, "", ""},
		// A browser's layout sends them on to the browser's clipboard only.
		{"a browser", []string{"IROOST_REMOTE", "0a-1"}, "pbcopy", ""},
	} {
		w := tmuxWorld(t, c.env...)
		w.box.has = func(names ...string) bool { return names[0] == "tmux" || names[0] == c.have }
		w.open(nil)
		if c.want == "" {
			w.mustNotRun("pane-set-clipboard")
		} else {
			w.mustRun("set-hook -t iroost-4242 pane-set-clipboard run-shell -b '" + c.want + "'")
		}
	}
}

func TestOpenForABrowserMarksTheLayoutSoItEndsWithTheBrowser(t *testing.T) {
	w := tmuxWorld(t, "IROOST_REMOTE", "0a-1", "IROOST_TMUX_SOCKET", "mine")
	w.open(nil)
	if got := w.read("4242", "remote"); got != "0a-1" {
		t.Errorf("remote mark %q", got)
	}
	n := len(w.became)
	if n < 6 || strings.Join(w.became[n-6:], " ") != "; set -t iroost-4242 @iroost_remote 0a-1" || w.became[2] != "mine" {
		t.Errorf("became %q", w.became)
	}
	// A hook runs in the server's environment: it is told which server it belongs to.
	w.mustRun("client-attached", "IROOST_TMUX_SOCKET=mine /opt/iroost _fit 4242")
}

func TestOpenSetsNoFitHookWhenNarrowIsZero(t *testing.T) {
	w := tmuxWorld(t)
	w.sizes.narrow = 0
	w.open(nil)
	w.mustNotRun("client-attached")
	w.mustRun("bind -n MouseDown1Status ")
}

func TestOpenSizesTheLayoutForATerminalThatDoesNotSayItsSize(t *testing.T) {
	w := tmuxWorld(t)
	w.box.columns = func() int { return 0 }
	w.box.lines = func() int { return 0 }
	w.open(nil)
	w.mustRun("new-session -d -s iroost-4242 -x 200 -y 50")
}

func TestOpenTriesAgainWhileTheServerIsOnItsWayOut(t *testing.T) {
	// The server exits with its last layout; one starting while it does is refused.
	w := tmuxWorld(t)
	refused := 0
	real := w.box.tmux
	w.box.tmux = func(args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "new-session") {
			if refused++; refused < 4 {
				return "", os.ErrClosed
			}
		}
		return real(args...)
	}
	if code := w.open(nil); code != 0 || w.slept != 3*250*time.Millisecond {
		t.Fatalf("code %d after %v: %s", code, w.slept, w.errs.String())
	}

	// Or its session goes with the server: the whole start is tried again, three times.
	w = tmuxWorld(t)
	w.refuse = []string{"has-session"}
	if code := w.open(nil); code != 1 || w.errs.String() != "iroost: cannot start tmux\n" || w.became != nil {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
	if n := strings.Count(strings.Join(w.calls, "\n"), "new-session"); n != 3 {
		t.Errorf("%d starts, want 3", n)
	}
}

func TestOpenGivesUpAfterFiveSecondsAndSaysWhatTmuxSaid(t *testing.T) {
	w := tmuxWorld(t)
	real := w.box.tmux
	w.box.tmux = func(args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "new-session") {
			return "", os.ErrClosed
		}
		return real(args...)
	}
	if code := w.open(nil); code != 1 || w.errs.String() != "iroost: file already closed; cannot start tmux\n" {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
	if w.slept != 19*250*time.Millisecond {
		t.Errorf("gave up after %v", w.slept)
	}
}
