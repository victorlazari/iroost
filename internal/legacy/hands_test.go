package legacy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/clip"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/panel"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/viewer"
	"github.com/victorlazari/iroost/scripts"
)

// machineStub answers the scripts a menu runs on a machine, and records them.
type machineStub struct {
	ran  []string
	out  map[string]string
	fail map[string]bool
}

var names = map[string]string{scripts.FreeName: "free-name", scripts.Started: "started", scripts.End: "end",
	scripts.Switch: "switch"}

func (m *machineStub) Run(_ context.Context, p profile.Profile, script string, args ...string) (string, error) {
	n := names[script]
	m.ran = append(m.ran, strings.Join(append([]string{p.Name, n}, args...), " "))
	if m.fail[n] {
		return "", errors.New("failed")
	}
	return m.out[n], nil
}

func stubbed(t *testing.T) (fixture, *machineStub) {
	f := newFixture(t)
	m := &machineStub{out: map[string]string{}, fail: map[string]bool{}}
	f.Runner = m
	return f, m
}

var mac = profile.Profile{Name: "mac", Type: profile.Local}

func waitCalls(t *testing.T, f fixture, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(f.called(t)) < n && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	return f.called(t)
}

func TestStartTakesAFreeNameStartsItAndHoldsTheViewerForIt(t *testing.T) {
	f, m := stubbed(t)
	m.out["free-name"] = "api-2"
	key, _, err := f.Start(context.Background(), panel.Start{Profile: mac, Model: "opus", Name: "api", Prompt: "do it", Dir: "/r/api"})
	if err != nil || key != "mac/api-2" {
		t.Fatalf("%q %v", key, err)
	}
	if got := waitCalls(t, f, 1); len(got) != 1 || got[0] != "do it|/r/api|start mac opus api-2" {
		t.Fatalf("calls = %q", got)
	}
	if strings.Join(m.ran, ",") != "mac free-name api,mac started api-2" {
		t.Fatalf("%v", m.ran)
	}
	if f.get(t, "7.hold") != "mac/api-2" {
		t.Fatal("the viewer waits for the session the panel just made")
	}
}

func TestStartKeepsTheNameWhenTheMachineDoesNotSayAnother(t *testing.T) {
	f, m := stubbed(t)
	m.fail["free-name"] = true
	key, _, err := f.Start(context.Background(), panel.Start{Profile: mac, Model: "term", Name: "api"})
	if err != nil || key != "mac/api" {
		t.Fatalf("%q %v", key, err)
	}
	if got := waitCalls(t, f, 1); len(got) != 1 || got[0] != "||start mac term api" {
		t.Fatalf("calls = %q", got)
	}
}

func TestAStartThatTmuxNeverShowsReturnsWhatStartSaid(t *testing.T) {
	f, m := stubbed(t)
	m.fail["started"] = true
	key, log, err := f.Start(context.Background(), panel.Start{Profile: mac, Model: "opus", Name: "api"})
	if err == nil || key != "" {
		t.Fatal("no session, no key")
	}
	if log != "said start mac opus api\n" || f.has("7.hold") {
		t.Fatalf("log %q", log)
	}
}

func TestAStartThatCannotRunSaysSo(t *testing.T) {
	f, _ := stubbed(t)
	f.Self = filepath.Join(f.state, "missing")
	if _, log, err := f.Start(context.Background(), panel.Start{Profile: mac, Model: "opus", Name: "api"}); err == nil || log == "" {
		t.Fatalf("%q %v", log, err)
	}
}

func TestEndTakesTheRowFromTheLastRowsThenTellsTheMachine(t *testing.T) {
	f, m := stubbed(t)
	f.put(t, "raw-mac", "api\x1fwork\nap\x1fidle\napi-2\x1fidle\n")
	f.End(context.Background(), mac, "api")
	if f.get(t, "raw-mac") != "ap\x1fidle\napi-2\x1fidle\n" || strings.Join(m.ran, ",") != "mac end api" {
		t.Fatalf("%q %v", f.get(t, "raw-mac"), m.ran)
	}
	f.End(context.Background(), profile.Profile{Name: "never"}, "x")
	if f.has("raw-never") {
		t.Fatal("a profile with no rows gets no rows file")
	}
}

func TestRenamedMovesTheViewersFiles(t *testing.T) {
	f, _ := stubbed(t)
	var views []string
	f.SetView = func(id, key, st string) { views = append(views, id+" "+key+" "+st) }
	f.put(t, "7.target", "mac/api")
	f.put(t, "7.target.on", "mac/api")
	f.put(t, "7.remote", "abc-1")
	f.put(t, "remote/abc-1.last", "mac/api")
	f.Renamed("mac/api", "mac/api2")
	if f.get(t, "7.target") != "mac/api2" || f.get(t, "7.target.on") != "mac/api2" || f.get(t, "remote/abc-1.last") != "mac/api2" {
		t.Fatalf("%q %q", f.get(t, "7.target"), f.get(t, "7.target.on"))
	}
	if strings.Join(views, ",") != "7 mac/api2 " {
		t.Fatalf("a browser's title follows: %v", views)
	}
	f.Renamed("mac/other", "mac/else")
	if f.get(t, "7.target") != "mac/api2" || f.get(t, "7.target.on") != "mac/api2" || len(views) != 1 {
		t.Fatal("a session the viewer is not on changes nothing")
	}
}

func TestClearLeavesTheViewerOnNothing(t *testing.T) {
	f, m := stubbed(t)
	f.put(t, "7.target", "mac/api")
	if err := os.WriteFile(filepath.Join(f.profiles, "mac.conf"), []byte("type=local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	released := f.viewing(t)
	f.Clear("mac/api")
	if f.get(t, "7.target") != "" || len(m.ran) != 0 || len(f.called(t)) != 0 || strings.Join(*released, ",") != "41" {
		t.Fatalf("%q %v %q %v", f.get(t, "7.target"), m.ran, f.called(t), *released)
	}
}

func TestRemoveProfileTakesItsFileAndWhatThePanelKeptOfIt(t *testing.T) {
	f, _ := stubbed(t)
	for _, n := range []string{"mac", "other"} {
		if err := os.WriteFile(filepath.Join(f.profiles, n+".conf"), []byte("type=local\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		f.put(t, "raw-"+n, "x")
		f.put(t, "down-"+n, "")
		f.put(t, "seen/"+n+"/api", "x")
		f.put(t, "unread/"+n+"/api", "done")
	}
	f.RemoveProfile("mac")
	for _, gone := range []string{"raw-mac", "down-mac", "seen/mac", "unread/mac"} {
		if f.has(gone) {
			t.Errorf("%s is still there", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(f.profiles, "mac.conf")); err == nil {
		t.Error("the profile's file is still there")
	}
	for _, kept := range []string{"raw-other", "down-other", "seen/other/api", "unread/other/api"} {
		if !f.has(kept) {
			t.Errorf("%s went too", kept)
		}
	}
	if f.has("seen.lock") {
		t.Error("the lock was left behind")
	}
	// A name is one file name, never a path out of the folders.
	f.put(t, "raw-other", "x")
	for _, bad := range []string{"", "../state/raw-other", "a/b", ".", ".."} {
		f.RemoveProfile(bad)
	}
	if !f.has("raw-other") || !f.has("seen/other/api") {
		t.Fatal("a name that is a path removed something")
	}
}

func TestOutputIsEverythingACommandPrinted(t *testing.T) {
	f, _ := stubbed(t)
	if got := f.Output(context.Background(), "sh", "-c", "echo out; echo err >&2; exit 3"); got != "out\nerr\n" {
		t.Fatalf("%q", got)
	}
	if got := f.Output(context.Background(), filepath.Join(f.state, "missing")); !strings.Contains(got, "no such file") {
		t.Fatalf("a command that cannot run says so: %q", got)
	}
	if got := f.Iroost(context.Background(), "profile", "test", "mac"); got != "said profile test mac\n" {
		t.Fatalf("%q", got)
	}
	// A command that asks a question finds nobody there, and goes on.
	if got := f.Output(context.Background(), "sh", "-c", "read a || echo nobody"); got != "nobody\n" {
		t.Fatalf("%q", got)
	}
}

func TestEditIsProfileEditOnTheTerminalThenAKey(t *testing.T) {
	f, _ := stubbed(t)
	c := f.Edit("mac")
	if got := strings.Join(c.Args[len(c.Args)-2:], " "); got != f.Self+" mac" || !strings.Contains(strings.Join(c.Args, " "), `profile edit "$1"`) {
		t.Fatalf("%q", c.Args)
	}
}

func TestTheLockIsAFileEveryPanelReads(t *testing.T) {
	f, _ := stubbed(t)
	f.SetLocked(true)
	if !f.Locked() || !f.has("keylock") {
		t.Fatal("locked")
	}
	f.SetLocked(false)
	f.SetLocked(false)
	if f.Locked() {
		t.Fatal("unlocked")
	}
}

func TestTheThemeIsTheShellsThenTheMenusThenSprites(t *testing.T) {
	f, _ := stubbed(t)
	env := map[string]string{}
	f.Getenv = func(k string) string { return env[k] }
	if got := f.Theme(); got != (panel.Theme{Mode: "sprite"}) {
		t.Fatalf("%+v", got)
	}
	f.SetTheme("text")
	if got := f.Theme(); got != (panel.Theme{Mode: "text"}) {
		t.Fatalf("the menu's choice is kept: %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(f.Paths.Config, "pokemon")); string(b) != "text\n" {
		t.Fatalf("where zsh reads it too: %q", b)
	}
	env["IROOST_POKEMON"] = "off"
	if got := f.Theme(); got != (panel.Theme{Mode: "off", Forced: "off"}) {
		t.Fatalf("the shell's wins: %+v", got)
	}
	env["IROOST_POKEMON"] = "nonsense"
	if got := f.Theme(); got != (panel.Theme{Mode: "sprite", Forced: "nonsense"}) {
		t.Fatalf("%+v", got)
	}
	f.SetTheme("nonsense")
	env["IROOST_POKEMON"] = ""
	if got := f.Theme(); got.Mode != "text" {
		t.Fatalf("only a theme is saved: %+v", got)
	}
}

func TestRemoteReadsTheSessionFileAndCountsTheBrowsers(t *testing.T) {
	f, _ := stubbed(t)
	if err := os.WriteFile(filepath.Join(f.Paths.Config, "remote.conf"), []byte("allow=me@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.Browsers = func(uuid string) int { return len(uuid) }
	if got := f.Remote(); got != (panel.Remote{Allow: "me@example.com"}) {
		t.Fatalf("off: %+v", got)
	}
	f.put(t, "remote/session", "uuid=abc-1\ngwpid=4242\nurl=https://m.ts.net/abc-1/\npassword=pw\nexpires=1767375000\n")
	f.Args = func(int) string { return "/x/iroost remote serve --ttl 8h --base /abc-1/ --listen x" }
	got := f.Remote()
	if !got.On || got.URL != "https://m.ts.net/abc-1/" || got.Password != "pw" || got.Browsers != 5 || !got.Expires.Equal(time.Unix(1767375000, 0)) || got.Allow != "me@example.com" {
		t.Fatalf("on: %+v", got)
	}
}

func TestBrowserIsAPanelOfTheRemote(t *testing.T) {
	f, _ := stubbed(t)
	f.put(t, "7.mode", "tmux")
	if f.Browser() || f.Mode() != "tmux" {
		t.Fatal("a panel on this computer")
	}
	f.put(t, "7.remote", "abc-1")
	if !f.Browser() {
		t.Fatal("a browser's")
	}
}

func TestCopyUsesThisComputersClipboardProgramOrSaysItHasNone(t *testing.T) {
	f, _ := stubbed(t)
	dir := t.TempDir()
	got := filepath.Join(dir, "copied")
	if err := os.WriteFile(filepath.Join(dir, "pbcopy"), []byte("#!/bin/sh\n/bin/cat >"+got+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if !f.Copy("the text") {
		t.Fatal("pbcopy is there")
	}
	if b, _ := os.ReadFile(got); string(b) != "the text" {
		t.Fatalf("%q", b)
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	if f.Copy("x") {
		t.Fatal("no clipboard program: the terminal copies (OSC 52)")
	}
}

func TestClipboardProgramsByDesktop(t *testing.T) {
	has := func(names ...string) func(string) bool {
		return func(n string) bool { return strings.Contains(" "+strings.Join(names, " ")+" ", " "+n+" ") }
	}
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	for _, c := range []struct {
		has  func(string) bool
		env  func(string) string
		want string
	}{
		{has("pbcopy", "wl-copy", "xclip"), env("WAYLAND_DISPLAY", "w", "DISPLAY", ":0"), "pbcopy"},
		{has("wl-copy", "xclip"), env("WAYLAND_DISPLAY", "w", "DISPLAY", ":0"), "wl-copy"},
		{has("wl-copy", "xclip"), env("DISPLAY", ":0"), "xclip -selection clipboard"},
		{has("wl-copy"), env("DISPLAY", ":0"), ""},
		{has("xclip"), env("WAYLAND_DISPLAY", "w"), ""},
		{has(), env(), ""},
	} {
		if got := strings.Join(clip.Program(c.has, c.env), " "); got != c.want {
			t.Errorf("got %q want %q", got, c.want)
		}
	}
}

func TestBrowseOpensWithTheDesktopsOpener(t *testing.T) {
	f, _ := stubbed(t)
	dir := t.TempDir()
	got := filepath.Join(dir, "opened")
	for _, n := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\necho \"$1\" >"+got+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	f.Browse("https://github.com/pulls")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, _ := os.ReadFile(got); string(b) == "https://github.com/pulls\n" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("nothing was opened")
}

func TestCopyGivesTheClipboardProgramItsArguments(t *testing.T) {
	f, _ := stubbed(t)
	dir := t.TempDir()
	got := filepath.Join(dir, "args")
	if err := os.WriteFile(filepath.Join(dir, "xclip"), []byte("#!/bin/sh\necho \"$*\" >"+got+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", ":0")
	if !f.Copy("x") {
		t.Fatal("xclip is there")
	}
	if b, _ := os.ReadFile(got); string(b) != "-selection clipboard\n" {
		t.Fatalf("%q", b)
	}
}

func TestTheOpenerIsTheDesktops(t *testing.T) {
	if opener("darwin") != "open" || opener("linux") != "xdg-open" {
		t.Fatalf("%q %q", opener("darwin"), opener("linux"))
	}
}

func TestADetachedCommandLeadsItsOwnSession(t *testing.T) {
	c := exec.Command("/bin/sh", "-c", "echo $$; ps -o pgid= -p $$; :")
	detach(c)
	out, err := c.Output()
	f := strings.Fields(string(out))
	if err != nil || len(f) != 2 || f[0] != f[1] {
		t.Fatalf("its process group is its own: %q %v", out, err)
	}
}

func TestSpotifyIsAskedOnlyOnAMacThatDidNotTurnItOff(t *testing.T) {
	if p := player("darwin", "", "/state"); p.Dir != "/state/spotify" || p.Run == nil {
		t.Fatalf("%+v", p)
	}
	for _, c := range [][2]string{{"linux", ""}, {"darwin", "off"}, {"linux", "off"}} {
		if p := player(c[0], c[1], "/state"); p.Dir != "" || p.Run != nil {
			t.Fatalf("%v: %+v", c, p)
		}
	}
}

func TestTheColorsAreTheShellsThenTheMenusThenTheTerminals(t *testing.T) {
	f, _ := stubbed(t)
	env := map[string]string{}
	f.Getenv = func(k string) string { return env[k] }
	if got := f.Colors(); got != (panel.Colors{Name: "terminal"}) {
		t.Fatalf("%+v", got)
	}
	f.SetColors("tokyo-night")
	if got := f.Colors(); got != (panel.Colors{Name: "tokyo-night"}) {
		t.Fatalf("the menu's choice is kept: %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(f.Paths.Config, "colors")); string(b) != "tokyo-night\n" {
		t.Fatalf("%q", b)
	}
	f.SetColors("nonsense")
	if got := f.Colors(); got.Name != "tokyo-night" {
		t.Fatalf("a name that is no theme is not saved: %+v", got)
	}
	env["IROOST_COLORS"] = "monokai-light"
	if got := f.Colors(); got != (panel.Colors{Name: "monokai-light", Forced: "monokai-light"}) {
		t.Fatalf("the shell's wins: %+v", got)
	}
	env["IROOST_COLORS"] = "nonsense"
	if got := f.Colors(); got != (panel.Colors{Name: "terminal", Forced: "nonsense"}) {
		t.Fatalf("a shell value that is no theme is the terminal's colors: %+v", got)
	}
}

func TestClickFocusIsTheShellsThenTheMenusThenOn(t *testing.T) {
	f, _ := stubbed(t)
	env := map[string]string{}
	f.Getenv = func(k string) string { return env[k] }
	if got := f.ClickFocus(); got != (panel.Toggle{On: true}) {
		t.Fatalf("on by default: %+v", got)
	}
	f.SetClickFocus(false)
	if got := f.ClickFocus(); got != (panel.Toggle{On: false}) {
		t.Fatalf("the menu's choice is kept: %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(f.Paths.Config, "click-focus")); string(b) != "off\n" {
		t.Fatalf("%q", b)
	}
	env["IROOST_CLICK_FOCUS"] = "on"
	if got := f.ClickFocus(); got != (panel.Toggle{On: true, Forced: "on"}) {
		t.Fatalf("the shell's wins: %+v", got)
	}
	env["IROOST_CLICK_FOCUS"] = "0"
	if got := f.ClickFocus(); got != (panel.Toggle{On: false, Forced: "0"}) {
		t.Fatalf("off, 0, no and false turn it off: %+v", got)
	}
	delete(env, "IROOST_CLICK_FOCUS")
	f.SetClickFocus(true)
	if got := f.ClickFocus(); got != (panel.Toggle{On: true}) {
		t.Fatalf("%+v", got)
	}
}

func TestAnotherMachinesPickIsReleasedAndTheOldOneIsAskedNothing(t *testing.T) {
	f, m := stubbed(t)
	f.profile(t, "mac", "type=local\n")
	f.profile(t, "box", "type=ssh\nhost=u@h\n")
	f.put(t, "7.target", "box/api")
	released := f.viewing(t)
	// The program's folder is gone, as after an upgrade: the release is this process's own.
	f.Self = filepath.Join(f.state, "gone", "iroost")
	f.Select(viewer.Pick{Key: "mac/one", State: collect.Idle, Force: true})
	if len(m.ran) != 0 || strings.Join(*released, ",") != "41" || f.get(t, "7.target") != "mac/one" {
		t.Fatalf("ran %v, released %v", m.ran, *released)
	}
}

func TestOnlyAScanThatRanOutOfTimeClosesAStalledConnection(t *testing.T) {
	box := profile.Profile{Name: "box", Type: profile.SSH}
	for name, c := range map[string]struct {
		p    profile.Profile
		err  error
		want int
	}{
		"timed out":     {box, fmt.Errorf("%w: signal: killed", context.DeadlineExceeded), 1},
		"refused":       {box, errors.New("exit status 255"), 0},
		"answered":      {box, nil, 0},
		"this computer": {mac, context.DeadlineExceeded, 0},
	} {
		f, _ := stubbed(t)
		f.Runner = failing{c.err}
		var closed []string
		f.Unstick = func(_ context.Context, p profile.Profile) bool { closed = append(closed, p.Name); return true }
		if _, err := f.Scan(context.Background(), c.p); !errors.Is(err, c.err) {
			t.Errorf("%s: the scan's own error: %v", name, err)
		}
		if len(closed) != c.want {
			t.Errorf("%s: closed %v", name, closed)
		}
	}
	if newFixture(t).Unstick == nil {
		t.Error("a new bridge closes stalled connections")
	}
}

type failing struct{ err error }

func (f failing) Run(context.Context, profile.Profile, string, ...string) (string, error) {
	return "", f.err
}

// limits is a machine that records how long each script is given.
type limits map[string]time.Duration

func (l limits) Run(ctx context.Context, _ profile.Profile, script string, _ ...string) (string, error) {
	if at, ok := ctx.Deadline(); ok {
		l[names[script]] = time.Until(at)
	} else {
		l[names[script]] = -1
	}
	return "", nil
}

func TestNothingAMenuRunsOnAMachineRunsForEver(t *testing.T) {
	f := newFixture(t)
	l := limits{}
	f.Runner = l
	ctx := context.Background()
	_, _ = f.Run(ctx, mac, scripts.Switch)
	f.End(ctx, mac, "api")
	_, _, _ = f.Start(ctx, panel.Start{Profile: mac, Model: "opus", Name: "api"})
	for _, script := range []string{"switch", "end", "free-name", "started"} {
		if got := l[script]; got <= 0 || got > 20*time.Second {
			t.Errorf("%s: given %v", script, got)
		}
	}
	waitCalls(t, f, 1)
}

// viewing gives the panel a viewer, this process standing for it, with one child; it returns what gets signalled.
func (f fixture) viewing(t *testing.T) *[]string {
	t.Helper()
	me := os.Getpid()
	f.put(t, "7.vpid", strconv.Itoa(me))
	f.Processes = func() []viewer.Process {
		return []viewer.Process{{PID: me, Parent: 1, Command: "/old/iroost _viewer 7"}, {PID: 41, Parent: me, Command: "ssh"}}
	}
	signalled := &[]string{}
	f.Signal = func(pid int, _ syscall.Signal) error { *signalled = append(*signalled, strconv.Itoa(pid)); return nil }
	return signalled
}
