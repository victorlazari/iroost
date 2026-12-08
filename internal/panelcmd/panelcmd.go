// Package panelcmd runs the sidebar: the sessions of every profile, the pull requests, the footer, and every menu
// and prompt, drawn by one process that owns its terminal. `iroost _panel ID` runs it; `iroost list` and `iroost prs`
// print the same list. It needs the panel's ID, which `iroost open` makes, and the path of iroost itself
// (IROOST_SELF), whose verbs it runs for what has no screen (the viewer, tmux, ssh, Ghostty, notifications).
package panelcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"runtime"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/victorlazari/iroost/internal/legacy"
	"github.com/victorlazari/iroost/internal/panel"
	"github.com/victorlazari/iroost/internal/profile"
)

type config struct {
	options panel.Options
	paths   profile.Paths
	home    string
	self    string             // iroost itself
	list    *panel.ListOptions // print the list (iroost list, iroost prs) in place of running the panel
	prsOnly bool
}

// A panel's ID names files in the state folder: digits from `iroost open`, never a path.
var idForm = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// settings reads the arguments and the IROOST_* variables.
func settings(args []string, getenv func(string) string) (config, error) {
	fs := flag.NewFlagSet("iroost", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	id := fs.String("id", "", "the panel's ID")
	list := fs.Bool("list", false, "print the sessions and the pull requests, and exit")
	prsOnly := fs.Bool("prs", false, "print the pull requests, asked for now, and exit")
	width := fs.Int("width", 56, "the columns --list and --prs print for")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	c := config{home: getenv("HOME"), self: getenv("IROOST_SELF"), paths: profile.PathsFromEnv(getenv), prsOnly: *prsOnly}
	prs := getenv("IROOST_PRS") != "0"
	if *list || *prsOnly {
		c.list = &panel.ListOptions{Width: *width, PRs: prs, Fresh: *prsOnly}
	}
	switch {
	case c.home == "":
		return config{}, errors.New("HOME is not set")
	case c.list != nil:
		return c, nil
	case !idForm.MatchString(*id):
		return config{}, errors.New("--id ID is required (iroost open starts the panel)")
	case c.self == "":
		return config{}, errors.New("IROOST_SELF must name iroost (iroost open starts the panel)")
	}
	lines, _ := strconv.Atoi(getenv("IROOST_WHEEL_LINES")) // not a number: 0
	c.options = panel.Options{ID: *id, Motion: getenv("IROOST_MOTION") != "off", Pointer: getenv("IROOST_POINTER") == "on", PRs: prs,
		MenuLeft: getenv("IROOST_MENU_BUTTON") == "left", WheelLines: max(lines, 1),
		Music: music(runtime.GOOS, getenv("IROOST_SPOTIFY"))}
	return c, nil
}

// run is main without the process: the exit code, and what went wrong on stderr.
func run(args []string, getenv func(string) string, stderr io.Writer, start func(config) error) int {
	c, err := settings(args, getenv)
	if err != nil {
		fmt.Fprintln(stderr, "iroost:", err)
		return 2
	}
	if err := start(c); err != nil {
		fmt.Fprintln(stderr, "iroost:", err)
		return 1
	}
	return 0
}

// start runs the panel on this terminal until it is closed, or prints the list.
func start(c config) error {
	world := legacy.New(c.paths, c.home, c.options.ID, c.self)
	if c.list != nil {
		return printList(os.Stdout, world, c)
	}
	_, err := tea.NewProgram(panel.New(world, c.options), programOptions(world.Pictures())...).Run()
	return err
}

// music: the now-playing block asks Spotify through AppleScript, so only a Mac has it.
func music(goos, setting string) bool { return goos == "darwin" && setting != "off" }

func printList(out io.Writer, world panel.World, c config) error {
	_, err := io.WriteString(out, panel.List(context.Background(), world, *c.list).Print(c.prsOnly))
	return err
}

// programOptions: a picture's cells name it by their foreground color, and on a terminal taken for a 256-color one
// the color would be rounded to another picture's. A terminal that draws pictures has every color.
func programOptions(pictures bool) []tea.ProgramOption {
	if !pictures {
		return nil
	}
	return []tea.ProgramOption{tea.WithColorProfile(colorprofile.TrueColor)}
}

// Main runs the panel (--id ID) or prints the list (--list, --prs; --width N) and returns the exit code.
func Main(args []string, getenv func(string) string, stderr io.Writer) int {
	return run(args, getenv, stderr, start)
}
