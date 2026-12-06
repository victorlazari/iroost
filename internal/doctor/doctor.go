// Package doctor is `iroost doctor`: the checks of the setup without its questions. Each part of iroost reports its
// own lines (internal/check); doctor prints them, and with --fix offers each fix a line carries, one yes at a time.
package doctor

import (
	"context"
	"fmt"
	"io"

	"github.com/victorlazari/iroost/internal/ask"
	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/checks"
	"github.com/victorlazari/iroost/internal/cli"
)

// Verbs is the doctor command: this computer and GitHub, then the sections the other parts of iroost report.
func Verbs(more ...check.Section) map[string]cli.Verb {
	return map[string]cli.Verb{"doctor": func(e *cli.Env, args []string) int { return run(e, args, sections(e, more)) }}
}

func sections(e *cli.Env, more []check.Section) []check.Section {
	s := checks.NewReal(e)
	return append([]check.Section{{Title: "this computer", Run: checks.Computer(s)},
		{Title: "github (the pull requests under your sessions)", Run: checks.GitHubLines(s)}}, more...)
}

var marks = map[check.Status]string{check.OK: "✓", check.Info: "·", check.Missing: "·", check.Problem: "✗"}

// report prints every section and returns the fixes its lines carry, and whether a line is a problem.
func report(e *cli.Env, sections []check.Section) (fixes []*check.Fix, bad bool) {
	for i, s := range sections {
		if i > 0 {
			fmt.Fprintln(e.Stdout)
		}
		fmt.Fprintln(e.Stdout, s.Title)
		for _, r := range s.Run(e) {
			fmt.Fprintf(e.Stdout, "  %s %s\n", marks[r.Status], r.Text)
			if r.Hint != "" {
				fmt.Fprintf(e.Stdout, "      → %s\n", r.Hint)
			}
			bad = bad || r.Status == check.Problem
			if r.Fix != nil && r.Status != check.OK {
				fixes = append(fixes, r.Fix)
			}
		}
	}
	return fixes, bad
}

func verdict(out io.Writer, bad bool) int {
	if bad {
		fmt.Fprintln(out, "\n  something needs fixing: see docs/troubleshooting.md")
		return 1
	}
	fmt.Fprintln(out, "\n  all good")
	return 0
}

func run(e *cli.Env, args []string, sections []check.Section) int {
	fix := len(args) == 1 && args[0] == "--fix"
	if len(args) > 0 && !fix {
		return e.Die("usage: iroost doctor [--fix]")
	}
	fixes, bad := report(e, sections)
	if !fix {
		code := verdict(e.Stdout, bad)
		if len(fixes) > 0 {
			fmt.Fprintf(e.Stdout, "  iroost doctor --fix can fix %d of these for you; it asks before each one\n", len(fixes))
		}
		return code
	}
	if len(fixes) == 0 {
		fmt.Fprintln(e.Stdout, "\nThere is nothing here that iroost can fix by itself.")
		return verdict(e.Stdout, bad)
	}
	lines := ask.New(e.Stdin, e.Stdout)
	for i, f := range fixes {
		apply(e.Stdout, lines, f, i+1, len(fixes))
	}
	// The same table again, so the person sees which lines turned good.
	fmt.Fprintln(e.Stdout)
	_, bad = report(e, sections)
	return verdict(e.Stdout, bad)
}

var answers = map[string]bool{"1": true, "y": true, "yes": true, "2": false, "n": false, "no": false}

// yes asks one yes or no. Enter is the suggested answer; when the answers run out, the answer is no.
func yes(out io.Writer, lines *ask.Lines, suggested bool) bool {
	prompt := map[bool]string{true: "Your answer [1]: ", false: "Your answer [2]: "}[suggested]
	for {
		line, ok := lines.Read(prompt)
		if !ok {
			return false
		}
		if line == "" {
			return suggested
		}
		if answer, known := answers[line]; known {
			return answer
		}
		fmt.Fprintln(out, "Please type 1 or 2.")
	}
}

// apply shows exactly what a fix does, asks, and does it only after a yes.
func apply(out io.Writer, lines *ask.Lines, f *check.Fix, n, of int) {
	fmt.Fprintf(out, "\nFix %d of %d: %s\n", n, of, f.What)
	intro, one, two := "This runs:", "  1) Yes, do it        (suggested)", "  2) No, leave it"
	if f.Changes {
		intro, one, two = "This changes a file of yours:", "  1) Yes, do it", "  2) No, leave it      (suggested)"
	}
	fmt.Fprintln(out, intro)
	for _, line := range f.Shows {
		fmt.Fprintln(out, "    "+line)
	}
	fmt.Fprintf(out, "\n%s\n%s\n\n", one, two)
	if !yes(out, lines, !f.Changes) {
		fmt.Fprintln(out, "  – SKIPPED   Nothing was changed.")
		return
	}
	if err := f.Do(context.Background(), out); err != nil {
		fmt.Fprintf(out, "  ✗ PROBLEM   It did not work: %v\n", err)
		return
	}
	fmt.Fprintln(out, "  ✓ OK        Done.")
}
