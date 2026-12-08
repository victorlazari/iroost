package mascots

import (
	"os"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
)

func TestTheTaskEventsAreTheRepliesThatEndedAndWhenTheyEnded(t *testing.T) {
	snap := time.Unix(1_000_000, 0)
	rows := []collect.Rows{{Profile: "fx", Sessions: []collect.Session{{Name: "api", IdleSecs: 7}, {Name: "web", IdleSecs: 1}}}}
	got := TaskEvents([]alert.Alert{
		{Kind: alert.Done, Profile: "fx", Session: "api"},
		{Kind: alert.Question, Profile: "fx", Session: "web"}, // asking is no task
	}, rows, snap)
	if len(got) != 1 || got[0].Kind != Finished || got[0].Key() != "fx/api" || !got[0].At.Equal(snap.Add(-7*time.Second)) {
		t.Fatalf("%+v", got)
	}
	if got[0].State() != StateCelebrate || (Event{Kind: Failed}).State() != StateSad {
		t.Fatal("a win celebrates, a failure is sad")
	}
}

func TestATaskSeenAgainWithinTheScansDelayIsTheSameTask(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	at := time.Unix(1_000_000, 0)
	for _, c := range []struct {
		at      time.Time
		counted bool
	}{{at, true}, {at, false}, {at.Add(3 * time.Second), false}, {at.Add(-3 * time.Second), false}, {at.Add(40 * time.Second), true}} {
		if _, counted := s.CountTask("fx", "api", c.at); counted != c.counted {
			t.Fatalf("%v: counted %v, want %v", c.at.Sub(at), counted, c.counted)
		}
	}
	if st := s.StatsOf("fx", "api"); st.Tasks != 2 {
		t.Fatalf("%+v", st)
	}
}

func TestTheWatchKeepsWhatItSawAndAGarbledFileIsAFirstSight(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	sessions := []Ref{{"fx", "api", "api", "feat"}}
	pr := PR{URL: "u9", Repo: "api", Branch: "feat", Checks: "PENDING"}
	if got := s.WatchPRs([]PR{pr}, sessions, nil); got != nil {
		t.Fatalf("a first sight only notes: %+v", got)
	}
	if err := os.WriteFile(s.watchPath(), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	pr.Checks = "FAILURE"
	if got := s.WatchPRs([]PR{pr}, sessions, nil); got != nil {
		t.Fatalf("what it kept is unreadable: it starts again, and says nothing: %+v", got)
	}
	pr.Checks = "SUCCESS"
	s.WatchPRs([]PR{pr}, sessions, nil)
	pr.Checks = "ERROR"
	if got := s.WatchPRs([]PR{pr}, sessions, nil); len(got) != 1 || got[0].Kind != Failed || got[0].Key() != "fx/api" {
		t.Fatalf("%+v", got)
	}
}

func TestAPullRequestWithNoBranchBelongsToNoSession(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	sessions := []Ref{{"fx", "api", "api", ""}} // a session outside a git branch
	pr := PR{URL: "u", Repo: "api", Branch: "", Checks: "SUCCESS"}
	s.WatchPRs([]PR{pr}, sessions, nil)
	pr.Checks = "FAILURE"
	if got := s.WatchPRs([]PR{pr}, sessions, nil); got != nil {
		t.Fatalf("%+v", got)
	}
}
