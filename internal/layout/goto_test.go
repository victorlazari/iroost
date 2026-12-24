package layout

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
)

// put writes a file of the state folder, with its folders.
func (w *world) put(name, text string) {
	w.t.Helper()
	path := w.state(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

// openPanel is a panel that runs, with its files.
func (w *world) openPanel(id, mode string) {
	w.t.Helper()
	w.ps = append(w.ps, proc{900 + len(w.ps), 1, "/any/iroost _panel " + id})
	w.put(id+".mode", mode)
	w.put(id+".me", "ME-"+id)
	w.put(id+".vterm", "VT-"+id)
	w.put(id+".vpid", "55")
}

// files are the state folder's, by name.
func (w *world) files() string {
	w.t.Helper()
	entries, err := os.ReadDir(w.e.Paths.State)
	if err != nil {
		w.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

func clickable(t *testing.T) *world {
	w := fake(t)
	w.box.goos = "darwin"
	now := time.Now()
	w.box.now = func() time.Time { return now }
	w.box.sleep = func(d time.Duration) { now, w.slept = now.Add(d), w.slept+d }
	w.profile("fx", "type=local\n")
	w.put("raw-fx", "api\x1fwait\nweb\x1fwork\n")
	return w
}

func TestGotoShowsTheSessionMarksItReadAndAsksThePanelForward(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "ghostty")
	w.box.alive = func(int) bool { return false }
	w.put("unread/fx/api", "done")
	if code := w.goTo([]string{"fx", "api"}); code != 0 {
		t.Fatal(code, w.errs)
	}
	for name, want := range map[string]string{"7.target": "fx/api", "7.follow": "fx/api", "7.goto": "viewer"} {
		if got := readFile(w.state(name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if exists(w.state("unread/fx/api")) {
		t.Error("still unread")
	}
	if len(w.fronted) != 1 || w.fronted[0] != "Ghostty" {
		t.Errorf("brought forward: %q", w.fronted)
	}
	if strings.Contains(w.files(), "goto.") {
		t.Errorf("a temporary file stays: %s", w.files())
	}
}

func TestGotoClearsTheMarkOfTheSessionAlreadyShown(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "tmux")
	w.put("7.target", "fx/api")
	w.put("7.target.on", "fx/api")
	w.put("unread/fx/api", "done")
	if code := w.goTo([]string{"fx", "api"}); code != 0 || exists(w.state("unread/fx/api")) || readFile(w.state("7.goto")) != "viewer" || w.slept != 0 {
		t.Fatal(code, w.files())
	}
	if len(w.fronted) != 0 {
		t.Errorf("no terminal is recorded: %q", w.fronted)
	}
}

func TestGotoWithNothingToSelectOnlyAsksThePanelForward(t *testing.T) {
	for _, args := range [][]string{nil, {"fx", "gone"}, {"fx"}, {"other", "api"}, {"fx", ""}} {
		w := clickable(t)
		w.openPanel("7", "ghostty")
		if code := w.goTo(args); code != 0 {
			t.Fatal(args, code)
		}
		if !w.exists("7", "goto") || w.read("7", "goto") != "" || w.exists("7", "target") || w.exists("7", "follow") {
			t.Errorf("%q: goto %q, files %s", args, w.read("7", "goto"), w.files())
		}
	}
}

func TestGotoSelectsNothingForAProfileThatIsNotOnePathElement(t *testing.T) {
	for _, prof := range []string{"..", ".", "a/b", "", "+pr"} {
		w := clickable(t)
		w.openPanel("7", "ghostty")
		w.put("raw-a/b", "api\x1fwait\n") // what a/b would read
		w.put("raw-..", "api\x1fwait\n")
		if code := w.goTo([]string{prof, "api"}); code != 0 {
			t.Fatal(prof, code)
		}
		if w.read("7", "goto") != "" || w.exists("7", "target") {
			t.Errorf("%q selected %q", prof, w.read("7", "target"))
		}
		if prof != "+pr" && w.listed(prof, "api") {
			t.Errorf("%q: listed read a file", prof)
		}
	}
}

func TestGotoWithNoPanelOpenWritesNothing(t *testing.T) {
	w := clickable(t)
	w.put("7.mode", "ghostty") // a dead panel's files
	w.ps = []proc{{900, 1, "/any/iroost _viewer 7"}, {901, 1, "/any/iroost _panel 7x"}, {902, 1, "/any/iroost _panel 8"}}
	w.put("9.mode", "tmux") // a browser's
	w.put("9.remote", "0a-1b")
	w.ps = append(w.ps, proc{903, 1, "/any/iroost _panel 9"})
	before := w.files()
	for _, args := range [][]string{nil, {"fx", "api"}} {
		if code := w.goTo(args); code != noPanel {
			t.Fatal(code)
		}
	}
	if w.files() != before || len(w.fronted) != 0 || len(w.scripts) != 0 || len(w.calls) != 0 {
		t.Fatalf("wrote %q, was %q; %q", w.files(), before, w.fronted)
	}
}

func TestPanelForTakesTheOneShowingTheSessionElseTheNewest(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "ghostty")
	w.openPanel("8", "ghostty")
	w.openPanel("9", "ghostty")
	w.put("6.mode", "ghostty") // dead, and newer than every live one
	w.put("7.target", "fx/api")
	old(t, w.state("7.mode"), 3*time.Hour)
	old(t, w.state("8.mode"), time.Hour)
	old(t, w.state("9.mode"), 2*time.Hour)
	for key, want := range map[string]string{"fx/api": "7", "fx/web": "8", "": "8"} {
		if got := w.panelFor(key); got != want {
			t.Errorf("panelFor(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestRaiseInGhosttyFocusesThePanelOrTheViewer(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "ghostty")
	w.put("7.me", `A" & (do shell script "x")`)
	if code := w.raise([]string{"7"}); code != 0 || len(w.scripts) != 1 {
		t.Fatal(code, w.scripts)
	}
	if want := tell("activate\nfocus (terminal id \"A\\\" & (do shell script \\\"x\\\")\")"); w.scripts[0] != want {
		t.Errorf("script %q", w.scripts[0])
	}
	w.scripts = nil
	w.raise([]string{"7", "viewer"})
	if len(w.scripts) != 2 || !strings.Contains(w.scripts[1], `focus (terminal id "VT-7")`) {
		t.Errorf("viewer: %q", w.scripts)
	}
}

func TestRaiseInTerminalNamesTheClientsTTY(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "tmux")
	w.put("7.term", "Apple_Terminal")
	w.answers["list-clients"] = "/dev/ttys004\n/dev/ttys009"
	w.raise([]string{"7", "viewer"})
	if len(w.scripts) != 1 || !strings.Contains(w.scripts[0], `if tty of t is "/dev/ttys004" then`) ||
		!strings.Contains(w.scripts[0], "activate") {
		t.Fatalf("%q", w.scripts)
	}
	w.mustRun("select-pane -t VT-7")
	w.calls = nil
	w.raise([]string{"7"})
	w.mustRun("select-pane -t ME-7")
	w.mustNotRun("select-pane -t VT-7")
}

func TestRaiseOnLinuxRunsNoAppleScript(t *testing.T) {
	for _, mode := range []string{"tmux", "ghostty"} {
		w := clickable(t)
		w.box.goos = "linux"
		w.openPanel("7", mode)
		w.put("7.term", "Apple_Terminal")
		w.raise([]string{"7"})
		if len(w.scripts) != 0 {
			t.Errorf("%s: %q", mode, w.scripts)
		}
		w.goTo(nil)
		if len(w.fronted) != 0 {
			t.Errorf("%s: %q", mode, w.fronted)
		}
	}
}

func TestAppOfNamesTheMacAppToBringForward(t *testing.T) {
	for _, c := range []struct{ mode, term, want string }{
		{"ghostty", "", "Ghostty"}, {"tmux", "Apple_Terminal", "Terminal"}, {"tmux", "iTerm.app", "iTerm"},
		{"tmux", "ghostty", "Ghostty"}, {"tmux", "WezTerm", "WezTerm"}, {"tmux", "Evil.app", ""}, {"tmux", "", ""},
		{"", "ghostty", ""},
	} {
		if got := appOf(c.mode, c.term); got != c.want {
			t.Errorf("appOf(%q, %q) = %q, want %q", c.mode, c.term, got, c.want)
		}
	}
	if !strings.Contains(raiseTerminalWindow(`a"b`), `is "a\"b" then`) {
		t.Error("the tty is not quoted")
	}
}

func TestOpenForgetsAnOlderPanelsRequest(t *testing.T) {
	w := fake(t)
	w.put("4242.goto", "viewer")
	w.open(nil)
	if w.exists("4242", "goto") {
		t.Fatal("goto kept for a reused ID")
	}
}

func TestGotoLeavesAClosedViewerForThePanelToBringBack(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "ghostty")
	w.box.alive = func(int) bool { return false }
	if code := w.goTo([]string{"fx", "api"}); code != 0 {
		t.Fatal(code, w.errs)
	}
	if w.slept != 0 {
		t.Errorf("a closed viewer is nothing to wait for: %v", w.slept)
	}
	if len(w.scripts) != 0 || len(w.calls) != 0 {
		t.Errorf("the click process ran %q %q", w.scripts, w.calls)
	}
	for name, want := range map[string]string{"7.target": "fx/api", "7.follow": "fx/api", "7.goto": "viewer"} {
		if got := readFile(w.state(name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestRaiseBringsAClosedViewerBackBeforeTheKeyboardGoesThere(t *testing.T) {
	for _, alive := range []bool{false, true} {
		w := clickable(t)
		w.openPanel("7", "tmux")
		w.box.alive = func(pid int) bool { return alive && pid == 55 }
		w.answers["split-window"] = "%9"
		w.raise([]string{"7", "viewer"})
		if alive {
			w.mustNotRun("split-window")
			w.mustRun("select-pane -t VT-7")
			continue
		}
		if len(w.calls) != 2 || !strings.HasPrefix(w.calls[0], "split-window -h -t ME-7") || w.calls[1] != "select-pane -t %9" {
			t.Errorf("closed viewer: %q", w.calls)
		}
	}
}

func TestRaiseToThePanelLeavesAClosedViewerClosed(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "tmux")
	w.box.alive = func(int) bool { return false }
	w.raise([]string{"7"})
	w.mustNotRun("split-window")
}

// The panel may start a new viewer the moment it reads ID.goto: the target is named by then, so it cannot attach to
// the old one. A goto that cannot be written stands for that moment.
func TestGotoNamesTheTargetBeforeItAsksThePanel(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "ghostty")
	w.box.alive = func(int) bool { return false }
	w.put("7.target", "fx/web")
	w.put("7.goto/in-the-way", "")
	if code := w.goTo([]string{"fx", "api"}); code == 0 || w.read("7", "target") != "fx/api" {
		t.Fatal(code, w.read("7", "target"))
	}
}

func TestAViewerBroughtBackAfterAClickAttachesTheClickedSession(t *testing.T) {
	w := clickable(t)
	w.openPanel("7", "tmux")
	w.put("7.target", "fx/web")
	m := w.machine()
	m.sessions["api"], m.sessions["web"] = true, true
	w.box.alive = func(int) bool { return false }
	w.goTo([]string{"fx", "api"})
	w.raise([]string{"7", "viewer"})
	w.mustRun("split-window", "_viewer 7")
	w.viewerTurn("7", watch{}) // what the new pane runs
	if !reflect.DeepEqual(m.attached, []string{"fx:7,api"}) {
		t.Fatalf("attached %q", m.attached)
	}
}

// onWeb is a panel whose viewer runs and is on fx/web.
func onWeb(t *testing.T) *world {
	w := clickable(t)
	w.openPanel("7", "ghostty")
	w.put("7.target", "fx/web")
	w.put("7.target.on", "fx/web")
	return w
}

// held is a machine that answers each switch when told to; entered names the session it was asked for.
func held(w *world) (entered chan string, answer chan string) {
	entered, answer = make(chan string), make(chan string)
	w.box.run = func(_ context.Context, _ profile.Profile, _ string, args ...string) (string, error) {
		entered <- args[1]
		return <-answer, nil
	}
	return entered, answer
}

func receive[T any](t *testing.T, c chan T) (got T) {
	t.Helper()
	select {
	case got = <-c:
	case <-time.After(5 * time.Second):
		t.Fatal("nothing came")
	}
	return got
}

func (w *world) wantGoto(want string) {
	w.t.Helper()
	if !w.exists("7", "goto") || w.read("7", "goto") != want {
		w.t.Errorf("ID.goto %v %q, want %q", w.exists("7", "goto"), w.read("7", "goto"), want)
	}
}

func TestGotoKeepsTheKeyboardInTheListUntilTheViewerHasSwitched(t *testing.T) {
	w := onWeb(t)
	entered, answer := held(w)
	done := make(chan int)
	go func() { done <- w.goTo([]string{"fx", "api"}) }()
	receive(t, entered)
	if len(w.fronted) != 1 || readFile(w.state("7.follow")) != "fx/api" {
		t.Errorf("while the machine is silent: fronted %q, files %s", w.fronted, w.files())
	}
	w.wantGoto("") // the pane still shows fx/web
	answer <- "switched"
	if code := receive(t, done); code != 0 || w.read("7", "target.on") != "fx/api" {
		t.Fatal(code, w.read("7", "target.on"))
	}
	w.wantGoto("viewer")
}

func TestGotoLeavesTheKeyboardInTheListWhenTheSwitchFailsIsSlowOrIsOvertaken(t *testing.T) {
	for name, during := range map[string]func(w *world) string{
		"failed": func(*world) string { return "" },
		"slow":   func(w *world) string { w.box.sleep(4 * time.Second); return "switched" },
		"another pick": func(w *world) string {
			w.put("7.target", "fx/web")
			return "switched"
		},
		"a later click": func(w *world) string {
			later := *w.box
			later.pid = 4343
			later.goTo(nil)
			return "switched"
		},
	} {
		w := onWeb(t)
		w.box.run = func(context.Context, profile.Profile, string, ...string) (string, error) { return during(w), nil }
		if code := w.goTo([]string{"fx", "api"}); code != 0 {
			t.Fatal(name, code)
		}
		if !w.exists("7", "goto") || w.read("7", "goto") != "" {
			t.Errorf("%s: ID.goto %q", name, w.read("7", "goto"))
		}
	}
}

// A viewer on another session without a switch to make: the last one failed, or is still on its way.
func TestGotoDoesNotTrustTheTargetAloneForWhatTheViewerShows(t *testing.T) {
	w := onWeb(t)
	w.put("7.target", "fx/api")
	w.goTo([]string{"fx", "api"})
	w.wantGoto("")
}

func TestGotoFollowsAViewerThatGetsThereByItself(t *testing.T) {
	for _, was := range []string{"", "other/x"} { // idle; on another machine, which is let go of
		w := clickable(t)
		w.profile("other", "type=local\n")
		w.openPanel("7", "ghostty")
		w.put("7.target", was)
		w.box.run = func(context.Context, profile.Profile, string, ...string) (string, error) { return "", nil }
		sleep := w.box.sleep
		w.box.sleep = func(d time.Duration) {
			w.wantGoto("")
			sleep(d)
			if w.slept == 300*time.Millisecond {
				w.put("7.target.on", "fx/api") // the viewer's loop, about to attach
			}
		}
		w.goTo([]string{"fx", "api"})
		w.wantGoto("viewer")
	}
}

// Nothing waits for a switch that hangs: not a click on a row, and not a later click on a notification, which alone
// moves the keyboard.
func TestAHungSwitchHoldsUpNoLaterPickOrClick(t *testing.T) {
	for _, later := range []string{"row", "notification"} {
		w := onWeb(t)
		w.put("raw-fx", "api\x1fwait\nweb\x1fwork\ndocs\x1fwait\n")
		entered, answer := held(w)
		other := *w.box
		other.pid, other.front = 4343, func(string) {}
		other.run = func(context.Context, profile.Profile, string, ...string) (string, error) { return "switched", nil }
		first, second := make(chan int), make(chan int)
		go func() { first <- w.goTo([]string{"fx", "api"}) }()
		receive(t, entered)
		go func() {
			if later == "row" {
				other.show("7", "fx/docs", false)
				second <- 0
				return
			}
			second <- other.goTo([]string{"fx", "docs"})
		}()
		receive(t, second) // while the first still waits for its machine
		if got := w.read("7", "target.on"); got != "fx/docs" {
			t.Errorf("%s: on %q", later, got)
		}
		answer <- "switched" // the first one's, late
		receive(t, first)
		if got := w.read("7", "target.on"); got != "fx/docs" {
			t.Errorf("%s: a late reply wrote on = %q", later, got)
		}
		if want := map[string]string{"row": "", "notification": "viewer"}[later]; w.read("7", "goto") != want {
			t.Errorf("%s: ID.goto %q, want %q", later, w.read("7", "goto"), want)
		}
	}
}

func TestOnlyTheKeyboardHasATimeLimit(t *testing.T) {
	for took, want := range map[time.Duration]string{2 * time.Second: "viewer", 4 * time.Second: "", 11 * time.Second: ""} {
		w := onWeb(t)
		w.box.run = func(context.Context, profile.Profile, string, ...string) (string, error) {
			w.box.sleep(took)
			return "switched", nil
		}
		if code := w.goTo([]string{"fx", "api"}); code != 0 || w.read("7", "target.on") != "fx/api" {
			t.Fatal(took, code, w.read("7", "target.on"))
		}
		if got := w.read("7", "goto"); got != want {
			t.Errorf("after %v: ID.goto %q, want %q", took, got, want)
		}
	}
}
