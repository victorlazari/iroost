package session

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

// Verbs are this package's commands.
func Verbs() map[string]cli.Verb {
	return map[string]cli.Verb{"start": start, "run": run, "attach": attach}
}

// startCommand is the command of a session started with `iroost start`, and its agent. prompt (IROOST_PROMPT) is the
// first message; a resumed conversation does not get it again. A terminal has no command: tmux starts the machine's
// own shell.
func startCommand(p profile.Profile, model, name string, args []string, prompt string) (cmd, agent string) {
	first := func(flag ...string) string {
		if prompt == "" {
			return with(args...)
		}
		return with(slices.Concat(args, flag, []string{prompt})...)
	}
	switch model {
	case "term":
		return "", "term"
	case "opencode":
		oc := quote(p.Opencode) + " --auto"
		return keep("opencode", oc+first("--prompt"), oc+" --continue"), "opencode"
	case "agy":
		ag := quote(p.Agy) + " --dangerously-skip-permissions"
		return keep("agy", ag+first("--prompt-interactive"), ag+" --continue"), "agy"
	}
	claude := quote(p.Claude) + " --model " + model + " --dangerously-skip-permissions --effort medium --remote-control " +
		quote(name)
	return keep("Claude", claude+first(), claude+with(args...)+" --continue"), "claude"
}

var models = map[string]bool{"opus": true, "sonnet": true, "agy": true, "opencode": true, "term": true}

// startProblem says what is wrong with what `iroost start` was asked; empty when nothing.
func startProblem(model, name string) string {
	if !models[model] || name == "" {
		return "usage: iroost start PROFILE opus|sonnet|agy|opencode|term NAME [claude, agy or opencode args]"
	}
	if strings.ContainsAny(name, ".:/|") {
		return `session names cannot contain ".", ":", "/" or "|"`
	}
	return ""
}

// word is args[i], or nothing when there are fewer.
func word(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func or(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// code is a finished command's exit code.
func code(err error) int {
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit) && exit.ExitCode() > 0:
		return exit.ExitCode()
	}
	return 1
}

// start: PROFILE opus|sonnet|agy|opencode|term NAME [the agent's args]. It prints what the machine says while the
// session starts: its folder, a trusted repository, Claude's Remote Control link.
func start(e *cli.Env, args []string) int {
	p, err := profile.Load(e.Paths.Profiles, word(args, 0), e.Home)
	if err != nil {
		return e.Die("%v", err)
	}
	model, name := word(args, 1), word(args, 2)
	if problem := startProblem(model, name); problem != "" {
		return e.Die("%s", problem)
	}
	cmd, agent := startCommand(p, model, name, args[3:], e.Getenv("IROOST_PROMPT"))
	fmt.Fprintf(e.Stdout, "starting: %s on %s\n", name, p.Name)
	return code(machine.Host{Home: e.Home}.Exec(context.Background(), p, e.Stdout, e.Stderr, scripts.Exp+scripts.Start,
		name, cmd, or(p.Root, p.Repos, "~"), p.Repos, model, agent, e.Getenv("IROOST_DIR")))
}

// attach: PROFILE NAME. This terminal into a session (Ctrl-b d leaves it).
func attach(e *cli.Env, args []string) int {
	if word(args, 1) == "" {
		return e.Die("usage: iroost attach PROFILE NAME")
	}
	p, err := profile.Load(e.Paths.Profiles, args[0], e.Home)
	if err != nil {
		return e.Die("%v", err)
	}
	return code(machine.Host{Home: e.Home}.RunTTY(p, scripts.Clip+scripts.Attach, args[1]))
}
