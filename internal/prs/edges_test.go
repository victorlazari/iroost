package prs

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The tests here pin the edges mutation testing found unguarded.

func TestParseNeedsAnAccountAndAKnownSource(t *testing.T) {
	for _, s := range []string{"\x1fgh\n", "me\x1fhttp\n", "me\x1f\n", "me\n", "\x1fhttp\n"} {
		if l, ok := Parse(s); ok {
			t.Errorf("%q is not a list, got %+v", s, l)
		}
	}
	for _, s := range []string{"me\x1fgh\n", "me\x1fssh\n"} {
		if _, ok := Parse(s); !ok {
			t.Errorf("%q is a list", s)
		}
	}
}

func TestAWorkingGhIsAskedOnceEvenWithATokenSet(t *testing.T) {
	w := &fakeWorld{env: map[string]string{"GITHUB_TOKEN": "good", "GH_TOKEN": "good"}}
	w.gh = func(call) (string, error) { return cacheText, nil }
	if _, err := w.fetcher().Fetch(context.Background()); err != nil || len(w.calls) != 1 {
		t.Fatalf("err %v, %d calls, want one", err, len(w.calls))
	}
}

func TestTheSSHKeysAccountIsTheOneSearched(t *testing.T) {
	w := &fakeWorld{noGh: true, ssh: "Hi octo! You've successfully authenticated, but GitHub does not provide shell access.\n", httpOut: searchJSON}
	f := w.fetcher()
	var asked string
	f.Get = func(_ context.Context, url string) ([]byte, error) { asked = url; return []byte(searchJSON), nil }
	if _, err := f.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "+author:octo&") {
		t.Fatalf("searched %q", asked)
	}
}

func TestTheStoreHasNoListBeforeTheFirstFetchAndIsDueOnTheMinute(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prs")}
	if l, ok := s.Load(); ok || l.Login != "" {
		t.Fatalf("no file: no list, got %+v %v", l, ok)
	}
	now := time.Unix(2_000_000, 0)
	list, _ := Parse(cacheText)
	s.Keep(list, nil, now)
	if !s.Due(now.Add(time.Minute)) {
		t.Fatal("exactly a minute on: due")
	}
}
