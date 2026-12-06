package doctor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
)

func section(title string, results ...check.Result) check.Section {
	return check.Section{Title: title, Run: func(*cli.Env) []check.Result { return results }}
}

// doctor runs it with what the person types and returns what it printed and its exit code.
func doctor(typed string, args []string, sections ...check.Section) (string, int) {
	var out bytes.Buffer
	e := &cli.Env{Stdin: strings.NewReader(typed), Stdout: &out, Stderr: &out}
	code := run(e, args, sections)
	return out.String(), code
}

func TestAllGood(t *testing.T) {
	out, code := doctor("", nil,
		section("this computer", check.Result{Status: check.OK, Text: "tmux 3.8"},
			check.Result{Status: check.Info, Text: "agy is not on this computer", Hint: "see agy's site"}),
		section("profiles", check.Result{Status: check.Missing, Text: "Claude Code is not on this computer"}))
	want := `this computer
  ✓ tmux 3.8
  · agy is not on this computer
      → see agy's site

profiles
  · Claude Code is not on this computer

  all good
`
	if out != want || code != 0 {
		t.Errorf("code %d, got:\n%s\nwant:\n%s", code, out, want)
	}
}

func TestAProblemFailsAndPointsAtTheGuide(t *testing.T) {
	out, code := doctor("", nil, section("this computer",
		check.Result{Status: check.Problem, Text: "tmux is not on this computer", Hint: "install it with: brew install tmux"}))
	want := `this computer
  ✗ tmux is not on this computer
      → install it with: brew install tmux

  something needs fixing: see docs/troubleshooting.md
`
	if out != want || code != 1 {
		t.Errorf("code %d, got:\n%s\nwant:\n%s", code, out, want)
	}
}

func TestWithFixablesDoctorSaysHowToApplyThem(t *testing.T) {
	fix := &check.Fix{What: "install tmux", Shows: []string{"brew install tmux"}, Do: func(context.Context, io.Writer) error { return nil }}
	out, _ := doctor("", nil, section("this computer", check.Result{Status: check.Problem, Text: "no tmux", Fix: fix}))
	if !strings.HasSuffix(out, "\n  something needs fixing: see docs/troubleshooting.md\n  iroost doctor --fix can fix 1 of these for you; it asks before each one\n") {
		t.Errorf("got:\n%s", out)
	}
}

func TestAnOptionIroostDoesNotKnowIsRefused(t *testing.T) {
	out, code := doctor("", []string{"--nope"}, section("x"))
	if code != 1 || out != "iroost: usage: iroost doctor [--fix]\n" {
		t.Errorf("code %d: %q", code, out)
	}
}

// broken is a computer with two things wrong; each fix, once done, makes its line good.
type broken struct {
	tmux, ghostty bool
	failing       bool
	did           []string
}

func (b *broken) sections() []check.Section {
	return []check.Section{{Title: "this computer", Run: func(*cli.Env) []check.Result {
		var out []check.Result
		if b.tmux {
			out = append(out, check.Result{Status: check.OK, Text: "tmux 3.8"})
		} else {
			out = append(out, check.Result{Status: check.Problem, Text: "tmux is not on this computer",
				Fix: &check.Fix{What: "install tmux", Shows: []string{"brew install tmux"}, Do: func(context.Context, io.Writer) error {
					b.did = append(b.did, "tmux")
					if b.failing {
						return errors.New("no network")
					}
					b.tmux = true
					return nil
				}}})
		}
		if b.ghostty {
			out = append(out, check.Result{Status: check.OK, Text: "Ghostty: Ctrl+C copies"})
		} else {
			out = append(out, check.Result{Status: check.Missing, Text: "Ghostty: Ctrl+C does not copy yet",
				Fix: &check.Fix{What: "make Ctrl+C copy in Ghostty", Changes: true, Shows: []string{"add this line to /h/config:", "    keybind = x"},
					Do: func(context.Context, io.Writer) error { b.did = append(b.did, "ghostty"); b.ghostty = true; return nil }}})
		}
		return out
	}}}
}

func TestFixAsksBeforeEachFixAndEnterIsYesOnlyWhenNoFileOfThePersonsChanges(t *testing.T) {
	b := &broken{}
	out, code := doctor("\n\n", []string{"--fix"}, b.sections()...)
	want := `this computer
  ✗ tmux is not on this computer
  · Ghostty: Ctrl+C does not copy yet

Fix 1 of 2: install tmux
This runs:
    brew install tmux

  1) Yes, do it        (suggested)
  2) No, leave it

Your answer [1]: 
  ✓ OK        Done.

Fix 2 of 2: make Ctrl+C copy in Ghostty
This changes a file of yours:
    add this line to /h/config:
        keybind = x

  1) Yes, do it
  2) No, leave it      (suggested)

Your answer [2]: 
  – SKIPPED   Nothing was changed.

this computer
  ✓ tmux 3.8
  · Ghostty: Ctrl+C does not copy yet

  all good
`
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	if code != 0 || strings.Join(b.did, ",") != "tmux" {
		t.Errorf("code %d, did %v", code, b.did)
	}
}

func TestFixAppliesOnlyWhatWasConfirmed(t *testing.T) {
	b := &broken{}
	_, code := doctor("2\n1\n", []string{"--fix"}, b.sections()...)
	if strings.Join(b.did, ",") != "ghostty" || code != 1 {
		t.Errorf("did %v, code %d (tmux is still missing)", b.did, code)
	}
	b = &broken{}
	_, _ = doctor("no\nyes\n", []string{"--fix"}, b.sections()...)
	if strings.Join(b.did, ",") != "ghostty" {
		t.Errorf("words: did %v", b.did)
	}
	// The answers ran out (a pipe that closed): nothing more is done.
	b = &broken{}
	out, _ := doctor("", []string{"--fix"}, b.sections()...)
	if len(b.did) != 0 || strings.Count(out, "SKIPPED") != 2 {
		t.Errorf("no answer: did %v\n%s", b.did, out)
	}
	// An answer that is neither is asked again, in words.
	b = &broken{}
	out, _ = doctor("maybe\n1\n2\n", []string{"--fix"}, b.sections()...)
	if !strings.Contains(out, "Please type 1 or 2.\n") || strings.Join(b.did, ",") != "tmux" {
		t.Errorf("did %v\n%s", b.did, out)
	}
}

func TestAFixThatFailsSaysWhy(t *testing.T) {
	b := &broken{failing: true, ghostty: true}
	out, code := doctor("1\n", []string{"--fix"}, b.sections()...)
	if !strings.Contains(out, "  ✗ PROBLEM   It did not work: no network\n") || code != 1 {
		t.Errorf("code %d\n%s", code, out)
	}
}

func TestFixWithNothingToFixSaysSo(t *testing.T) {
	out, code := doctor("", []string{"--fix"}, section("this computer", check.Result{Status: check.OK, Text: "tmux 3.8"},
		check.Result{Status: check.Problem, Text: "no profiles yet", Hint: "iroost setup"}))
	if !strings.Contains(out, "\nThere is nothing here that iroost can fix by itself.\n") || code != 1 || strings.Count(out, "this computer") != 1 {
		t.Errorf("code %d\n%s", code, out)
	}
}

func TestVerbsPutThisComputerAndGitHubFirst(t *testing.T) {
	titles := []string{}
	for _, s := range sections(&cli.Env{Getenv: func(string) string { return "" }}, []check.Section{section("alerts"), section("profiles")}) {
		titles = append(titles, s.Title)
	}
	if got := strings.Join(titles, "|"); got != "this computer|github (the pull requests under your sessions)|alerts|profiles" {
		t.Errorf("sections = %s", got)
	}
	if _, ok := Verbs()["doctor"]; !ok {
		t.Error("no doctor command")
	}
}
