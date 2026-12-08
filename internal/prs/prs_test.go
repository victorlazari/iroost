package prs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func line(f ...string) string { return strings.Join(f, "\x1f") }

const cacheText = "me\x1fgh\n" +
	"o/api\x1f906\x1ffix(auth): refresh | tokens\x1fhttps://github.com/o/api/pull/906\x1ffalse\x1ffix/token\x1fREVIEW_REQUIRED\x1fSUCCESS\x1f2026-01-01T10:00:00Z\n" +
	"o/web\x1f7\x1fdraft one\x1fhttps://github.com/o/web/pull/7\x1ftrue\x1f\x1f\x1f\x1f2026-01-02T00:00:00Z\n"

func TestParseReadsTheAccountLineThenOneRecordPerPR(t *testing.T) {
	l, ok := Parse(cacheText)
	if !ok || l.Login != "me" || l.Source != "gh" || len(l.PRs) != 2 {
		t.Fatalf("%+v %v", l, ok)
	}
	p := l.PRs[0]
	if p.Repo != "o/api" || p.Number != "906" || p.Title != "fix(auth): refresh | tokens" || p.Draft || p.Branch != "fix/token" ||
		p.Review != "REVIEW_REQUIRED" || p.Checks != "SUCCESS" || p.RepoName() != "api" {
		t.Fatalf("%+v", p)
	}
	if !l.PRs[1].Draft || l.PRs[1].URL != "https://github.com/o/web/pull/7" {
		t.Fatalf("%+v", l.PRs[1])
	}
	if l.Encode() != cacheText {
		t.Fatalf("Encode does not round-trip:\n%q", l.Encode())
	}
}

func TestParseRefusesWhatIsNotAList(t *testing.T) {
	for _, s := range []string{"", "\n", `{"message":"Bad credentials"}` + "\n"} {
		if _, ok := Parse(s); ok {
			t.Errorf("%q is not a list", s)
		}
	}
	if l, ok := Parse("me\x1fssh\n"); !ok || len(l.PRs) != 0 {
		t.Error("an account with no open PRs is a list")
	}
}

func TestStatusPicksTheWorstNewsFirst(t *testing.T) {
	cases := []struct {
		pr    PR
		glyph string
		words string
		tone  Tone
	}{
		{PR{Draft: true, Checks: "FAILURE"}, "◌", "draft", Dim},
		{PR{Checks: "FAILURE", Review: "APPROVED"}, "✗", "checks failed", Bad},
		{PR{Checks: "ERROR"}, "✗", "checks failed", Bad},
		{PR{Checks: "SUCCESS", Review: "CHANGES_REQUESTED"}, "✗", "changes requested", Bad},
		{PR{Checks: "PENDING", Review: "REVIEW_REQUIRED"}, "⧗", "checks running", Pending},
		{PR{Checks: "EXPECTED"}, "⧗", "checks running", Pending},
		{PR{Checks: "SUCCESS", Review: "REVIEW_REQUIRED"}, "⧗", "review required", Pending},
		{PR{Checks: "SUCCESS", Review: "APPROVED"}, "✓", "checks passed · approved", Good},
		{PR{Checks: "SUCCESS"}, "✓", "checks passed", Good},
		{PR{Review: "APPROVED"}, "·", "approved", Dim},
		{PR{}, "·", "", Dim},
	}
	for _, c := range cases {
		if got := c.pr.Status(); got.Glyph != c.glyph || got.Words != c.words || got.Tone != c.tone {
			t.Errorf("%+v: got %+v", c.pr, got)
		}
	}
}

func TestAgeCountsFromGitHubsUTCTime(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if d := (PR{Updated: "2026-01-01T10:00:00Z"}).Age(now); d != 2*time.Hour {
		t.Fatalf("%v", d)
	}
	if d := (PR{Updated: "garbage"}).Age(now); d != 0 {
		t.Fatalf("an unreadable time is now: %v", d)
	}
}

// ---- fetching ----

type call struct {
	name string
	args []string
	env  map[string]string
}

type fakeWorld struct {
	calls   []call
	gh      func(c call) (string, error)
	ssh     string
	httpOut string
	httpErr error
	noGh    bool
	env     map[string]string
}

func (w *fakeWorld) fetcher() Fetcher {
	return Fetcher{
		Run: func(_ context.Context, unset []string, name string, args ...string) (string, error) {
			env := map[string]string{}
			for k, v := range w.env {
				env[k] = v
			}
			for _, k := range unset {
				delete(env, k)
			}
			c := call{name, args, env}
			w.calls = append(w.calls, c)
			if name == "gh" {
				return w.gh(c)
			}
			return w.ssh, errors.New("exit 1") // GitHub always ends an ssh -T greeting with exit 1
		},
		Get:    func(context.Context, string) ([]byte, error) { return []byte(w.httpOut), w.httpErr },
		Getenv: func(k string) string { return w.env[k] },
		LookPath: func(string) (string, error) {
			if w.noGh {
				return "", errors.New("not found")
			}
			return "/bin/gh", nil
		},
	}
}

func TestFetchTakesGhsListAsItIs(t *testing.T) {
	w := &fakeWorld{gh: func(call) (string, error) { return cacheText, nil }}
	l, err := w.fetcher().Fetch(context.Background())
	if err != nil || l.Source != "gh" || len(l.PRs) != 2 {
		t.Fatalf("%+v %v", l, err)
	}
	if len(w.calls) != 1 || !strings.Contains(strings.Join(w.calls[0].args, " "), "is:pr is:open author:@me") {
		t.Fatalf("calls: %+v", w.calls)
	}
}

func TestFetchTriesGhAgainWithoutAStaleToken(t *testing.T) {
	w := &fakeWorld{env: map[string]string{"GITHUB_TOKEN": "old"}}
	w.gh = func(c call) (string, error) {
		if c.env["GITHUB_TOKEN"] != "" {
			return `{"message":"Bad credentials"}`, errors.New("exit 1")
		}
		return cacheText, nil
	}
	l, err := w.fetcher().Fetch(context.Background())
	if err != nil || len(l.PRs) != 2 || len(w.calls) != 2 {
		t.Fatalf("%+v %v calls=%d", l, err, len(w.calls))
	}
}

func TestFetchNeverTakesGhsErrorBodyForAList(t *testing.T) {
	w := &fakeWorld{gh: func(call) (string, error) { return `{"message":"Bad credentials"}`, errors.New("exit 1") }, ssh: "Permission denied"}
	if _, err := w.fetcher().Fetch(context.Background()); err == nil {
		t.Fatal("no gh and no SSH account: an error")
	}
}

const searchJSON = `{"items":[{"repository_url":"https://api.github.com/repos/o/pub","number":12,"title":"t","html_url":"https://github.com/o/pub/pull/12","draft":true,"updated_at":"2026-01-03T00:00:00Z"}]}`

func TestFetchFallsBackToTheSSHKeysPublicPRs(t *testing.T) {
	w := &fakeWorld{noGh: true, ssh: "Hi octo! You've successfully authenticated, but GitHub does not provide shell access.\n", httpOut: searchJSON}
	l, err := w.fetcher().Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := "octo\x1fssh\n" + line("o/pub", "12", "t", "https://github.com/o/pub/pull/12", "true", "", "", "", "2026-01-03T00:00:00Z") + "\n"
	if l.Encode() != want {
		t.Fatalf("got %q", l.Encode())
	}
	w.httpErr = errors.New("offline")
	if _, err := w.fetcher().Fetch(context.Background()); err == nil {
		t.Fatal("GitHub not answering is an error")
	}
}

// ---- the cache ----

func TestStoreKeepsTheLastListWhenAFetchFails(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prs")}
	now := time.Unix(2_000_000, 0)
	if !s.Due(now) {
		t.Fatal("no list yet: due")
	}
	old, _ := Parse(cacheText)
	s.Keep(old, nil, now)
	if s.Due(now.Add(59 * time.Second)) {
		t.Fatal("fetched 59s ago: not due")
	}
	if !s.Due(now.Add(61 * time.Second)) {
		t.Fatal("a minute on: due")
	}
	s.Keep(List{}, errors.New("rate limit"), now.Add(61*time.Second))
	got, ok := s.Load()
	if !ok || got.Encode() != cacheText {
		t.Fatalf("the list was lost: %+v", got)
	}
	if s.Due(now.Add(100 * time.Second)) {
		t.Fatal("a failed fetch waits a minute too")
	}
}

func TestStoreNeverSwapsGhsListForTheSSHKeysPublicOne(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prs")}
	now := time.Unix(2_000_000, 0)
	old, _ := Parse(cacheText)
	s.Keep(old, nil, now)
	s.Keep(List{Login: "me", Source: "ssh"}, nil, now.Add(2*time.Minute))
	if got, _ := s.Load(); got.Source != "gh" || len(got.PRs) != 2 {
		t.Fatalf("%+v", got)
	}
	s.Keep(List{Login: "me", Source: "gh"}, nil, now.Add(4*time.Minute))
	if got, _ := s.Load(); len(got.PRs) != 0 {
		t.Fatalf("a new gh list replaces the old: %+v", got)
	}
}

func TestExpireMakesTheNextAskFetchButKeepsTheList(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prs")}
	now := time.Unix(2_000_000, 0)
	s.Expire() // nothing there: nothing happens
	if _, err := os.Stat(s.Path); err == nil {
		t.Fatal("Expire made a file")
	}
	old, _ := Parse(cacheText)
	s.Keep(old, nil, now)
	s.Expire()
	if !s.Due(now.Add(time.Second)) {
		t.Fatal("expired: due")
	}
	if got, ok := s.Load(); !ok || len(got.PRs) != 2 {
		t.Fatal("the list stays until a fetch has a new one")
	}
}

func TestAFirstFailedFetchLeavesAnEmptyFileThatIsNotAList(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prs")}
	now := time.Unix(2_000_000, 0)
	s.Keep(List{}, errors.New("no account"), now)
	if _, ok := s.Load(); ok {
		t.Fatal("nothing fetched yet: no list")
	}
	if s.Due(now.Add(10 * time.Second)) {
		t.Fatal("it waits a minute before asking again")
	}
}

// A panel killed between creating its temp file and renaming it leaves prs.<pid> behind. Any write sweeps what is
// older than a minute, a failed fetch included, in a state folder whose name holds glob characters too, and leaves a
// recent one (another panel may be writing it right now).
func TestStoreSweepsTempFilesLeftByKilledPanels(t *testing.T) {
	l, _ := Parse(cacheText)
	for name, fetchErr := range map[string]error{"a fetch that landed": nil, "a fetch that failed": errors.New("rate limit")} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "dev [work]*?")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			s := Store{Path: filepath.Join(dir, "prs")}
			now := time.Unix(2_000_000, 0)
			stale, recent := s.Path+".111", s.Path+".222"
			for f, age := range map[string]time.Duration{stale: 2 * time.Minute, recent: 5 * time.Second} {
				if err := os.WriteFile(f, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(f, now.Add(-age), now.Add(-age)); err != nil {
					t.Fatal(err)
				}
			}
			s.Keep(l, fetchErr, now)
			if _, err := os.Stat(stale); err == nil {
				t.Error("a temp file two minutes old is still there")
			}
			if _, err := os.Stat(recent); err != nil {
				t.Error("a recent temp file was swept: another panel may be writing it")
			}
		})
	}
}
