package viewer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

func TestSplitKeyTellsSessionsFromHeadingsAndSections(t *testing.T) {
	for key, want := range map[string]bool{"fx/api": true, "fx/a/b": true, "fx/": false, "+pr/https://x": false, "+sess:up/": false, "": false, "/x": false} {
		if _, _, ok := SplitKey(key); ok != want {
			t.Errorf("SplitKey(%q) session=%v want %v", key, ok, want)
		}
	}
	if p, s, _ := SplitKey("fx/a/b"); p != "fx" || s != "a/b" {
		t.Fatalf("%q %q", p, s)
	}
}

func TestDecide(t *testing.T) {
	alive := Snapshot{ViewerAlive: true}
	with := func(s Snapshot, f func(*Snapshot)) Snapshot { f(&s); return s }
	cases := []struct {
		name  string
		snap  Snapshot
		key   string
		force bool
		want  Step
	}{
		{"a heading is not a session", alive, "fx/", true, Ignore},
		{"the session already shown", with(alive, func(s *Snapshot) { s.Target = "fx/a" }), "fx/a", false, Ignore},
		{"the session already shown, forced, viewer open", with(alive, func(s *Snapshot) { s.Target = "fx/a" }), "fx/a", true, Ignore},
		{"another session", with(alive, func(s *Snapshot) { s.Target = "fx/a" }), "fx/b", false, Show},
		{"viewer pane closed: a pick on another row brings it back", Snapshot{Target: "fx/a"}, "fx/b", false, Respawn},
		{"viewer pane closed: enter on the same row brings it back", Snapshot{Target: "fx/a"}, "fx/a", true, Respawn},
		{"viewer pane closed: arrowing onto the same row does not", Snapshot{Target: "fx/a"}, "fx/a", false, Ignore},
		{"right after a new session, the old row is ignored", with(alive, func(s *Snapshot) { s.Hold = "fx/new" }), "fx/a", false, Ignore},
		{"right after a new session, the new row shows", with(alive, func(s *Snapshot) { s.Hold = "fx/new" }), "fx/new", false, Show},
		{"right after a new session, a click still wins", with(alive, func(s *Snapshot) { s.Hold = "fx/new" }), "fx/a", true, Show},
		{"the session it was detached from stays away", with(alive, func(s *Snapshot) { s.Detached = "fx/a" }), "fx/a", false, Ignore},
		{"enter brings the detached session back", with(alive, func(s *Snapshot) { s.Detached = "fx/a" }), "fx/a", true, Show},
	}
	for _, c := range cases {
		if got := Decide(c.snap, c.key, c.force); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

// ---- Select against the state files, with a machine that records what it is asked ----

type world struct {
	t         *testing.T
	v         Viewer
	scripts   []string
	switched  bool
	respawned int
	views     []string
	read      []string
}

func (w *world) Run(_ context.Context, p profile.Profile, script string, args ...string) (string, error) {
	w.scripts = append(w.scripts, p.Name+":"+script+":"+strings.Join(args, ","))
	if script == scripts.Switch && w.switched {
		return "switched\n", nil
	}
	return "", nil
}

func newWorld(t *testing.T) *world {
	w := &world{t: t}
	w.v = Viewer{
		Files:  Files{State: t.TempDir(), ID: "7"},
		Runner: w,
		Load: func(name string) (profile.Profile, error) {
			if name == "gone" {
				return profile.Profile{}, errors.New("no profile")
			}
			return profile.Profile{Name: name, Type: profile.Local}, nil
		},
		Respawn: func() { w.respawned++ },
		View:    func(key string, st collect.State) { w.views = append(w.views, key+"|"+string(st)) },
		Read:    func(p, s string) { w.read = append(w.read, p+"/"+s) },
		Alive:   func(pid int) bool { return pid == 4242 },
		Now:     time.Now,
	}
	return w
}

func (w *world) put(name, content string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.v.State, "7."+name), []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) get(name string) string {
	b, _ := os.ReadFile(filepath.Join(w.v.State, "7."+name))
	return string(b)
}

func TestSelectOnAnIdleViewerOnlyNamesTheTarget(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.v.Select(context.Background(), Pick{Key: "fx/api", State: collect.Work})
	if w.get("target") != "fx/api" || len(w.scripts) != 0 {
		t.Fatalf("target %q scripts %v", w.get("target"), w.scripts)
	}
	if len(w.read) != 1 || w.read[0] != "fx/api" || len(w.views) != 1 || w.views[0] != "fx/api|work" {
		t.Fatalf("it is read now, and a browser's title follows: read %v views %v", w.read, w.views)
	}
}

func TestSelectOnTheSameMachineSwitchesTheClientInPlace(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("target", "fx/api")
	w.put("target.on", "fx/api")
	w.switched = true
	w.v.Select(context.Background(), Pick{Key: "fx/web", Force: false})
	if len(w.scripts) != 1 || w.scripts[0] != "fx:"+scripts.Switch+":7,web" {
		t.Fatalf("%v", w.scripts)
	}
	if w.get("target") != "fx/web" || w.get("target.on") != "fx/web" {
		t.Fatalf("target %q on %q", w.get("target"), w.get("target.on"))
	}
}

func TestSelectDoesNotClaimAClientWhoseSwitchDidNotHappen(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("target", "fx/api")
	w.put("target.on", "fx/api")
	w.v.Select(context.Background(), Pick{Key: "fx/web", Force: false})
	if w.get("target") != "fx/web" || w.get("target.on") != "" {
		t.Fatalf("what the client is on is not known; the viewer attaches by itself: target %q on %q", w.get("target"), w.get("target.on"))
	}
}

func TestSelectOnAnotherMachineLetsGoOfTheOldOne(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("target", "old/api")
	w.v.Select(context.Background(), Pick{Key: "new/web", Force: false})
	if len(w.scripts) != 1 || w.scripts[0] != "old:"+scripts.Detach+":7" {
		t.Fatalf("%v", w.scripts)
	}
	if w.get("target") != "new/web" {
		t.Fatal("target")
	}
}

func TestSelectBringsBackAClosedViewerPane(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "1") // not alive
	w.v.Select(context.Background(), Pick{Key: "fx/api", Force: false})
	if w.respawned != 1 || w.get("target") != "fx/api" || len(w.scripts) != 0 {
		t.Fatalf("respawned %d target %q", w.respawned, w.get("target"))
	}
}

func TestAForcedSelectForgetsTheDetachedSession(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("target.detached", "fx/api")
	w.v.Select(context.Background(), Pick{Key: "fx/api", Force: false})
	if w.get("target") != "" {
		t.Fatal("an arrow key does not reattach what Ctrl-b d left")
	}
	w.v.Select(context.Background(), Pick{Key: "fx/api", Force: true})
	if w.get("target") != "fx/api" || w.get("target.detached") != "" {
		t.Fatalf("enter does: target %q detached %q", w.get("target"), w.get("target.detached"))
	}
}

func TestAHoldOnlyCountsForThreeSeconds(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("hold", "fx/new")
	w.v.Select(context.Background(), Pick{Key: "fx/api", Force: false})
	if w.get("target") != "" {
		t.Fatal("inside the hold: ignored")
	}
	w.v.Now = func() time.Time { return time.Now().Add(4 * time.Second) }
	w.v.Select(context.Background(), Pick{Key: "fx/api", Force: false})
	if w.get("target") != "fx/api" {
		t.Fatal("after it: shown")
	}
}

func TestFollowIsTakenOnce(t *testing.T) {
	w := newWorld(t)
	if w.v.TakeFollow() != "" {
		t.Fatal("nothing to follow")
	}
	w.put("follow", "fx/next")
	if w.v.TakeFollow() != "fx/next" || w.v.TakeFollow() != "" {
		t.Fatal("the viewer's move is followed once")
	}
}

func TestRemoteNamesABrowsersLayout(t *testing.T) {
	w := newWorld(t)
	if w.v.Remote() != "" {
		t.Fatal("not a browser's layout")
	}
	w.put("remote", "0a1b-22\n")
	if w.v.Remote() != "0a1b-22" {
		t.Fatalf("%q", w.v.Remote())
	}
	w.put("remote", "../../etc")
	if w.v.Remote() != "" {
		t.Fatal("only a UUID's characters name a remote")
	}
}

func TestModeAndTarget(t *testing.T) {
	w := newWorld(t)
	w.put("mode", "tmux")
	w.put("target", "fx/api")
	if w.v.Mode() != "tmux" || w.v.Target() != "fx/api" {
		t.Fatal("mode or target")
	}
}

func TestAHoldEndsAtThreeSecondsExactly(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("hold", "fx/new")
	st, err := os.Stat(filepath.Join(w.v.State, "7.hold"))
	if err != nil {
		t.Fatal(err)
	}
	w.v.Now = func() time.Time { return st.ModTime().Add(3 * time.Second) }
	w.v.Select(context.Background(), Pick{Key: "fx/api", Force: false})
	if w.get("target") != "fx/api" {
		t.Fatal("three seconds after the new session: the highlight is followed again")
	}
}

func TestARenamedSessionKeepsTheViewerOnIt(t *testing.T) {
	w := newWorld(t)
	w.put("target", "fx/api")
	w.put("target.on", "fx/api")
	if !w.v.Renamed("fx/api", "fx/web") {
		t.Fatal("the viewer was showing the renamed session")
	}
	if w.get("target") != "fx/web" || w.get("target.on") != "fx/web" {
		t.Fatalf("target %q on %q", w.get("target"), w.get("target.on"))
	}
}

func TestRenamingAnotherSessionLeavesTheViewerAlone(t *testing.T) {
	w := newWorld(t)
	w.put("target", "fx/api")
	w.put("target.on", "fx/api")
	if w.v.Renamed("fx/old", "fx/new") {
		t.Fatal("the viewer shows another session")
	}
	if w.get("target") != "fx/api" || w.get("target.on") != "fx/api" {
		t.Fatalf("target %q on %q", w.get("target"), w.get("target.on"))
	}
}

func TestClearLeavesNoSessionToShow(t *testing.T) {
	w := newWorld(t)
	w.put("target", "fx/api")
	w.v.Clear()
	if w.get("target") != "" {
		t.Fatalf("target %q", w.get("target"))
	}
}

func TestTakeGotoIsTakenOnceAndNeverLate(t *testing.T) {
	f := Files{State: t.TempDir(), ID: "7"}
	now := time.Now()
	if _, ok := f.TakeGoto(now); ok {
		t.Fatal("there is none")
	}
	for _, where := range []string{"viewer", ""} {
		f.write("goto", where)
		if got, ok := f.TakeGoto(now); !ok || got != where {
			t.Fatalf("%q %v, want %q", got, ok, where)
		}
		if _, ok := f.TakeGoto(now); ok {
			t.Fatal("taken twice")
		}
	}
	f.write("goto", "viewer")
	if _, ok := f.TakeGoto(now.Add(11 * time.Second)); ok {
		t.Fatal("a stale request is not taken")
	}
	if _, err := os.Stat(f.path("goto")); err == nil {
		t.Fatal("the stale file stays")
	}
}

func TestASwitchThatALaterPickOvertookIsNotRun(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("target", "fx/api")
	move := w.v.Point(Pick{Key: "fx/web"})
	w.put("target", "fx/docs")
	move(context.Background())
	if len(w.scripts) != 0 {
		t.Fatalf("%v", w.scripts)
	}
}

// slowMachine is a machine whose switch takes until answering returns.
type slowMachine func(ctx context.Context)

func (m slowMachine) Run(ctx context.Context, _ profile.Profile, _ string, _ ...string) (string, error) {
	m(ctx)
	return "switched\n", nil
}

func TestAReplyThatComesAfterALaterPickDoesNotSayWhatTheClientIsOn(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("target", "fx/api")
	w.v.Runner = slowMachine(func(context.Context) { w.put("target", "fx/docs") })
	w.v.Select(context.Background(), Pick{Key: "fx/web"})
	if w.get("target.on") != "" {
		t.Fatalf("on %q", w.get("target.on"))
	}
}

func TestASwitchIsGivenAllTheTimeItTakes(t *testing.T) {
	w := newWorld(t)
	w.put("vpid", "4242")
	w.put("target", "fx/api")
	w.v.Runner = slowMachine(func(ctx context.Context) {
		if at, limited := ctx.Deadline(); limited {
			t.Errorf("the switch is cut off at %v", at)
		}
	})
	w.v.Select(context.Background(), Pick{Key: "fx/web"})
	if w.get("target.on") != "fx/web" {
		t.Fatalf("on %q", w.get("target.on"))
	}
}
