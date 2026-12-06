// Package panel is the sidebar's Bubble Tea model: what it knows, how keys, clicks, the wheel and timers change
// it, and which work it starts. It draws through package render and reaches everything else (machines, files, the
// viewer, the zsh verbs not ported yet) through World, so the whole of it runs in a test without a terminal.
package panel

import (
	"context"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/viewer"
)

// Loaded is what the files say when a refresh starts.
type Loaded struct {
	Names    []string // the profiles, in the sidebar's order
	Profiles map[string]profile.Profile
	Layout   profile.Layout
	Locked   bool   // the keyboard shortcuts are locked
	Web      bool   // the panel is published to a browser
	Target   string // the session in the viewer
}

// World is everything outside the model. Its methods may block (a machine, a file, GitHub): the model only calls
// them from commands, which Bubble Tea runs off the event loop, except where noted.
type World interface {
	Now() time.Time // called from Update: must not block
	Load() Loaded
	// Seed returns a profile's rows from the last run, and whether its machine was down then.
	Seed(name string) (raw string, down, ok bool)
	Scan(ctx context.Context, p profile.Profile) (raw string, err error)
	// Keep records a scan's answer where the zsh verbs read it.
	Keep(name, raw string, failed bool)
	// Listed records the rows the panel lists, for the zsh verbs that pick "the first session left".
	Listed(keys []string)
	CachedPullRequests() *prs.List
	// PullRequests returns the list, asking GitHub when it is due; expire asks now.
	PullRequests(ctx context.Context, expire bool) *prs.List
	Track(rows []collect.Rows, current string, snap time.Time, seeded bool) ([]alert.Alert, bool)
	Unread(rows []collect.Rows) map[string]alert.Kind
	Notify(alerts []alert.Alert)
	Select(pick viewer.Pick)
	Target() string
	Follow() string    // the session the viewer moved to by itself, once
	LastShown() string // a reconnecting browser: the session it showed
	Locked() bool
	SaveLayout(l profile.Layout)
	Quiet(args ...string)          // run a bin/iroost verb that needs no terminal
	Verb(args ...string) *exec.Cmd // a bin/iroost verb that takes the terminal; called from Update: must not block
	// ScrollOut hands the sections' scroll positions to a verb's menu and ScrollIn takes them back; called from
	// Update around a verb.
	ScrollOut(sess, pr int)
	ScrollIn() (sess, pr int, ok bool)
}

// Options are the panel's settings.
type Options struct {
	ID         string // the panel's ID: the zsh verbs and the viewer's files are named after it
	Motion     bool   // the status glyphs move
	PRs        bool   // list pull requests
	MenuLeft   bool   // the left button opens a row's menu (IROOST_MENU_BUTTON=left)
	WheelLines int    // lines per wheel event
	// After delivers msg after d, and Exec hands the terminal to a command. They default to Bubble Tea's own; a test
	// replaces them.
	After func(d time.Duration, msg tea.Msg) tea.Cmd
	Exec  func(c *exec.Cmd, done func(error) tea.Msg) tea.Cmd
}

func (o Options) withDefaults() Options {
	if o.After == nil {
		o.After = func(d time.Duration, msg tea.Msg) tea.Cmd { return tea.Tick(d, func(time.Time) tea.Msg { return msg }) }
	}
	if o.Exec == nil {
		o.Exec = func(c *exec.Cmd, done func(error) tea.Msg) tea.Cmd { return tea.ExecProcess(c, done) }
	}
	if o.WheelLines < 1 {
		o.WheelLines = 1
	}
	return o
}
