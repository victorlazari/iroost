package legacy

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/spotify"
	"github.com/victorlazari/iroost/internal/viewer"
)

// fixture is a bridge over a state and a profiles folder of its own, with a stand-in for bin/iroost that writes
// its arguments to a file, after the first message and the folder a start is given.
type fixture struct {
	*Bridge
	state, profiles, calls string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	f := fixture{state: filepath.Join(dir, "state"), profiles: filepath.Join(dir, "config", "profiles"), calls: filepath.Join(dir, "calls")}
	for _, d := range []string{f.state, f.profiles} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	self := filepath.Join(dir, "iroost")
	script := "#!/bin/sh\necho \"$IROOST_PROMPT|$IROOST_DIR|$*\" >>" + f.calls + "\necho \"said $*\"\n"
	if err := os.WriteFile(self, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	paths := profile.Paths{Config: filepath.Join(dir, "config"), Profiles: f.profiles, State: f.state}
	f.Bridge = New(paths, dir, "7", self)
	f.Player = spotify.Player{} // never this computer's Spotify
	// Never this computer's processes.
	f.Processes = func() []viewer.Process { return nil }
	f.Signal = func(pid int, _ syscall.Signal) error { t.Errorf("signalled %d", pid); return nil }
	return f
}

func (f fixture) put(t *testing.T, name, text string) {
	t.Helper()
	p := filepath.Join(f.state, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) get(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.state, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return string(b)
}

func (f fixture) has(name string) bool {
	_, err := os.Stat(filepath.Join(f.state, name))
	return err == nil
}

func (f fixture) profile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.profiles, name+".conf"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) called(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(f.calls)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestLoadReadsProfilesLayoutLockAndTarget(t *testing.T) {
	f := newFixture(t)
	f.profile(t, "mac", "type=local\nroot=~/code\n")
	f.profile(t, "box", "type=ssh\nhost=me@box\nroot=~/code\n")
	f.profile(t, "broken", "type=ssh\n")
	f.put(t, "keylock", "")
	f.put(t, "7.target", "mac/one")

	l := f.Load()

	if got := strings.Join(l.Names, ","); got != "box,mac" {
		t.Fatalf("names = %q, want the profiles that load, sorted", got)
	}
	if l.Profiles["box"].Host != "me@box" || l.Profiles["mac"].Type != profile.Local {
		t.Fatalf("profiles = %+v", l.Profiles)
	}
	if !l.Locked || l.Target != "mac/one" || l.Web {
		t.Fatalf("locked %v target %q web %v", l.Locked, l.Target, l.Web)
	}
	if !f.Locked() || f.Target() != "mac/one" {
		t.Fatal("Locked and Target read the same files")
	}
}

func TestWebIsOnOnlyWhileTheRecordedGatewayRuns(t *testing.T) {
	f := newFixture(t)
	f.put(t, "remote/session", "uuid=abc-1\ngwpid=4242\n")
	f.Args = func(pid int) string {
		if pid != 4242 {
			t.Fatalf("asked about pid %d", pid)
		}
		return "/x/iroost remote serve --listen 1 --base /abc-1/ --more"
	}
	if !f.Load().Web {
		t.Fatal("the gateway of this session runs: web is on")
	}
	f.Args = func(int) string { return "/x/iroost remote serve --listen 1 --base /other/ --more" }
	if f.Load().Web {
		t.Fatal("that pid is another session's gateway now")
	}
	f.Args = func(int) string { return "" }
	if f.Load().Web {
		t.Fatal("no such process")
	}
}

func TestSeedReturnsTheLastRowsAndWhetherTheMachineWasDown(t *testing.T) {
	f := newFixture(t)
	if _, _, ok := f.Seed("mac"); ok {
		t.Fatal("a profile never heard from has no rows")
	}
	f.put(t, "raw-mac", "one\x1fidle\n")
	raw, down, ok := f.Seed("mac")
	if !ok || down || raw != "one\x1fidle\n" {
		t.Fatalf("seed = %q %v %v", raw, down, ok)
	}
	f.put(t, "down-mac", "")
	if _, down, _ := f.Seed("mac"); !down {
		t.Fatal("down-mac marks the rows stale")
	}
}

func TestKeepWritesAnAnswerWholeAndMarksAFailure(t *testing.T) {
	f := newFixture(t)
	f.put(t, "down-mac", "")
	f.Keep("mac", "one\x1fwork\n", false)
	if f.get(t, "raw-mac") != "one\x1fwork\n" || f.has("down-mac") {
		t.Fatal("an answer replaces raw-mac and clears down-mac")
	}
	f.Keep("mac", "", true)
	if f.get(t, "raw-mac") != "one\x1fwork\n" || !f.has("down-mac") {
		t.Fatal("a failure keeps the last rows and sets down-mac")
	}
	left, _ := filepath.Glob(filepath.Join(f.state, "raw-mac.*"))
	if len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestListedWritesTheKeysWhereTheVerbsReadThem(t *testing.T) {
	f := newFixture(t)
	f.Listed([]string{"mac/", "mac/one", "+pr/"})
	if got := f.get(t, "7.cache"); got != "\x00mac/\t\x00mac/one\t\x00+pr/\t\x00" {
		t.Fatalf("cache = %q", got)
	}
}

func TestFollowIsTakenOnce(t *testing.T) {
	f := newFixture(t)
	f.put(t, "7.follow", "mac/two")
	if f.Follow() != "mac/two" || f.Follow() != "" {
		t.Fatal("the follow file is read once")
	}
}

func TestLastShownIsABrowsersLastSession(t *testing.T) {
	f := newFixture(t)
	if f.LastShown() != "" {
		t.Fatal("not a browser's layout")
	}
	f.put(t, "7.remote", "abc-1")
	f.put(t, "remote/abc-1.last", "mac/two")
	if f.LastShown() != "mac/two" {
		t.Fatal("the remote's .last")
	}
}

func TestQuietVerbsAndAlertsRunBinIroost(t *testing.T) {
	f := newFixture(t)
	f.Quiet("_tab", "7", "mac/one")
	f.Notify([]alert.Alert{{Kind: alert.Done, Profile: "mac", Session: "one"}})
	deadline := time.Now().Add(5 * time.Second)
	for len(f.called(t)) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got := f.called(t)
	if len(got) != 2 || got[0] != "||_tab 7 mac/one" || !strings.HasPrefix(got[1], "||_notify done") {
		t.Fatalf("calls = %q", got)
	}
}

func TestSaveLayoutWritesTheLayoutFile(t *testing.T) {
	f := newFixture(t)
	f.SaveLayout(profile.Layout{Order: []string{"b", "a"}, PRMax: 4})
	if got := profile.LoadLayout(f.Paths.Layout()); strings.Join(got.Order, ",") != "b,a" || got.PRMax != 4 {
		t.Fatalf("layout = %+v", got)
	}
}

func TestPullRequestsAskGitHubWhenDueAndKeepTheListOnFailure(t *testing.T) {
	f := newFixture(t)
	asked := 0
	f.Fetch = func(context.Context) (prs.List, error) {
		asked++
		return prs.List{Login: "me", Source: "gh", PRs: []prs.PR{{Title: "one"}}}, nil
	}
	if f.CachedPullRequests() != nil {
		t.Fatal("no list yet")
	}
	if l := f.PullRequests(context.Background(), false); l == nil || len(l.PRs) != 1 || asked != 1 {
		t.Fatalf("first ask: %+v, asked %d", l, asked)
	}
	if f.PullRequests(context.Background(), false); asked != 1 {
		t.Fatal("asked again within the minute")
	}
	f.Fetch = func(context.Context) (prs.List, error) { asked++; return prs.List{}, errors.New("rate limit") }
	if l := f.PullRequests(context.Background(), true); l == nil || len(l.PRs) != 1 || asked != 2 {
		t.Fatalf("a forced ask that fails keeps the list: %+v, asked %d", l, asked)
	}
	if l := f.CachedPullRequests(); l == nil || l.Login != "me" {
		t.Fatal("the cached list is the one on disk")
	}
}

func TestTrackUnreadAndSelectShareTheStateFolder(t *testing.T) {
	f := newFixture(t)
	f.profile(t, "mac", "type=local\nroot=~/code\n")
	rows := func(st collect.State) []collect.Rows {
		return []collect.Rows{{Profile: "mac", Kind: profile.Local, Health: collect.Online, Sessions: []collect.Session{{Name: "one", State: st}}}}
	}
	now := f.Now()
	if _, ok := f.Track(rows(collect.Work), "", now, false); !ok {
		t.Fatal("first refresh records")
	}
	alerts, ok := f.Track(rows(collect.Idle), "", now.Add(time.Second), true)
	if !ok || len(alerts) != 1 || alerts[0].Kind != alert.Done {
		t.Fatalf("alerts = %+v %v", alerts, ok)
	}
	if f.Unread(rows(collect.Idle))["mac/one"] != alert.Done {
		t.Fatal("the alert marks the session unread")
	}
	// The viewer pane is not running: a forced pick names the target, reads the session and asks for a new pane.
	f.Select(viewer.Pick{Key: "mac/one", State: collect.Idle, Force: true})
	if f.Target() != "mac/one" || len(f.Unread(rows(collect.Idle))) != 0 {
		t.Fatal("the pick is the target and is read")
	}
	if got := f.called(t); len(got) != 1 || got[0] != "||_respawn 7" {
		t.Fatalf("calls = %q", got)
	}
}

func TestABrowsersPickIsKeptForAReconnect(t *testing.T) {
	f := newFixture(t)
	f.put(t, "7.remote", "abc-1")
	f.put(t, "remote/session", "uuid=abc-1\n")
	var title []string
	f.SetView = func(id, key, state string) { title = []string{id, key, state} }
	f.Select(viewer.Pick{Key: "mac/one", State: collect.Wait, Force: true})
	if f.get(t, "remote/abc-1.last") != "mac/one" {
		t.Fatal("the remote's .last names the pick")
	}
	if strings.Join(title, " ") != "7 mac/one wait" {
		t.Fatalf("title = %q", title)
	}
}

// ---- edges mutation testing found unguarded ----

func TestWebNeedsBothAGatewayPidAndTheSessionsUUID(t *testing.T) {
	f := newFixture(t)
	f.Args = func(int) string { return "/x/iroost remote serve --listen 1 --base // --base /abc-1/ --more" }
	for name, session := range map[string]string{
		"no uuid":   "gwpid=4242\n",
		"no pid":    "uuid=abc-1\n",
		"pid 0":     "uuid=abc-1\ngwpid=0\n",
		"pid -1":    "uuid=abc-1\ngwpid=-1\n",
		"not a pid": "uuid=abc-1\ngwpid=many\n",
	} {
		f.put(t, "remote/session", session)
		if f.Load().Web {
			t.Errorf("%s: web must be off", name)
		}
	}
	f.put(t, "remote/session", "uuid=abc-1\ngwpid=1\n")
	if !f.Load().Web {
		t.Error("any pid from 1 up is asked about")
	}
}

func TestAProfileNeverHeardFromHasNoRowsAndIsNotDown(t *testing.T) {
	f := newFixture(t)
	f.put(t, "down-mac", "")
	if raw, down, ok := f.Seed("mac"); ok || down || raw != "" {
		t.Fatalf("seed = %q %v %v", raw, down, ok)
	}
}

func TestAFileThatCannotBeReplacedLeavesNoTemporaryFile(t *testing.T) {
	f := newFixture(t)
	f.put(t, "raw-mac/in-the-way", "") // raw-mac is a folder with something in it: the rename fails
	f.Keep("mac", "one\x1fwork\n", false)
	left, _ := filepath.Glob(filepath.Join(f.state, "raw-mac.*"))
	if len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestProcessArgsAndAlive(t *testing.T) {
	if got := processArgs(os.Getpid()); got == "" {
		t.Fatal("this process has a command line")
	}
	c := exec.Command("true")
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	gone := c.Process.Pid
	if got := processArgs(gone); got != "" {
		t.Fatalf("a process that ended has none: %q", got)
	}
	if !alive(os.Getpid()) || alive(gone) || alive(0) || alive(-1) {
		t.Fatalf("alive: self %v, ended %v, 0 %v, -1 %v", alive(os.Getpid()), alive(gone), alive(0), alive(-1))
	}
}

func TestOnlyAUUIDNamesABrowsersFiles(t *testing.T) {
	f := newFixture(t)
	f.put(t, "remote/session", "uuid=abc-1\n")
	f.put(t, "x.last", "mac/secret")
	f.put(t, "7.remote", "../x") // not a UUID: it must never be joined into a path
	f.SetView = func(string, string, string) {}
	if got := f.LastShown(); got != "" {
		t.Fatalf("read %q through a name that is no UUID", got)
	}
	f.Select(viewer.Pick{Key: "mac/one", State: collect.Idle, Force: true})
	if got := f.get(t, "x.last"); got != "mac/secret" {
		t.Fatalf("wrote %q through a name that is no UUID", got)
	}
}

func TestABrowsersPickIsNotKeptOnceTheRemoteIsOff(t *testing.T) {
	f := newFixture(t)
	f.put(t, "7.remote", "abc-1") // the layout is a browser's, but remote/ is gone: remote off removed it
	f.SetView = func(string, string, string) {}
	f.Select(viewer.Pick{Key: "mac/one", State: collect.Idle, Force: true})
	if f.has("remote") {
		t.Fatal("the remote's folder was made again")
	}
}

func TestAlertsRunInASessionOfTheirOwn(t *testing.T) {
	f := newFixture(t)
	// The stand-in says its pid and its process group: the leader of a new session has its own.
	script := "#!/bin/sh\necho \"$$ $(ps -o pgid= -p $$ | tr -d ' ')\" >>" + f.calls + "\n"
	if err := os.WriteFile(f.Self, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	f.Notify([]alert.Alert{{Kind: alert.Done, Profile: "mac", Session: "one"}})
	deadline := time.Now().Add(5 * time.Second)
	for len(f.called(t)) < 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got := strings.Fields(strings.Join(f.called(t), " "))
	if len(got) != 2 || got[0] != got[1] {
		t.Fatalf("pid and process group = %v, want them equal", got)
	}
}

func TestRaiseTakesTheRequestOnceAndIgnoresAStaleOne(t *testing.T) {
	f := newFixture(t)
	if _, ok := f.Raise(); ok {
		t.Fatal("there is none")
	}
	f.put(t, "7.goto", "viewer")
	if viewer, ok := f.Raise(); !ok || !viewer {
		t.Fatal(viewer, ok)
	}
	if _, ok := f.Raise(); ok || f.has("7.goto") {
		t.Fatal("taken twice")
	}
	f.put(t, "7.goto", "")
	if viewer, ok := f.Raise(); !ok || viewer {
		t.Fatal(viewer, ok)
	}
	f.put(t, "7.goto", "viewer")
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(filepath.Join(f.state, "7.goto"), old, old); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.Raise(); ok || f.has("7.goto") {
		t.Fatal("a stale request is removed and ignored")
	}
}
