package alert

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
)

var t0 = time.Unix(3_000_000, 0)

func rows(health collect.Health, ss ...collect.Session) []collect.Rows {
	return []collect.Rows{{Profile: "fx", Kind: profile.Local, Health: health, Sessions: ss}}
}

func sess(name string, st collect.State, waitfor string) collect.Session {
	return collect.Session{Name: name, State: st, WaitFor: waitfor, Dir: "/r/api", Branch: "main", Model: "opus", Title: "the task"}
}

// panel is one open panel: it tracks from its own start, against the state every panel shares.
type panel struct {
	tr     Tracker
	seeded bool
	at     time.Time
}

func newPanel(dir string) *panel { return &panel{tr: Tracker{Store: Store{Dir: dir}}, at: t0} }

// refresh is one refresh, 15 s after the last, of what the machine said.
func (p *panel) refresh(t *testing.T, current string, r []collect.Rows) []Alert {
	t.Helper()
	p.at = p.at.Add(15 * time.Second)
	p.tr.Now = func() time.Time { return p.at }
	alerts, ok := p.tr.Track(r, current, p.at, p.seeded)
	if !ok {
		t.Fatal("could not take the lock")
	}
	p.seeded = true
	return alerts
}

func TestAPanelsFirstRefreshOnlyRecords(t *testing.T) {
	p := newPanel(t.TempDir())
	if a := p.refresh(t, "", rows(collect.Online, sess("api", collect.Wait, "Do you want to?"))); len(a) != 0 {
		t.Fatalf("a question already there when the panel opened is not news: %+v", a)
	}
	if len(p.tr.Store.Unread(rows(collect.Online, sess("api", collect.Wait, "")))) != 0 {
		t.Fatal("nor is it unread")
	}
}

func TestFinishingAReplyAlertsOnce(t *testing.T) {
	p := newPanel(t.TempDir())
	p.refresh(t, "", rows(collect.Online, sess("api", collect.Work, "")))
	a := p.refresh(t, "", rows(collect.Online, sess("api", collect.Idle, "")))
	if len(a) != 1 || a[0].Kind != Done || a[0].Text != "the task" {
		t.Fatalf("working, then idle: one done alert with its task, got %+v", a)
	}
	want := "done\x1ffx\x1fapi\x1fopus\x1fapi\x1fmain\x1fthe task"
	if a[0].Record() != want {
		t.Fatalf("record %q", a[0].Record())
	}
	if a := p.refresh(t, "", rows(collect.Online, sess("api", collect.Idle, ""))); len(a) != 0 {
		t.Fatalf("still idle: nothing new, got %+v", a)
	}
	marks := p.tr.Store.Unread(rows(collect.Online, sess("api", collect.Idle, "")))
	if marks["fx/api"] != Done {
		t.Fatalf("it stays unread until looked at: %v", marks)
	}
}

func TestANewQuestionAlertsAndTheSameOneDoesNot(t *testing.T) {
	p := newPanel(t.TempDir())
	p.refresh(t, "", rows(collect.Online, sess("api", collect.Work, "")))
	q := sess("api", collect.Wait, "Do you want to run make test?")
	q.Detail = "Bash · make test"
	a := p.refresh(t, "", rows(collect.Online, q))
	if len(a) != 1 || a[0].Kind != Question || a[0].Text != "Bash · make test" {
		t.Fatalf("%+v", a)
	}
	if a := p.refresh(t, "", rows(collect.Online, q)); len(a) != 0 {
		t.Fatalf("the same question again: %+v", a)
	}
	q2 := sess("api", collect.Wait, "Do you want to push?")
	if a := p.refresh(t, "", rows(collect.Online, q2)); len(a) != 1 || a[0].Text != "Do you want to push?" {
		t.Fatalf("another question is news; with no detail its text is the question: %+v", a)
	}
}

func TestAnAgentThatExitedIsNotAQuestion(t *testing.T) {
	p := newPanel(t.TempDir())
	p.refresh(t, "", rows(collect.Online, sess("api", collect.Work, "")))
	if a := p.refresh(t, "", rows(collect.Online, sess("api", collect.Wait, "Claude exited · Enter resumes"))); len(a) != 0 {
		t.Fatalf("%+v", a)
	}
}

func TestTheSessionInTheViewerAlertsButIsReadAlready(t *testing.T) {
	p := newPanel(t.TempDir())
	p.refresh(t, "fx/api", rows(collect.Online, sess("api", collect.Work, "")))
	a := p.refresh(t, "fx/api", rows(collect.Online, sess("api", collect.Idle, "")))
	if len(a) != 1 {
		t.Fatalf("the tone still plays: %+v", a)
	}
	if m := p.tr.Store.Unread(rows(collect.Online, sess("api", collect.Idle, ""))); len(m) != 0 {
		t.Fatalf("but nothing is unread: %v", m)
	}
}

func TestTwoPanelsAlertOnceBetweenThem(t *testing.T) {
	dir := t.TempDir()
	a, b := newPanel(dir), newPanel(dir)
	work, idle := rows(collect.Online, sess("api", collect.Work, "")), rows(collect.Online, sess("api", collect.Idle, ""))
	a.refresh(t, "", work)
	b.refresh(t, "", work)
	a.refresh(t, "", work)
	b.refresh(t, "", work)
	n := len(a.refresh(t, "", idle)) + len(b.refresh(t, "", idle))
	if n != 1 {
		t.Fatalf("want 1 alert between two panels, got %d", n)
	}
}

func TestAPanelOpenedLaterDoesNotEatAChangeAnotherPanelIsDue(t *testing.T) {
	dir := t.TempDir()
	a := newPanel(dir)
	a.refresh(t, "", rows(collect.Online, sess("api", collect.Work, "")))
	late := newPanel(dir)
	late.at = a.at
	late.refresh(t, "", rows(collect.Online, sess("api", collect.Idle, ""))) // its first: records nothing another panel keeps
	if got := a.refresh(t, "", rows(collect.Online, sess("api", collect.Idle, ""))); len(got) != 1 {
		t.Fatalf("the first panel still owes its alert: %+v", got)
	}
}

func TestStaleRowsNeitherAlertNorEndSessions(t *testing.T) {
	p := newPanel(t.TempDir())
	p.refresh(t, "", rows(collect.Online, sess("api", collect.Work, "")))
	if a := p.refresh(t, "", rows(collect.Stale, sess("api", collect.Idle, ""))); len(a) != 0 {
		t.Fatalf("what a down machine said last is not news: %+v", a)
	}
	if a := p.refresh(t, "", rows(collect.Stale)); len(a) != 0 {
		t.Fatal("no alert")
	}
	if _, err := os.Stat(filepath.Join(p.tr.Store.Dir, "seen", "fx", "api")); err != nil {
		t.Fatal("a stale profile's sessions keep their state")
	}
	if a := p.refresh(t, "", rows(collect.Online, sess("api", collect.Idle, ""))); len(a) != 1 {
		t.Fatalf("back online and finished: the alert it owed, got %+v", a)
	}
}

func TestAnEndedSessionLeavesNoStateBehind(t *testing.T) {
	p := newPanel(t.TempDir())
	p.refresh(t, "", rows(collect.Online, sess("a/b", collect.Work, "")))
	p.refresh(t, "", rows(collect.Online, sess("a/b", collect.Idle, "")))
	seen := filepath.Join(p.tr.Store.Dir, "seen", "fx", "a%2Fb")
	unread := filepath.Join(p.tr.Store.Dir, "unread", "fx", "a%2Fb")
	for _, f := range []string{seen, unread} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("fixture: %s should exist", f)
		}
	}
	p.refresh(t, "", rows(collect.Online))
	for _, f := range []string{seen, unread} {
		if _, err := os.Stat(f); err == nil {
			t.Fatalf("%s outlived its session", f)
		}
	}
	p.refresh(t, "", rows(collect.Online, sess("a/b", collect.Idle, "")))
	if m := p.tr.Store.Unread(rows(collect.Online, sess("a/b", collect.Idle, ""))); len(m) != 0 {
		t.Fatal("a new session with an old name starts fresh")
	}
}

func TestLookingAtASessionClearsItsMark(t *testing.T) {
	p := newPanel(t.TempDir())
	p.refresh(t, "", rows(collect.Online, sess("api", collect.Work, "")))
	p.refresh(t, "", rows(collect.Online, sess("api", collect.Idle, "")))
	p.tr.Store.Read("fx", "api")
	if m := p.tr.Store.Unread(rows(collect.Online, sess("api", collect.Idle, ""))); len(m) != 0 {
		t.Fatalf("%v", m)
	}
}

func TestItReadsTheStateFilesZshWrote(t *testing.T) {
	p := newPanel(t.TempDir())
	p.seeded = true
	d := filepath.Join(p.tr.Store.Dir, "seen", "fx")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "new"), []byte("2999000.123456\x1fwork\x1f\n"), 0o644)
	os.WriteFile(filepath.Join(d, "old"), []byte("work\x1f\n"), 0o644) // before the timestamp was added
	os.WriteFile(filepath.Join(d, "ahead"), []byte("9999999999.5\x1fwork\x1f\n"), 0o644)
	a := p.refresh(t, "", rows(collect.Online, sess("new", collect.Idle, ""), sess("old", collect.Idle, ""), sess("ahead", collect.Idle, "")))
	if len(a) != 2 {
		t.Fatalf("both formats alert; a refresh older than the file has nothing newer to say: %+v", a)
	}
}

func TestALockSomeoneElseHoldsSkipsTrackingThisTime(t *testing.T) {
	p := newPanel(t.TempDir())
	p.tr.LockWait = 50 * time.Millisecond
	lock := filepath.Join(p.tr.Store.Dir, "seen.lock")
	os.MkdirAll(lock, 0o755)
	os.WriteFile(filepath.Join(lock, "pid"), []byte("1\n"), 0o644) // pid 1 is always alive
	p.tr.Now = func() time.Time { return t0 }
	if _, ok := p.tr.Track(rows(collect.Online, sess("api", collect.Work, "")), "", t0, true); ok {
		t.Fatal("the lock is held: no tracking")
	}
	if _, err := os.Stat(lock); err != nil {
		t.Fatal("someone else's lock was removed")
	}
}

func TestALockLeftByADeadRefreshIsBroken(t *testing.T) {
	p := newPanel(t.TempDir())
	lock := filepath.Join(p.tr.Store.Dir, "seen.lock")
	os.MkdirAll(lock, 0o755)
	os.WriteFile(filepath.Join(lock, "pid"), []byte("999999999\n"), 0o644)
	p.tr.Now = func() time.Time { return t0 }
	if _, ok := p.tr.Track(rows(collect.Online, sess("api", collect.Work, "")), "", t0, true); !ok {
		t.Fatal("a dead refresh's lock should be broken")
	}
	if _, err := os.Stat(lock); err == nil {
		t.Fatal("the lock was not released")
	}
}
