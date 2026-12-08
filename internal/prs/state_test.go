package prs

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestStateAsksGhWhatBecameOfAPullRequest(t *testing.T) {
	w := &fakeWorld{gh: func(call) (string, error) { return "MERGED\n", nil }}
	if got := w.fetcher().State(context.Background(), "https://github.com/o/r/pull/9"); got != "MERGED" {
		t.Fatalf("%q", got)
	}
	if c := w.calls[0]; c.name != "gh" || strings.Join(c.args, " ") != "pr view https://github.com/o/r/pull/9 --json state --jq .state" {
		t.Fatalf("%+v", c)
	}
}

func TestStateSaysNothingWhenGhCannotAnswerOrAnswersOddly(t *testing.T) {
	w := &fakeWorld{gh: func(call) (string, error) { return "", errors.New("exit 1") }}
	if got := w.fetcher().State(context.Background(), "u"); got != "" {
		t.Fatalf("%q", got)
	}
	w = &fakeWorld{gh: func(call) (string, error) { return `{"message":"Bad credentials"}`, nil }}
	if got := w.fetcher().State(context.Background(), "u"); got != "" {
		t.Fatalf("not a state: %q", got)
	}
	w = &fakeWorld{noGh: true}
	if got := w.fetcher().State(context.Background(), "u"); got != "" || len(w.calls) != 0 {
		t.Fatalf("no gh, no answer: %q", got)
	}
}

func TestStateTriesAgainWithoutAStaleToken(t *testing.T) {
	w := &fakeWorld{env: map[string]string{"GITHUB_TOKEN": "old"}}
	w.gh = func(c call) (string, error) {
		if c.env["GITHUB_TOKEN"] != "" {
			return "", errors.New("401")
		}
		return "CLOSED", nil
	}
	if got := w.fetcher().State(context.Background(), "u"); got != "CLOSED" {
		t.Fatalf("%q", got)
	}
}
