package tmuxctl

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type rec struct {
	calls [][]string
	out   map[string]string
	fail  string
}

func (r *rec) run(args ...string) (string, error) {
	r.calls = append(r.calls, args)
	if r.fail != "" && args[0] == r.fail {
		return "", errors.New("no such session")
	}
	return r.out[args[0]], nil
}

// gateway/client.js reads the layout's title, which zsh's _fit builds from @iroost_view: KEY|STATE.
func TestSetViewNamesTheSessionAndItsStateForTheBrowsersTitle(t *testing.T) {
	r := &rec{out: map[string]string{"list-clients": "/dev/ttys001\n/dev/ttys002\n"}}
	Layout{Run: r.run}.SetView("42", "fx/api", "wait")
	want := [][]string{
		{"set", "-t", "=iroost-42:", "@iroost_view", "fx/api|wait"},
		{"list-clients", "-t", "=iroost-42", "-F", "#{client_name}"},
		{"refresh-client", "-t", "/dev/ttys001"},
		{"refresh-client", "-t", "/dev/ttys002"},
	}
	if !reflect.DeepEqual(r.calls, want) {
		t.Fatalf("got %q", r.calls)
	}
}

func TestSetViewStopsWhenThereIsNoLayout(t *testing.T) {
	r := &rec{fail: "set"}
	Layout{Run: r.run}.SetView("42", "fx/api", "")
	if len(r.calls) != 1 {
		t.Fatalf("a Ghostty split has no tmux layout: nothing more to do, got %q", r.calls)
	}
}

func TestSystemTalksToTheLayoutServerOnly(t *testing.T) {
	if got := strings.Join(argv("set", "x"), " "); got != "tmux -L iroost set x" {
		t.Fatalf("%q", got)
	}
}
