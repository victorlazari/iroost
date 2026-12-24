package collect

import (
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
)

var t0 = time.Unix(1_000_000, 0)

func names(rows []Rows) string {
	s := ""
	for _, r := range rows {
		s += r.Profile + ":" + string(r.Health) + " "
	}
	return s
}

// A new profile whose machine is down must not be invisible.
func TestAMachineAskedAndNeverHeardIsListedWithNoSessions(t *testing.T) {
	b := NewBoard()
	b.Failed("down", profile.SSH, t0)
	b.Landed("up", profile.Local, []Session{{Name: "s"}})
	got := b.Rows([]string{"down", "up", "unasked"})
	if names(got) != "down:stale up:online " || len(got[0].Sessions) != 0 || got[0].Kind != profile.SSH {
		t.Fatalf("%s", names(got))
	}
}

func TestDownIsAMachineWhoseLastAskFailed(t *testing.T) {
	b := NewBoard()
	b.Failed("never", profile.SSH, t0)
	b.Seed("seeded", profile.SSH, nil, true, t0)
	if b.Heard("never") || b.Heard("unasked") || !b.Heard("seeded") {
		t.Fatal("heard is a machine that answered")
	}
	if b.Down("srv") {
		t.Fatal("never asked")
	}
	b.Failed("srv", profile.SSH, t0)
	if !b.Down("srv") {
		t.Fatal("it failed")
	}
	b.Landed("srv", profile.SSH, nil)
	if b.Down("srv") {
		t.Fatal("it answered")
	}
}

func TestAMachineThatStopsAnsweringKeepsItsLastRowsStale(t *testing.T) {
	b := NewBoard()
	b.Landed("srv", profile.SSH, []Session{{Name: "a"}, {Name: "b"}})
	b.Failed("srv", profile.SSH, t0.Add(15*time.Second))
	got := b.Rows([]string{"srv"})
	if len(got) != 1 || got[0].Health != Stale || len(got[0].Sessions) != 2 || got[0].Kind != profile.SSH {
		t.Fatalf("%+v", got)
	}
	b.Landed("srv", profile.SSH, nil)
	got = b.Rows([]string{"srv"})
	if got[0].Health != Online || len(got[0].Sessions) != 0 {
		t.Fatalf("an answer with no sessions is fresh and empty: %+v", got)
	}
}

func TestADownMachineIsDueAtTheNextClockRefresh(t *testing.T) {
	b := NewBoard()
	if !b.Due("srv", t0) {
		t.Fatal("never asked: due")
	}
	b.Failed("srv", profile.SSH, t0)
	if b.Due("srv", t0.Add(13*time.Second)) {
		t.Fatal("down 13s ago: not yet")
	}
	if !b.Due("srv", t0.Add(15*time.Second-10*time.Millisecond)) {
		t.Fatal("the 15 s clock a few milliseconds early must not skip a round")
	}
	b.Landed("srv", profile.SSH, nil)
	if !b.Due("srv", t0.Add(22*time.Second)) {
		t.Fatal("answering: always due")
	}
}

func TestSeedShowsTheLastRowsBeforeAnyMachineAnswers(t *testing.T) {
	b := NewBoard()
	b.Seed("a", profile.Local, []Session{{Name: "s"}}, false, t0)
	b.Seed("b", profile.SSH, []Session{{Name: "t"}}, true, t0)
	got := b.Rows([]string{"a", "b"})
	if names(got) != "a:online b:stale " {
		t.Fatalf("%s", names(got))
	}
	if b.Due("b", t0.Add(time.Second)) {
		t.Fatal("seeded down: waits its turn")
	}
}

func TestDropForgetsASessionAtOnce(t *testing.T) {
	b := NewBoard()
	b.Landed("a", profile.Local, []Session{{Name: "x"}, {Name: "y"}})
	b.Drop("a", "x")
	got := b.Rows([]string{"a"})
	if len(got[0].Sessions) != 1 || got[0].Sessions[0].Name != "y" {
		t.Fatalf("%+v", got)
	}
}

func TestFindLooksASessionUp(t *testing.T) {
	b := NewBoard()
	b.Landed("a", profile.Local, []Session{{Name: "x", State: Work}})
	if s, ok := b.Find("a", "x"); !ok || s.State != Work {
		t.Fatal("found")
	}
	if _, ok := b.Find("a", "nope"); ok {
		t.Fatal("not there")
	}
	if _, ok := b.Find("zz", "x"); ok {
		t.Fatal("no such profile")
	}
}
