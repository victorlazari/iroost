package setup

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/ask"
	"github.com/victorlazari/iroost/internal/checks"
	"github.com/victorlazari/iroost/internal/cli"
)

// Deps is what the rest of iroost gives setup.
type Deps struct {
	// Profiles is the profiles of one run (they live under e.Paths).
	Profiles func(e *cli.Env) Profiles
	// Open is `iroost open`, for "Open it now" on the last screen. nil: setup only says how to open it.
	Open cli.Verb
	// System is the computer. nil: the real one.
	System func(e *cli.Env) checks.System
}

// Verbs is the setup command.
func Verbs(d Deps) map[string]cli.Verb {
	return map[string]cli.Verb{"setup": func(e *cli.Env, args []string) int { return setupCommand(e, args, d) }}
}

const usage = "usage: iroost setup [--plain] [--undo]"

// flags reads setup's options; not ok when one is not an option of setup.
func flags(args []string) (plain, undoing, ok bool) {
	for _, a := range args {
		switch a {
		case "--plain":
			plain = true
		case "--undo":
			undoing = true
		default:
			return false, false, false
		}
	}
	return plain, undoing, true
}

func setupCommand(e *cli.Env, args []string, d Deps) int {
	plain, undoing, ok := flags(args)
	if !ok {
		return e.Die(usage)
	}
	var sys checks.System = checks.NewReal(e)
	if d.System != nil {
		sys = d.System(e)
	}
	switch {
	case undoing:
		return undo(e, sys)
	case d.Profiles == nil:
		return e.Die("setup: this build of iroost has no profiles to set up")
	}
	o := Outside{System: sys, Profiles: d.Profiles(e), Config: e.Paths.Config}
	file := e.Paths.Config + "/setup.state"
	s := NewSession(LoadState(sys, file), saver(sys, file))
	if err := converse(e, o, s, plain); err != nil {
		return e.Die("setup: %v", err)
	}
	switch {
	case s.Open && d.Open != nil:
		return d.Open(e, nil)
	case !s.Done:
		fmt.Fprint(e.Stdout, s.StoppedText())
	}
	return 0
}

// converse runs the session with the front end that fits: line by line when asked, or when a person is not at both
// ends (a pipe, a file); else the full screen, without colour when NO_COLOR is set.
func converse(e *cli.Env, o Outside, s *Session, plain bool) error {
	ctx := context.Background()
	if plain || !ask.IsTerminal(e.Stdin) || !ask.IsTerminal(e.Stdout) {
		runPlain(ctx, o, s, e.Stdin, e.Stdout)
		return nil
	}
	_, err := tea.NewProgram(newModel(ctx, o, s, e.Getenv("NO_COLOR") == "")).Run()
	return err
}

// undo takes iroost's lines out of the shell's startup files: what "Start iroost when I open my terminal" added,
// and what install.sh added before there was a setup. Asking for --undo is the yes.
func undo(e *cli.Env, s checks.System) int {
	home, found := s.Getenv("HOME"), false
	for _, file := range []string{home + "/.zshrc", home + "/.bashrc"} {
		text, _ := s.Read(file)
		rest, n := withoutHook(text)
		if n == 0 {
			continue
		}
		found = true
		if err := s.Write(file, rest); err != nil {
			return e.Die("setup --undo: cannot write %s: %v", file, err)
		}
		fmt.Fprintf(e.Stdout, "Removed the %d lines marked \"iroost\" from %s\n", n, file)
	}
	if !found {
		fmt.Fprintln(e.Stdout, strings.TrimSpace(`There are no lines marked "iroost" in your shell's startup files. Nothing was changed.`))
	}
	return 0
}
