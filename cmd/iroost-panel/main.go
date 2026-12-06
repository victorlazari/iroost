// iroost-panel is the sidebar: the sessions of every profile, the pull requests and the footer, drawn by one
// process that owns its terminal. `iroost _panel` runs it in place of the fzf panel when it is installed
// (IROOST_PANEL=fzf keeps fzf). It is not meant to be started by hand: it needs the panel's ID, which `iroost open`
// makes, and the path of the zsh tool, whose verbs it still runs for menus and prompts.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/legacy"
	"github.com/victorlazari/iroost/internal/panel"
	"github.com/victorlazari/iroost/internal/profile"
)

type config struct {
	options panel.Options
	paths   profile.Paths
	home    string
	self    string // bin/iroost
}

// A panel's ID names files in the state folder: digits from `iroost open`, never a path.
var idForm = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// settings reads the arguments and the variables the zsh tool reads too.
func settings(args []string, getenv func(string) string) (config, error) {
	fs := flag.NewFlagSet("iroost-panel", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	id := fs.String("id", "", "the panel's ID")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	c := config{home: getenv("HOME"), self: getenv("IROOST_SELF"), paths: profile.PathsFromEnv(getenv)}
	switch {
	case !idForm.MatchString(*id):
		return config{}, errors.New("--id ID is required (iroost open starts the panel)")
	case c.self == "":
		return config{}, errors.New("IROOST_SELF must name bin/iroost (iroost open starts the panel)")
	case c.home == "":
		return config{}, errors.New("HOME is not set")
	}
	lines, err := strconv.Atoi(getenv("IROOST_WHEEL_LINES"))
	if err != nil || lines < 1 {
		lines = 1
	}
	c.options = panel.Options{ID: *id, Motion: getenv("IROOST_MOTION") != "off", PRs: getenv("IROOST_PRS") != "0",
		MenuLeft: getenv("IROOST_MENU_BUTTON") == "left", WheelLines: lines}
	return c, nil
}

// run is main without the process: the exit code, and what went wrong on stderr.
func run(args []string, getenv func(string) string, stderr io.Writer, start func(config) error) int {
	c, err := settings(args, getenv)
	if err != nil {
		fmt.Fprintln(stderr, "iroost-panel:", err)
		return 2
	}
	if err := start(c); err != nil {
		fmt.Fprintln(stderr, "iroost-panel:", err)
		return 1
	}
	return 0
}

// start runs the panel on this terminal until it is closed.
func start(c config) error {
	world := legacy.New(c.paths, c.home, c.options.ID, c.self)
	_, err := tea.NewProgram(panel.New(world, c.options)).Run()
	return err
}

func main() { os.Exit(run(os.Args[1:], os.Getenv, os.Stderr, start)) }
