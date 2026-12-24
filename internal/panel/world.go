// Package panel is the sidebar's Bubble Tea model: what it knows, how keys, clicks, the wheel and timers change
// it, and which work it starts. Its menus, prompts and questions are overlays: they are drawn in the panel's own
// window by the same View, so nothing else ever takes the terminal. It draws through package render and reaches
// everything else (machines, files, the viewer, GitHub, the clipboard) through World, so the whole of it runs in a
// test without a terminal.
package panel

import (
	"context"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/render"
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
	// On is the session the viewer is on, or attaching; empty when that is not known.
	On() string
	Target() string
	Follow() string    // the session the viewer moved to by itself, once
	LastShown() string // a reconnecting browser: the session it showed
	// Raise reports that a click on a notification asked this panel to come forward, once; viewer: with the keyboard
	// in the viewer.
	Raise() (viewer, ok bool)
	Locked() bool
	SaveLayout(l profile.Layout)
	Quiet(args ...string) // run a bin/iroost verb that draws nothing (_focus, _tab, _full)
	Hands
}

// Hands is what a menu's action does outside the panel. Like World's, its methods may block and are called from
// commands, except Mode, Browser, Theme, Colors, ClickFocus and Edit, which only read what the panel was started with.
type Hands interface {
	Mode() string  // how the panel and the viewer are laid out: ghostty or tmux
	Browser() bool // this panel is a browser's (iroost remote)
	// Run runs a POSIX sh script on a profile's machine and returns what it printed.
	Run(ctx context.Context, p profile.Profile, script string, args ...string) (string, error)
	// Start starts a session and waits until tmux has it. key is the session's row; log is what went wrong.
	Start(ctx context.Context, s Start) (key, log string, err error)
	// End ends a session: its row goes from the last rows at once, then its machine is told.
	End(ctx context.Context, p profile.Profile, session string)
	// Renamed moves the viewer's files from a session's old key to its new one.
	Renamed(old, new string)
	// Clear leaves the viewer on no session (its profile is being removed).
	Clear(key string)
	RemoveProfile(name string)
	// Output runs a program (gh) and returns everything it printed; Iroost does the same for a bin/iroost command.
	Output(ctx context.Context, name string, args ...string) string
	Iroost(ctx context.Context, args ...string) string
	// Edit is `iroost profile edit NAME`, which asks its own questions: the one command that borrows the terminal.
	Edit(name string) *exec.Cmd
	Browse(url string)
	// Copy puts text on this computer's clipboard; false when only the terminal can (OSC 52).
	Copy(text string) bool
	SetLocked(locked bool)
	Theme() Theme
	SetTheme(mode string)
	// Colors is the color theme; SetColors keeps the menu's choice.
	Colors() Colors
	SetColors(name string)
	// ClickFocus is whether a click on a session moves the keyboard to its terminal; SetClickFocus keeps the menu's
	// choice.
	ClickFocus() Toggle
	SetClickFocus(on bool)
	Remote() Remote
	// Pets gives every session of rows its Pokémon. fresh: the rows are a refresh's, so the browser strip's file is
	// written and missing art is cut.
	Pets(rows []collect.Rows, unread map[string]alert.Kind, fresh bool) Pets
	SetPokemon(profile, session string, n int)
	// MascotPacks are the mascot packs: the built-in ones and the person's own. SetMascot gives a session the
	// character id of a pack.
	MascotPacks() *mascots.Registry
	SetMascot(profile, session, theme string, id int)
	// Pet counts a pet on a session's mascot and returns its counts.
	Pet(profile, session string) mascots.Stats
	// Count counts finished tasks, once each however many times or panels saw them end, and returns the ones that were
	// new. Watch compares the open pull requests with the ones last seen and returns what happened to the sessions
	// working on them: a merge, a check that started to fail.
	Count(events []mascots.Event) []mascots.Event
	Watch(l *prs.List, rows []collect.Rows) []mascots.Event
	// Sprites are the half-block sprites cut so far, by number: the picker's previews.
	Sprites() map[int][]string
	// Music is what Spotify plays, nil when nothing; Play is a button of its block: prev, playpause, next, or seek
	// to a second of the track.
	Music(ctx context.Context) *render.Music
	Play(ctx context.Context, action string, secs int)
}

// Pets is the Pokémon theme as the files, the tools and the terminal allow it.
type Pets struct {
	Mascots    map[string]mascots.Seat  // the sessions whose mascot is a pack's, by key; the rest have a Pokémon in Of
	Stats      map[string]mascots.Stats // each session's pets and finished tasks
	Mode       string                   // off, text or sprite
	SleepAfter int                      // seconds idle before a Pokémon sleeps
	Of         map[string]int           // each session's Pokémon, by its key
	Blocks     map[int]Sprite           // their sprites in half blocks, by number
	// Pictures are their sprites as PNGs by image id (the number, plus 200 asleep), when the terminal draws
	// pictures (Kitty graphics); nil when it does not.
	Pictures map[int][]byte
}

// Sprite is a Pokémon's art for a card: three lines each, nil when not cut.
type Sprite struct{ Awake, Asleep []string }

// Start is a session to start.
type Start struct {
	Profile profile.Profile
	Model   string // opus, sonnet, agy, opencode or term
	Name    string // taken as it is when free, else NAME-2, NAME-3...
	Prompt  string // the agent's first message
	Dir     string // the folder to start in; empty: the profile's rule
}

// Theme is the Pokémon theme.
type Theme struct {
	Mode   string // sprite, text or off
	Forced string // IROOST_POKEMON, when the shell sets it: it wins over the menu
}

// Remote is the panel in a browser (iroost remote), as its session file tells it.
type Remote struct {
	On       bool
	URL      string
	Password string
	Expires  time.Time
	Browsers int
	Allow    string // the logins allowed in last time
}

// Options are the panel's settings.
type Options struct {
	ID         string // the panel's ID: the zsh verbs and the viewer's files are named after it
	Motion     bool   // the status glyphs and the mascots move
	Pointer    bool   // ask the terminal for the pointer's every move: a mascot perks up under it (IROOST_POINTER=on)
	PRs        bool   // list pull requests
	MenuLeft   bool   // the left button opens a row's menu (IROOST_MENU_BUTTON=left)
	Music      bool   // ask Spotify what plays (a Mac, and IROOST_SPOTIFY is not off)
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
	o.WheelLines = max(o.WheelLines, 1)
	return o
}
