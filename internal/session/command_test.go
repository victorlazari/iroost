package session

import (
	"os/exec"
	"strings"
	"testing"
)

func TestAWordReachesTheShellAsItWasTyped(t *testing.T) {
	for _, w := range []string{"plain", "two words", "it's", `a"b`, "$HOME", "~/x", "", "*", "a;b", "é", "--flag=1", "/usr/bin/claude"} {
		out, err := exec.Command("sh", "-c", "printf %s "+quote(w)).Output()
		if err != nil || string(out) != w {
			t.Errorf("%q came out as %q (%v) from %s", w, out, err, quote(w))
		}
	}
	if quote("/usr/bin/claude") != "/usr/bin/claude" || quote("--model") != "--model" {
		t.Error("a word that needs no quotes gets none: ps and the pane's title stay readable")
	}
	if got := words([]string{"a b", "c"}); got != "'a b' c" {
		t.Errorf("words: %s", got)
	}
	if with() != "" || with("a b") != " 'a b'" {
		t.Errorf("with: %q %q", with(), with("a b"))
	}
}

func TestASessionOutlivesItsAgentAndOnlyEndClosesIt(t *testing.T) {
	got := keep("Claude", "claude --model opus", "claude --continue")
	want := `trap : INT; claude --model opus; while :; do printf '\n  Claude exited. Enter: resume this conversation · type end + Enter: close the session\n  > '; read -r a || a=; [ "$a" = end ] && break; claude --continue; done`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	// Run it: the first command, then Enter resumes, then "end" closes; the end of input alone never does.
	cmd := exec.Command("sh", "-c", keep("X", "echo first", "echo again"))
	cmd.Stdin = strings.NewReader("\nend\n")
	out, err := cmd.Output()
	if err != nil || strings.Count(string(out), "again") != 1 || !strings.HasPrefix(string(out), "first\n") ||
		strings.Count(string(out), "X exited. Enter: resume this conversation") != 2 {
		t.Fatalf("%q %v", out, err)
	}
}

func TestTheModelsFamilyIsWhatThePanelShows(t *testing.T) {
	for model, want := range map[string]string{"claude-opus-4-5": "opus", "sonnet": "sonnet", "claude-haiku-4": "haiku",
		"claude-fable-5-2": "fable", "gpt": "gpt", "": ""} {
		if got := family(model); got != want {
			t.Errorf("%q: %q, want %q", model, got, want)
		}
	}
}

func TestHasFindsAFlagOrAPrefixAmongTheArguments(t *testing.T) {
	flags := []string{"-p", "--print"}
	for _, c := range []struct {
		args []string
		want bool
	}{{nil, false}, {[]string{"x", "-p"}, true}, {[]string{"--print"}, true}, {[]string{"--print=json"}, true},
		{[]string{"--printer", "-px"}, false}, {[]string{"hello"}, false}} {
		if got := has(c.args, flags, "--print="); got != c.want {
			t.Errorf("%v: %v", c.args, got)
		}
	}
}
