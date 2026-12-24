package render

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
)

var now = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func ago(secs int) string {
	return now.Add(-time.Duration(secs) * time.Second).Format("2006-01-02T15:04:05Z")
}

// fixture is the data behind testdata/zsh-*.txt: those files are what the zsh panel (bin/iroost _list, colors
// stripped) printed for the same rows, so the Go list is compared with the fzf panel's own text. One line was
// changed on purpose since: a machine that does not answer is said to be that, where zsh said "stale".
func fixture() Data {
	fx := collect.Rows{Profile: "fx", Kind: profile.Local, Health: collect.Online, Sessions: []collect.Session{
		{Name: "billing-portal", State: collect.Work, Attached: 1, IdleSecs: 720, Model: "opus", Dir: "/r/billing-portal",
			Title: "Docker dev data export and import", Branch: "feat/docker-dev-data", Changed: "3"},
		{Name: "atlas", State: collect.Wait, IdleSecs: 240, Model: "opus", Dir: "/r/atlas", Title: "Fees", Branch: "feat/fees", Changed: "7",
			WaitFor: "Do you want to run make test?", Detail: "d"},
		{Name: "calm", State: collect.Idle, IdleSecs: 7300, Model: "shell", Dir: "/r"},
		{Name: "a-very-long-session-name-that-will-not-fit-the-row", State: collect.Idle, IdleSecs: 90000, Model: "sonnet", Dir: "/r/garden",
			Title: "Review the tmux layer and a very long title that must be cut somewhere", Branch: "main", Changed: "0"},
		{Name: "bye", State: collect.Wait, IdleSecs: 5, Dir: "/r/x", WaitFor: "Claude exited · Enter resumes"},
	}}
	srv := collect.Rows{Profile: "srv", Kind: profile.SSH, Health: collect.Stale, Sessions: []collect.Session{
		{Name: "garden", State: collect.Idle, IdleSecs: 30, Model: "sonnet", Dir: "/srv/garden", Title: "Review the tmux layer", Branch: "main", Changed: "0"},
	}}
	return Data{
		Width:  56,
		Rows:   []collect.Rows{fx, srv},
		Layout: profile.Layout{PRGap: 3, PRMax: 10},
		PRs: &prs.List{Login: "victorlazari", Source: "gh", PRs: []prs.PR{
			{Repo: "o/billing-portal", Number: "906", Title: "fix(auth): refresh expired tokens silently before they expire",
				URL: "https://github.com/o/billing-portal/pull/906", Branch: "fix/token-refresh", Review: "REVIEW_REQUIRED", Checks: "SUCCESS", Updated: ago(7300)},
			{Repo: "o/atlas", Number: "1398", Title: "chore: bump dependencies", URL: "https://github.com/o/atlas/pull/1398",
				Branch: "chore/deps", Review: "APPROVED", Checks: "SUCCESS", Updated: ago(260000)},
			{Repo: "o/web", Number: "7", Title: "wip", URL: "https://github.com/o/web/pull/7", Draft: true, Updated: ago(50)},
			{Repo: "o/api", Number: "12", Title: "broken", URL: "https://github.com/o/api/pull/12", Branch: "fix/x", Checks: "FAILURE", Updated: ago(700)},
		}},
		Unread: map[string]alert.Kind{"fx/a-very-long-session-name-that-will-not-fit-the-row": alert.Done, "fx/atlas": alert.Question},
		Now:    now,
	}
}

func sameAsZsh(t *testing.T, file string, d Data) {
	t.Helper()
	want, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	got := Build(d).Plain()
	if got == string(want) {
		return
	}
	g, w := strings.Split(got, "\n"), strings.Split(string(want), "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			t.Fatalf("%s line %d\n got %q\nwant %q", file, i+1, a, b)
		}
	}
}

func TestTheListIsTheZshPanelsText(t *testing.T) { sameAsZsh(t, "zsh-default.txt", fixture()) }

func TestGlyphsMoveWithTheTick(t *testing.T) {
	d := fixture()
	d.Tick = 4
	sameAsZsh(t, "zsh-tick4.txt", d)
}

func TestAWiderPanelGivesTheNamesAndTitlesTheRoom(t *testing.T) {
	d := fixture()
	d.Width = 80
	sameAsZsh(t, "zsh-wide.txt", d)
}

func TestANarrowPanelNeverGoesUnder40Columns(t *testing.T) {
	d := fixture()
	d.Width = 30
	sameAsZsh(t, "zsh-narrow.txt", d)
}

func TestScrolledSectionsShowTheirBarsAndStepRows(t *testing.T) {
	d := fixture()
	d.Rows[0], d.Rows[1] = d.Rows[1], d.Rows[0] // order=srv,fx
	d.Layout = profile.Layout{Gaps: map[string]int{"fx": 2}, PRGap: 1, PRMax: 2, SessMax: 3}
	d.SessScroll, d.PRScroll = 1, 1
	sameAsZsh(t, "zsh-scrolled.txt", d)
}

func TestCollapsedPullRequestsKeepOnlyTheirHeading(t *testing.T) {
	d := fixture()
	d.Layout = profile.Layout{Gaps: map[string]int{"fx": 1, "srv": 1}, PRGap: 0, PRMax: 0}
	sameAsZsh(t, "zsh-collapsed.txt", d)
}

func TestNoProfilesSaysHowToAddOne(t *testing.T) {
	sameAsZsh(t, "zsh-empty.txt", Data{Width: 56, NoProfiles: true, Now: now})
}

func TestScrollPastTheEndIsClamped(t *testing.T) {
	d := fixture()
	d.Layout.SessMax, d.Layout.PRMax = 2, 1
	d.SessScroll, d.PRScroll = 99, 99
	l := Build(d)
	if l.SessScroll != 4 || l.PRScroll != 3 {
		t.Fatalf("6 sessions 2 shown: last offset 4; 4 PRs 1 shown: 3; got %d %d", l.SessScroll, l.PRScroll)
	}
	d.SessScroll, d.PRScroll = -5, -5
	if l = Build(d); l.SessScroll != 0 || l.PRScroll != 0 {
		t.Fatalf("got %d %d", l.SessScroll, l.PRScroll)
	}
}

func TestTheSummaryCountsAndSaysWhenABrowserIsConnected(t *testing.T) {
	d := fixture()
	d.Web = true
	d.Unread = nil
	if got := Build(d).Summary; got != "6 sessions · 1▶ 2⧗ 3· · ⇄ web" {
		t.Fatalf("%q", got)
	}
}

func TestNoPullRequestsSectionWithoutAList(t *testing.T) {
	d := fixture()
	d.PRs = nil
	for _, it := range Build(d).Items {
		if strings.HasPrefix(it.Key, "+pr") {
			t.Fatalf("unexpected %q", it.Key)
		}
	}
	d.PRs = &prs.List{Login: "me", Source: "gh"}
	for _, it := range Build(d).Items {
		if strings.HasPrefix(it.Key, "+pr") {
			t.Fatal("an account with no open PRs shows no section")
		}
	}
}

func TestWideCharactersAreCutByWhatTheyTakeOnScreen(t *testing.T) {
	d := Data{Width: 56, Now: now, Rows: []collect.Rows{{Profile: "fx", Kind: profile.Local, Health: collect.Online, Sessions: []collect.Session{
		{Name: "日本語のセッション名はとても長いのでここで切れます", State: collect.Idle, Model: "opus", Title: "タイトル"},
	}}}}
	for _, it := range Build(d).Items {
		for _, ln := range it.Lines {
			if w := ln.Width(); w > 54 {
				t.Fatalf("%q is %d cells wide, the list has 54", ln.Text(), w)
			}
		}
	}
}
