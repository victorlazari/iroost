package legacy

import (
	"context"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
)

func branchRows() []collect.Rows {
	return []collect.Rows{{Profile: "fx", Kind: profile.Local, Health: collect.Online, Sessions: []collect.Session{
		{Name: "api", State: collect.Idle, Dir: "/r/api", Branch: "feat", IdleSecs: 5}}}}
}

func TestTheBridgeConfirmsAMergeWithGhOnlyWhenAPullRequestLeavesTheList(t *testing.T) {
	f := newFixture(t)
	var asked []string
	f.PRState = func(_ context.Context, url string) string { asked = append(asked, url); return "MERGED" }
	list := &prs.List{PRs: []prs.PR{{Repo: "o/api", URL: "u9", Branch: "feat", Checks: "SUCCESS"}}}
	if got := f.Watch(list, branchRows()); got != nil || len(asked) != 0 {
		t.Fatalf("first sight asks nothing: %v %v", got, asked)
	}
	got := f.Watch(&prs.List{}, branchRows())
	if len(got) != 1 || got[0].Kind != mascots.Merged || got[0].Key() != "fx/api" || len(asked) != 1 || asked[0] != "u9" {
		t.Fatalf("%+v %v", got, asked)
	}
	if again := f.Watch(&prs.List{}, branchRows()); again != nil || len(asked) != 1 {
		t.Fatalf("once: %v %v", again, asked)
	}
	if f.Watch(nil, branchRows()) != nil {
		t.Fatal("no list, no news")
	}
}

func TestTheBridgeCountsATaskOnceAcrossPanelsAndRestarts(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"IROOST_MASCOT_THEME": "cats", "IROOST_POKEMON": "text"})
	ev := []mascots.Event{{Kind: mascots.Finished, Profile: "fx", Session: "api", At: time.Unix(2_000_000, 0)}}
	if got := f.Count(ev); len(got) != 1 {
		t.Fatal("new")
	}
	// Another panel's bridge over the same state folder sees the same reply end.
	other := New(f.Paths, f.Home, "8", f.Self)
	if got := other.Count(ev); len(got) != 0 {
		t.Fatal("seen")
	}
	if st := f.Pets(petRows(), nil, false).Stats["fx/api"]; st.Tasks != 1 {
		t.Fatalf("%+v", st)
	}
}
