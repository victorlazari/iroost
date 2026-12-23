package panel

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/viewer"
	"github.com/victorlazari/iroost/scripts"
)

func rec(f ...string) string { return strings.Join(f, "\x1f") + "\n" }

// session is one scan record: name, state and a folder under /r.
func session(name, state string) string {
	return rec(name, state, "0", "60", "", "opus", "/r/"+name, "task of "+name, "main", "0", "", "")
}

// fakeWorld stands in for everything outside the model: machines, files, the viewer, bin/iroost.
type fakeWorld struct {
	mu      sync.Mutex
	t       *testing.T
	now     time.Time
	names   []string
	layout  profile.Layout
	seeds   map[string]string // rows from the last run
	down    map[string]bool
	raw     map[string]string // what each machine answers
	fail    map[string]bool   // machines that do not answer
	prs     *prs.List
	target  string
	follow  string
	last    string
	locked  bool
	web     bool
	tracker alert.Tracker

	raise, raiseViewer bool // a clicked notification asks the panel forward

	comparisons []trackCall

	on         string // the session the viewer is on (ID.target.on)
	slowSwitch bool   // a pick does not get the viewer there until the test says so (w.on)

	scans      []string
	selects    []viewer.Pick
	quiet      []string
	execs      []string
	notified   []alert.Alert
	saved      []profile.Layout
	listed     [][]string
	prAsks     []bool
	kept       []string
	keptFailed []bool
	notifies   int

	// What the menus did outside the panel.
	mode       string
	browser    bool
	runs       []string          // PROFILE SCRIPT ARGS...
	runOut     map[string]string // what a script prints, by its name
	runFail    map[string]bool
	starts     []Start
	startLog   string
	startErr   error
	ended      []string
	renamed    [][2]string
	cleared    []string
	removed    []string
	outputs    []string
	outputOut  string
	iroosts    []string
	iroostOut  string
	browsed    []string
	copied     []string
	noCopy     bool
	locks      []bool
	theme      Theme
	themes     []string
	colors     Colors
	colorSets  []string
	clickFocus Toggle
	clickSets  []string
	remote     Remote

	// The Pokémon theme and Spotify.
	pets      Pets
	mascots   *mascots.Store    // the mascot files, in a temporary folder; nil: no pack mascots
	theme_    string            // the active mascot theme
	prStates  map[string]string // what GitHub says of a pull request that left the open list, by URL
	prAsked   []string          // the pull requests asked about
	petAsks   []bool            // each Pets call: was it a refresh's
	chosen    []string
	sprites   map[int][]string
	music     *render.Music
	musicAsks int
	played    []string
}

var scriptNames = map[string]string{scripts.Exp + scripts.Repos: "repos", scripts.Rename: "rename", scripts.Interrupt: "interrupt",
	scripts.Origin: "origin", scripts.PaneTheme: "panetheme"}

func (w *fakeWorld) Mode() string  { return w.mode }
func (w *fakeWorld) Browser() bool { return w.browser }

func (w *fakeWorld) Run(_ context.Context, p profile.Profile, script string, args ...string) (string, error) {
	name := scriptNames[script]
	w.runs = append(w.runs, strings.Join(append([]string{p.Name, name}, args...), " "))
	if w.runFail[name] {
		return "", errors.New("failed")
	}
	return w.runOut[name], nil
}

func (w *fakeWorld) Start(_ context.Context, s Start) (string, string, error) {
	w.starts = append(w.starts, s)
	if w.startErr != nil {
		return "", w.startLog, w.startErr
	}
	w.raw[s.Profile.Name] += session(s.Name, "work")
	return s.Profile.Name + "/" + s.Name, "", nil
}

func (w *fakeWorld) End(_ context.Context, p profile.Profile, session string) {
	w.ended = append(w.ended, p.Name+"/"+session)
}
func (w *fakeWorld) Renamed(old, new string)   { w.renamed = append(w.renamed, [2]string{old, new}) }
func (w *fakeWorld) Clear(key string)          { w.cleared = append(w.cleared, key); w.target = "" }
func (w *fakeWorld) RemoveProfile(name string) { w.removed = append(w.removed, name) }
func (w *fakeWorld) Output(_ context.Context, name string, args ...string) string {
	w.outputs = append(w.outputs, strings.Join(append([]string{name}, args...), " "))
	return w.outputOut
}
func (w *fakeWorld) Iroost(_ context.Context, args ...string) string {
	w.iroosts = append(w.iroosts, strings.Join(args, " "))
	return w.iroostOut
}
func (w *fakeWorld) Edit(name string) *exec.Cmd {
	return exec.Command("iroost", "profile", "edit", name)
}
func (w *fakeWorld) Browse(url string) { w.browsed = append(w.browsed, url) }
func (w *fakeWorld) Copy(text string) bool {
	if w.noCopy {
		return false
	}
	w.copied = append(w.copied, text)
	return true
}
func (w *fakeWorld) SetLocked(l bool)   { w.locks = append(w.locks, l); w.locked = l }
func (w *fakeWorld) Theme() Theme       { return w.theme }
func (w *fakeWorld) SetTheme(m string)  { w.themes = append(w.themes, m); w.theme.Mode = m }
func (w *fakeWorld) Remote() Remote     { return w.remote }
func (w *fakeWorld) Colors() Colors     { return w.colors }
func (w *fakeWorld) ClickFocus() Toggle { return w.clickFocus }

// SetClickFocus keeps the choice; the shell's IROOST_CLICK_FOCUS still wins, as the bridge's does.
func (w *fakeWorld) SetClickFocus(on bool) {
	w.clickSets = append(w.clickSets, map[bool]string{true: "true", false: "false"}[on])
	if w.clickFocus.Forced == "" {
		w.clickFocus.On = on
	}
}

// SetColors keeps the choice; the shell's IROOST_COLORS still wins, as the bridge's does.
func (w *fakeWorld) SetColors(name string) {
	w.colorSets = append(w.colorSets, name)
	if w.colors.Forced == "" {
		w.colors.Name = name
	}
}

// Pets is what the bridge does with the mascot files: every session gets its pack's character (or keeps its
// Pokémon), and its counts. The files are real, in a temporary folder.
func (w *fakeWorld) Pets(rows []collect.Rows, _ map[string]alert.Kind, fresh bool) Pets {
	w.petAsks = append(w.petAsks, fresh)
	p := w.pets
	if w.mascots == nil {
		return p
	}
	p.Mascots, p.Stats, p.Of = map[string]mascots.Seat{}, map[string]mascots.Stats{}, map[string]int{}
	for _, r := range rows {
		for _, s := range r.Sessions {
			key := r.Profile + "/" + s.Name
			if seat, ok := w.mascots.Seat(mascots.Default(), w.theme_, r.Profile, s.Name); ok {
				p.Mascots[key] = seat
			} else if n, ok := w.pets.Of[key]; ok {
				p.Of[key] = n
			}
			p.Stats[key] = w.mascots.StatsOf(r.Profile, s.Name)
		}
	}
	return p
}
func (w *fakeWorld) MascotPacks() *mascots.Registry { return mascots.Default() }

// Count and Watch are the bridge's: the same mascot files, GitHub's answer from prStates.
func (w *fakeWorld) Count(events []mascots.Event) []mascots.Event {
	if w.mascots == nil {
		return nil
	}
	return w.mascots.CountTasks(events)
}
func (w *fakeWorld) Watch(l *prs.List, rows []collect.Rows) []mascots.Event {
	if l == nil || w.mascots == nil {
		return nil
	}
	var open []mascots.PR
	for _, p := range l.PRs {
		open = append(open, mascots.PR{URL: p.URL, Repo: p.RepoName(), Branch: p.Branch, Checks: p.Checks})
	}
	return w.mascots.WatchPRs(open, mascots.Refs(rows), func(url string) string {
		w.prAsked = append(w.prAsked, url)
		return w.prStates[url]
	})
}
func (w *fakeWorld) Pet(profile, session string) mascots.Stats {
	return w.mascots.RecordPet(profile, session)
}
func (w *fakeWorld) SetMascot(profile, session, theme string, id int) {
	w.chosen = append(w.chosen, fmt.Sprintf("%s/%s=%s:%d", profile, session, theme, id))
	if w.mascots != nil {
		w.mascots.Set(profile, session, theme, id)
	}
}
func (w *fakeWorld) SetPokemon(profile, session string, n int) {
	w.chosen = append(w.chosen, fmt.Sprintf("%s/%s=%d", profile, session, n))
	if w.pets.Of == nil {
		w.pets.Of = map[string]int{}
	}
	w.pets.Of[profile+"/"+session] = n
	if w.mascots != nil {
		w.mascots.Set(profile, session, "pokemon", n)
	}
}
func (w *fakeWorld) Sprites() map[int][]string { return w.sprites }
func (w *fakeWorld) Music(context.Context) *render.Music {
	w.musicAsks++
	if w.music == nil {
		return nil
	}
	mu := *w.music
	return &mu
}
func (w *fakeWorld) Play(_ context.Context, action string, secs int) {
	w.played = append(w.played, fmt.Sprintf("%s %d", action, secs))
}

func newWorld(t *testing.T) *fakeWorld {
	w := &fakeWorld{t: t, now: time.Unix(4_000_000, 0), names: []string{"fx"}, layout: profile.Layout{PRGap: 3, PRMax: 10},
		seeds: map[string]string{}, down: map[string]bool{}, raw: map[string]string{}, fail: map[string]bool{},
		mode: "tmux", theme: Theme{Mode: "off"}, clickFocus: Toggle{On: true}, runOut: map[string]string{}, runFail: map[string]bool{}}
	w.tracker = alert.Tracker{Store: alert.Store{Dir: t.TempDir()}, Now: func() time.Time { return w.now }}
	return w
}

func (w *fakeWorld) Now() time.Time { return w.now }

func (w *fakeWorld) Load() Loaded {
	l := Loaded{Names: append([]string(nil), w.names...), Profiles: map[string]profile.Profile{}, Layout: w.layout,
		Locked: w.locked, Web: w.web, Target: w.target}
	for _, n := range w.names {
		kind := profile.Local
		if strings.HasPrefix(n, "srv") {
			kind = profile.SSH
		}
		l.Profiles[n] = profile.Profile{Name: n, Type: kind}
	}
	return l
}

func (w *fakeWorld) Seed(name string) (string, bool, bool) {
	raw, ok := w.seeds[name]
	return raw, w.down[name], ok
}

func (w *fakeWorld) Scan(_ context.Context, p profile.Profile) (string, error) {
	w.mu.Lock() // a listing scans its machines at once
	defer w.mu.Unlock()
	w.scans = append(w.scans, p.Name)
	if w.fail[p.Name] {
		return "", errors.New("no answer")
	}
	return w.raw[p.Name], nil
}

func (w *fakeWorld) Keep(name, raw string, failed bool) {
	w.kept = append(w.kept, name)
	w.keptFailed = append(w.keptFailed, failed)
	if !failed {
		w.seeds[name] = raw
	}
	w.down[name] = failed
}

func (w *fakeWorld) Listed(keys []string)                          { w.listed = append(w.listed, keys) }
func (w *fakeWorld) CachedPullRequests() *prs.List                 { return w.prs }
func (w *fakeWorld) Target() string                                { return w.target }
func (w *fakeWorld) On() string                                    { return w.on }
func (w *fakeWorld) LastShown() string                             { return w.last }
func (w *fakeWorld) Locked() bool                                  { return w.locked }
func (w *fakeWorld) SaveLayout(l profile.Layout)                   { w.saved = append(w.saved, l); w.layout = l }
func (w *fakeWorld) Quiet(args ...string)                          { w.quiet = append(w.quiet, strings.Join(args, " ")) }
func (w *fakeWorld) Unread(r []collect.Rows) map[string]alert.Kind { return w.tracker.Store.Unread(r) }

func (w *fakeWorld) PullRequests(_ context.Context, expire bool) *prs.List {
	w.prAsks = append(w.prAsks, expire)
	return w.prs
}

// trackCall is one call of Track.
type trackCall struct {
	machines string // the profiles it was given, joined by a space
	snap     time.Time
	seeded   bool
}

func (w *fakeWorld) Track(rows []collect.Rows, current string, snap time.Time, seeded bool) ([]alert.Alert, bool) {
	var names []string
	for _, r := range rows {
		names = append(names, r.Profile)
	}
	w.comparisons = append(w.comparisons, trackCall{strings.Join(names, " "), snap, seeded})
	return w.tracker.Track(rows, current, snap, seeded)
}

func (w *fakeWorld) Select(p viewer.Pick) {
	w.selects = append(w.selects, p)
	w.target = p.Key
	if !w.slowSwitch {
		w.on = p.Key
	}
	prof, name, _ := viewer.SplitKey(p.Key)
	w.tracker.Store.Read(prof, name)
}

func (w *fakeWorld) Follow() string {
	f := w.follow
	w.follow = ""
	return f
}

func (w *fakeWorld) Raise() (bool, bool) {
	viewer, ok := w.raiseViewer, w.raise
	w.raise, w.raiseViewer = false, false
	return viewer, ok
}

type timer struct {
	d   time.Duration
	msg tea.Msg
}

// harness drives a model the way Bubble Tea would, but in the test's own goroutine and without waiting: commands
// run at once, and timers wait in a list until the test fires them.
type harness struct {
	t      *testing.T
	w      *fakeWorld
	m      tea.Model
	timers []timer
	quit   bool
	clears int      // tea.ClearScreen commands: a full redraw
	raw    []string // tea.Raw commands: escape sequences written past the renderer
	osc52  []string // tea.SetClipboard commands: copies through the terminal
	bgAsks int      // tea.RequestBackgroundColor commands

	hold map[string]bool    // machines whose answers are kept back: slow ones, with no waiting
	held map[string]scanMsg // their answers, until release
}

func start(t *testing.T, w *fakeWorld, opt func(*Options)) *harness {
	return begin(&harness{t: t, w: w}, opt)
}

// startHeld is start with a machine that has not answered yet.
func startHeld(t *testing.T, w *fakeWorld, name string) *harness {
	return begin(&harness{t: t, w: w, hold: map[string]bool{name: true}}, nil)
}

func begin(h *harness, opt func(*Options)) *harness {
	t, w := h.t, h.w
	t.Helper()
	o := Options{ID: "7", Motion: true, PRs: true, WheelLines: 1}
	// A timer is armed when its command runs, as Bubble Tea would: a command the model drops arms nothing.
	o.After = func(d time.Duration, msg tea.Msg) tea.Cmd {
		return func() tea.Msg { h.timers = append(h.timers, timer{d, msg}); return nil }
	}
	o.Exec = func(c *exec.Cmd, done func(error) tea.Msg) tea.Cmd {
		w.execs = append(w.execs, strings.Join(c.Args[1:], " "))
		return func() tea.Msg { return done(nil) }
	}
	if opt != nil {
		opt(&o)
	}
	h.m = New(w, o)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 24})
	h.run(h.m.Init())
	return h
}

func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	var cmd tea.Cmd
	h.m, cmd = h.m.Update(msg)
	h.run(cmd)
}

func (h *harness) run(cmd tea.Cmd) {
	h.t.Helper()
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			h.run(c)
		}
	case tea.QuitMsg:
		h.quit = true
	case tea.RawMsg:
		h.raw = append(h.raw, fmt.Sprint(msg.Msg))
	case scanMsg:
		if h.hold[msg.name] {
			if h.held == nil {
				h.held = map[string]scanMsg{}
			}
			if _, twice := h.held[msg.name]; twice {
				h.t.Fatalf("%s was asked while it had not answered", msg.name)
			}
			h.held[msg.name] = msg
			return
		}
		h.send(msg)
	default:
		h.other(msg)
	}
}

// release delivers the answer a held machine gave.
func (h *harness) release(name string) {
	h.t.Helper()
	msg, ok := h.held[name]
	if !ok {
		h.t.Fatalf("%s was not asked", name)
	}
	delete(h.held, name)
	h.send(msg)
}

// other is a message of a type Bubble Tea does not export, or one of the model's own.
func (h *harness) other(msg tea.Msg) {
	h.t.Helper()
	v := reflect.ValueOf(msg)
	switch {
	case msg == tea.ClearScreen():
		h.clears++
	case v.Type().String() == "tea.backgroundColorMsg":
		h.bgAsks++
	case v.Type().String() == "tea.setClipboardMsg":
		h.osc52 = append(h.osc52, v.String())
	case v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeOf(tea.Cmd(nil)): // tea.Sequence: in order
		for i := 0; i < v.Len(); i++ {
			h.run(v.Index(i).Interface().(tea.Cmd))
		}
	default:
		h.send(msg)
	}
}

// title is the open overlay's first line (a menu's title, a prompt's text, a question), or "".
func (h *harness) title() string {
	ov := h.m.(Model).ov
	switch {
	case ov == nil:
		return ""
	case ov.Input:
		return ov.Prompt
	case len(ov.Title) > 0 && ov.kind == menuKind:
		return strings.TrimSpace(ov.Title[0])
	}
	return strings.Join(ov.Body, "\n")
}

// choices are the open overlay's choices, as IDs.
func (h *harness) choices() []string {
	var ids []string
	if ov := h.m.(Model).ov; ov != nil {
		for _, c := range ov.Choices {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// choose takes a choice of the open menu by its ID, as a click on its line does.
func (h *harness) choose(id string) {
	h.t.Helper()
	m := h.m.(Model)
	if m.ov == nil {
		h.t.Fatalf("no menu is open to choose %q from", id)
	}
	f := m.ov.Frame(m.width, m.height)
	for y := 0; y < m.height; y++ {
		if i, ok := f.ChoiceAt(y); ok && m.ov.Choices[i].ID == id {
			h.send(tea.MouseClickMsg{X: 4, Y: y, Button: tea.MouseLeft})
			return
		}
	}
	h.t.Fatalf("%q is not on the menu's screen: %v", id, h.choices())
}

// typed types text into the open prompt.
func (h *harness) typed(text string) {
	h.t.Helper()
	for _, r := range text {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// fire delivers the waiting timers whose message has the same type as like, and returns how many there were.
func (h *harness) fire(like tea.Msg) int {
	h.t.Helper()
	var due, rest []timer
	for _, tm := range h.timers {
		if reflect.TypeOf(tm.msg) == reflect.TypeOf(like) {
			due = append(due, tm)
		} else {
			rest = append(rest, tm)
		}
	}
	h.timers = rest
	for _, tm := range due {
		h.send(tm.msg)
	}
	return len(due)
}

func (h *harness) waiting(like tea.Msg) int {
	n := 0
	for _, tm := range h.timers {
		if reflect.TypeOf(tm.msg) == reflect.TypeOf(like) {
			n++
		}
	}
	return n
}

// finishRefresh lets a refresh's spinner run out.
func (h *harness) settle() {
	for i := 0; i < 20 && h.fire(spinMsg{}) > 0; i++ {
	}
	h.fire(settleMsg{})
}

func (h *harness) lines() []string {
	return strings.Split(ansi.Strip(h.m.View().Content), "\n")
}

func (h *harness) screen() string { return strings.Join(h.lines(), "\n") }

// highlighted is the first line of the row holding the highlight, without the pointer.
func (h *harness) highlighted() string {
	for _, l := range h.lines() {
		if strings.HasPrefix(l, "▌") {
			return strings.TrimSpace(strings.TrimPrefix(l, "▌"))
		}
	}
	return ""
}

// lineOf is the screen line that contains text.
func (h *harness) lineOf(text string) int {
	h.t.Helper()
	for y, l := range h.lines() {
		if strings.Contains(l, text) {
			return y
		}
	}
	h.t.Fatalf("%q is not on screen:\n%s", text, h.screen())
	return -1
}

func (h *harness) key(s string) {
	h.t.Helper()
	k, ok := keys[s]
	if !ok {
		r := []rune(s)
		if len(r) != 1 {
			h.t.Fatalf("unknown key %q", s)
		}
		k = tea.KeyPressMsg{Code: r[0], Text: s}
	}
	h.send(k)
}

var keys = map[string]tea.KeyPressMsg{
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
	"alt+up": {Code: tea.KeyUp, Mod: tea.ModAlt}, "alt+down": {Code: tea.KeyDown, Mod: tea.ModAlt},
	"shift+up": {Code: tea.KeyUp, Mod: tea.ModShift}, "shift+down": {Code: tea.KeyDown, Mod: tea.ModShift},
	"alt+s": {Code: 's', Mod: tea.ModAlt}, "alt+p": {Code: 'p', Mod: tea.ModAlt}, "ctrl+c": {Code: 'c', Mod: tea.ModCtrl}, "ctrl+l": {Code: 'l', Mod: tea.ModCtrl},
	"pgdown": {Code: tea.KeyPgDown}, "pgup": {Code: tea.KeyPgUp}, "home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd},
	"backspace": {Code: tea.KeyBackspace}, "tab": {Code: tea.KeyTab}, "ctrl+u": {Code: 'u', Mod: tea.ModCtrl}, "space": {Code: tea.KeySpace, Text: " "},
}

func (h *harness) click(text string, button tea.MouseButton) {
	h.t.Helper()
	h.send(tea.MouseClickMsg{X: 8, Y: h.lineOf(text), Button: button})
}

func (w *fakeWorld) Notify(a []alert.Alert) {
	w.notifies++
	w.notified = append(w.notified, a...)
}

// delays lists how long the waiting timers of like's type wait.
func (h *harness) delays(like tea.Msg) []time.Duration {
	var out []time.Duration
	for _, tm := range h.timers {
		if reflect.TypeOf(tm.msg) == reflect.TypeOf(like) {
			out = append(out, tm.d)
		}
	}
	return out
}
