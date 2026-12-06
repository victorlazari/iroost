package setup

import (
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

type (
	tea_Msg = tea.Msg
	tea_Cmd = tea.Cmd
)

// The rules that hold on every screen. This file is read last, so every screen the other tests looked at is here.

func everyShot(t *testing.T) []string {
	if len(shots) == 0 {
		t.Skip("no screens were looked at in this run")
	}
	names := make([]string, 0, len(shots))
	for n := range shots {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func TestNoScreenIsWiderThan72Columns(t *testing.T) {
	for _, name := range everyShot(t) {
		for i, line := range shots[name] {
			if n := utf8.RuneCountInString(stripSGR(line)); n > Width {
				t.Errorf("%s line %d is %d columns: %q", name, i+1, n, line)
			}
		}
	}
}

var anySGR = regexp.MustCompile("\x1b\\[([0-9;]*)m")

func TestColourIsBoldGreenAndRedAndNeverGrey(t *testing.T) {
	allowed := map[string]bool{"0": true, "1": true, "31": true, "32": true}
	coloured := 0
	for _, name := range everyShot(t) {
		text := strings.Join(shots[name], "\n")
		if strings.HasSuffix(name, ".plain") {
			if strings.Contains(text, "\x1b") {
				t.Errorf("%s: the line-by-line screen has an escape sequence", name)
			}
			continue
		}
		for _, m := range anySGR.FindAllStringSubmatch(text, -1) {
			coloured++
			if !allowed[m[1]] {
				t.Errorf("%s: colour %q (dim, grey and the 256 colours are not used)", name, m[1])
			}
		}
		if strings.Count(text, "\x1b") != len(anySGR.FindAllString(text, -1)) {
			t.Errorf("%s: an escape sequence that is not a colour (setup moves no cursor itself)", name)
		}
	}
	if coloured == 0 {
		t.Error("no screen had a colour: nothing was checked")
	}
}

func TestEveryResultSaysItInAWordNotOnlyInColour(t *testing.T) {
	word := regexp.MustCompile(`^  (✓ OK|✗ PROBLEM|✗ MISSING)  `)
	for _, name := range everyShot(t) {
		for _, line := range shots[name] {
			plain := stripSGR(line)
			if (strings.Contains(line, "\x1b[32m") || strings.Contains(line, "\x1b[31m")) && !word.MatchString(plain) && !strings.HasPrefix(plain, "  ✓ ") {
				t.Errorf("%s: a coloured line without its word: %q", name, plain)
			}
		}
	}
}

func TestEveryScreenEndsWithTheControlsAndShowsItsStep(t *testing.T) {
	step := regexp.MustCompile(`^Step [1-9] of 9$`)
	for _, name := range everyShot(t) {
		lines := shots[name]
		if !step.MatchString(lines[0]) || lines[1] != "" {
			t.Errorf("%s starts with %q", name, lines[0])
		}
		text := strings.Join(lines, "\n")
		if !strings.Contains(text, "Enter = continue    b = back    ? = what is this\nq = quit (your progress is saved)") {
			t.Errorf("%s has no controls line", name)
		}
		if strings.HasSuffix(name, ".tui") && !strings.HasSuffix(text, "q = quit (your progress is saved)") {
			t.Errorf("%s: the controls are not at the bottom", name)
		}
	}
}

func TestEveryPageWasLookedAt(t *testing.T) {
	everyShot(t)
	if len(shots) < 150 {
		t.Errorf("only %d screens were compared with a golden file", len(shots))
	}
}

func TestOneQuestionPerScreen(t *testing.T) {
	for _, name := range everyShot(t) {
		if n := strings.Count(stripSGR(strings.Join(shots[name], "\n")), "?\n"); n > 1 && !strings.Contains(name, "help") {
			t.Errorf("%s asks %d questions", name, n)
		}
	}
}

func TestTheWordsStayPlain(t *testing.T) {
	// SSH, Tailscale and GitHub are named only on the screens that need them; the jargon of the old installer is gone.
	allowed := map[string]*regexp.Regexp{
		"SSH":       regexp.MustCompile(`^07-other`),
		"Tailscale": regexp.MustCompile(`^(02-|08-phone|08-could-not-write)`),
		"GitHub":    regexp.MustCompile(`^(06-|09-done)`),
	}
	banned := []string{"tailnet", "ttyd", "shell hook", "repositories folder", "performable", "profile", "repos"}
	for _, name := range everyShot(t) {
		text := stripSGR(strings.Join(shots[name], "\n"))
		for word, where := range allowed {
			if strings.Contains(text, word) && !where.MatchString(name) {
				t.Errorf("%s names %s", name, word)
			}
		}
		for _, word := range banned {
			if strings.Contains(text, word) {
				t.Errorf("%s says %q", name, word)
			}
		}
	}
}
