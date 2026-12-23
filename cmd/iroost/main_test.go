package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/scripts"
)

// say runs iroost with args and returns what it printed and its exit code.
func say(t *testing.T, verbs map[string]cli.Verb, args ...string) (out, errs string, code int) {
	t.Helper()
	var o, e bytes.Buffer
	env := &cli.Env{Stdout: &o, Stderr: &e, Version: "9.8.7", Getenv: func(string) string { return "" }}
	code = dispatch(env, verbs, args)
	return o.String(), e.String(), code
}

func TestBareIroostSuggestsWhatToTryInAFewLines(t *testing.T) {
	out, _, code := say(t, nil)
	if code != 0 || !strings.Contains(out, "iroost open") || !strings.Contains(out, "iroost help") ||
		!strings.Contains(out, "iroost setup") {
		t.Fatalf("code %d:\n%s", code, out)
	}
	if n := strings.Count(out, "\n"); n > 16 {
		t.Fatalf("%d lines is a wall of text, want at most 16", n)
	}
}

func TestHelpListsEveryCommand(t *testing.T) {
	out, _, code := say(t, nil, "help")
	for _, want := range []string{"iroost remote on", "iroost splash", "iroost close", "iroost setup", "iroost doctor [--fix]"} {
		if !strings.Contains(out, want) {
			t.Errorf("help does not list %q", want)
		}
	}
	if code != 0 {
		t.Errorf("code %d", code)
	}
	for _, alias := range []string{"--help", "-h"} {
		if same, _, _ := say(t, nil, alias); same != out {
			t.Errorf("%s differs from help", alias)
		}
	}
}

func TestATypoSaysWhereToLookAndFails(t *testing.T) {
	out, errs, code := say(t, nil, "opne")
	if code != 1 || out != "" || !strings.Contains(errs, "iroost: no command 'opne'") || !strings.Contains(errs, "iroost open") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestVersionIsTheReleaseItWasBuiltFrom(t *testing.T) {
	for _, arg := range []string{"version", "--version"} {
		if out, _, code := say(t, nil, arg); out != "iroost 9.8.7\n" || code != 0 {
			t.Errorf("%s: %q, code %d", arg, out, code)
		}
	}
}

func TestKeysPrintsThePanelsLegend(t *testing.T) {
	if out, _, _ := say(t, nil, "keys"); out != scripts.Keys {
		t.Fatalf("keys printed %q", out)
	}
}

func TestACommandGetsTheWordsAfterItsNameAndItsCodeIsTheExitCode(t *testing.T) {
	var got []string
	verbs := map[string]cli.Verb{"start": func(_ *cli.Env, args []string) int { got = args; return 7 }}
	if _, _, code := say(t, verbs, "start", "mac", "opus", "x"); code != 7 || strings.Join(got, " ") != "mac opus x" {
		t.Fatalf("code %d, args %v", code, got)
	}
}

func TestEveryCommandOfTheHelpExists(t *testing.T) {
	verbs := all()
	for _, name := range []string{"open", "_viewer", "_respawn", "_focus", "_fit", "_back", "_full", "_tab", "_attach", "_quit",
		"_panel", "start", "run", "attach", "list", "prs", "profile", "remote", "doctor", "setup", "notify", "_notify", "_clicked", "_art",
		"_sweep", "_reap", "close", "splash", "version", "--version", "keys", "help"} {
		if _, ok := verbs[name]; !ok {
			t.Errorf("no command %q", name)
		}
	}
}

func TestListAndPrsPrintForTheTerminalsWidth(t *testing.T) {
	for _, c := range []struct{ columns, verb, want string }{
		{"", "list", "--list --width 56"}, {"120", "list", "--list --width 120"},
		{"", "prs", "--prs --width 80"}, {"x", "prs", "--prs --width 80"}, {"99", "prs", "--prs --width 99"},
	} {
		getenv := func(k string) string { return map[string]string{"COLUMNS": c.columns}[k] }
		if got := strings.Join(listArgs(c.verb, getenv), " "); got != c.want {
			t.Errorf("%s with COLUMNS=%q: %s, want %s", c.verb, c.columns, got, c.want)
		}
	}
}
