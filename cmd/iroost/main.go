// iroost is the whole tool in one program: the panel, the viewer and their layout, the sessions, the profiles, the
// setup, the doctor and the remote. Each command is a function in a package of internal/; this file only finds it.
package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/victorlazari/iroost/internal/art"
	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/doctor"
	"github.com/victorlazari/iroost/internal/layout"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/notify"
	"github.com/victorlazari/iroost/internal/panelcmd"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/profilecmd"
	"github.com/victorlazari/iroost/internal/remote"
	"github.com/victorlazari/iroost/internal/session"
	"github.com/victorlazari/iroost/internal/setup"
	"github.com/victorlazari/iroost/internal/splash"
	"github.com/victorlazari/iroost/scripts"
)

// version is the release tag this binary was built from: the release build sets it (-ldflags "-X main.version=1.2.3").
var version = "dev"

//go:embed help.txt
var help string

const suggestions = `iroost: your personal stack, and the roost where your sessions nest.
  iroost setup                      set it up, one question at a time
  iroost open                       open the app: sessions, pull requests and a viewer
  iroost list                       print every session, then your open pull requests
  iroost run                        Claude in a new tmux session in this folder
  iroost start PROFILE opus NAME    start a session on a profile (opus|sonnet|agy|opencode|term)
  iroost attach PROFILE NAME        this terminal into a session
  iroost close                      close every open iroost; the sessions keep running in tmux
  iroost profile add                register a machine, guided
  iroost remote on                  the app in a browser on your tailnet
  iroost doctor                     check everything it needs, with the fix for what is missing
  iroost help                       every command and setting
`

func print(text string) cli.Verb {
	return func(e *cli.Env, _ []string) int { io.WriteString(e.Stdout, text); return 0 }
}

// listArgs: `iroost list` prints for a panel's width unless the terminal says its own; `iroost prs` for 80 columns.
func listArgs(verb string, getenv func(string) string) []string {
	width := map[string]int{"list": 56, "prs": 80}[verb]
	if n, err := strconv.Atoi(getenv("COLUMNS")); err == nil && n > 0 {
		width = n
	}
	return []string{"--" + verb, "--width", strconv.Itoa(width)}
}

func list(verb string) cli.Verb {
	return func(e *cli.Env, _ []string) int { return panelcmd.Main(listArgs(verb, e.Getenv), e.Getenv, e.Stderr) }
}

// own are the commands that need no package: they print.
func own() map[string]cli.Verb {
	v := func(e *cli.Env, _ []string) int { fmt.Fprintln(e.Stdout, "iroost", e.Version); return 0 }
	return map[string]cli.Verb{"help": print(help), "-h": print(help), "--help": print(help), "keys": print(scripts.Keys),
		"version": v, "--version": v, "list": list("list"), "prs": list("prs")}
}

func all() map[string]cli.Verb {
	lv := layout.Verbs()
	return cli.Merge(own(), lv, session.Verbs(), profilecmd.Verbs(), notify.Verbs(lv["_goto"]), splash.Verbs(),
		art.Verbs(), remote.Verbs(),
		setup.Verbs(setup.Deps{
			Profiles: func(e *cli.Env) setup.Profiles { return setupProfiles{e} },
			Open:     lv["open"],
		}),
		doctor.Verbs(
			check.Section{Title: "profiles", Run: profilecmd.Checks},
			check.Section{Title: "alerts", Run: notify.Checks},
			check.Section{Title: "remote", Run: remote.Checks},
		))
}

// dispatch runs the command args name. Bare, it suggests what to try; a name it does not know says so and fails.
func dispatch(e *cli.Env, verbs map[string]cli.Verb, args []string) int {
	if len(args) == 0 {
		return print(suggestions)(e, nil)
	}
	if verb, ok := cli.Merge(own(), verbs)[args[0]]; ok {
		return verb(e, args[1:])
	}
	fmt.Fprintf(e.Stderr, "iroost: no command '%s'. Try one of these, or 'iroost help' for all of them.\n%s", args[0], suggestions)
	return 1
}

// self is this program's path, the one a tmux pane or a hook starts again.
func self() string {
	p, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}

func main() {
	// The program's own tmux calls (layout, doctor, session) need the same PATH its scripts get.
	_ = os.Setenv("PATH", machine.Extend(os.Getenv("PATH")))
	dir, _ := os.Getwd()
	e := &cli.Env{Getenv: os.Getenv, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Home: os.Getenv("HOME"),
		Paths: profile.PathsFromEnv(os.Getenv), Dir: dir, Self: self(), Version: version}
	os.Exit(dispatch(e, all(), os.Args[1:]))
}
