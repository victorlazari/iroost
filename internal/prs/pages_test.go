package prs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestEveryPageOfGhIsOneList(t *testing.T) {
	header := "me" + us + "gh\n"
	row := func(n string) string { return "o/r" + us + n + us + "t" + us + "u" + n + "\n" }
	f := Fetcher{
		Getenv:   func(string) string { return "" },
		LookPath: func(string) (string, error) { return "gh", nil },
		Run: func(_ context.Context, _ []string, _ string, args ...string) (string, error) {
			if !strings.Contains(strings.Join(args, " "), "--paginate") {
				return "", errors.New("one page only")
			}
			return header + row("1") + header + row("2") + header + row("3"), nil
		},
	}
	l, err := f.Fetch(context.Background())
	if err != nil || len(l.PRs) != 3 || l.PRs[2].Number != "3" {
		t.Fatalf("%v %+v", err, l)
	}
}

func TestTheSSHSearchReadsUntilAShortPage(t *testing.T) {
	var asked []string
	f := Fetcher{
		LookPath: func(string) (string, error) { return "", errors.New("no gh") },
		Run:      func(context.Context, []string, string, ...string) (string, error) { return "Hi me! hello", nil },
		Get: func(_ context.Context, url string) ([]byte, error) {
			asked = append(asked, url)
			n := 100
			if len(asked) == 2 {
				n = 1
			}
			items := strings.TrimSuffix(strings.Repeat(`{"number":7},`, n), ",")
			return []byte(fmt.Sprintf(`{"items":[%s]}`, items)), nil
		},
	}
	l, err := f.Fetch(context.Background())
	if err != nil || len(l.PRs) != 101 || len(asked) != 2 || !strings.HasSuffix(asked[1], "&page=2") {
		t.Fatalf("%v, %d pull requests, %v", err, len(l.PRs), asked)
	}
}
