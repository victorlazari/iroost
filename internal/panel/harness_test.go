package panel

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/viewer"
)

func rec(f ...string) string { return strings.Join(f, "\x1f") + "\n" }

// session is one scan record: name, state and a folder under /r.
func session(name, state string) string {
	return rec(name, state, "0", "60", "", "opus", "/r/"+name, "task of "+name, "main", "0", "", "")
}

// fakeWorld stands in for everything outside the model: machines, files, the viewer, bin/iroost.
type fakeWorld struct {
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
	scrollOut  [2]int
	scrollBack *[2]int
}

func newWorld(t *testing.T) *fakeWorld {
	w := &fakeWorld{t: t, now: time.Unix(4_000_000, 0), names: []string{"fx"}, layout: profile.Layout{PRGap: 3, PRMax: 10},
		seeds: map[string]string{}, down: map[string]bool{}, raw: map[string]string{}, fail: map[string]bool{}}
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
func (w *fakeWorld) LastShown() string                             { return w.last }
func (w *fakeWorld) Locked() bool                                  { return w.locked }
func (w *fakeWorld) SaveLayout(l profile.Layout)                   { w.saved = append(w.saved, l); w.layout = l }
func (w *fakeWorld) Quiet(args ...string)                          { w.quiet = append(w.quiet, strings.Join(args, " ")) }
func (w *fakeWorld) Verb(args ...string) *exec.Cmd                 { return exec.Command("verb", args...) }
func (w *fakeWorld) ScrollOut(sess, pr int)                        { w.scrollOut = [2]int{sess, pr} }
func (w *fakeWorld) Unread(r []collect.Rows) map[string]alert.Kind { return w.tracker.Store.Unread(r) }

func (w *fakeWorld) PullRequests(_ context.Context, expire bool) *prs.List {
	w.prAsks = append(w.prAsks, expire)
	return w.prs
}

func (w *fakeWorld) Track(rows []collect.Rows, current string, snap time.Time, seeded bool) ([]alert.Alert, bool) {
	return w.tracker.Track(rows, current, snap, seeded)
}

func (w *fakeWorld) Select(p viewer.Pick) {
	w.selects = append(w.selects, p)
	w.target = p.Key
	prof, name, _ := viewer.SplitKey(p.Key)
	w.tracker.Store.Read(prof, name)
}

func (w *fakeWorld) Follow() string {
	f := w.follow
	w.follow = ""
	return f
}

func (w *fakeWorld) ScrollIn() (int, int, bool) {
	if w.scrollBack == nil {
		return 0, 0, false
	}
	return w.scrollBack[0], w.scrollBack[1], true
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
	clears int // tea.ClearScreen commands: a full redraw
}

func start(t *testing.T, w *fakeWorld, opt func(*Options)) *harness {
	h := &harness{t: t, w: w}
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
	default:
		if msg == tea.ClearScreen() { // Bubble Tea's own message, of a type it does not export
			h.clears++
			return
		}
		h.send(msg)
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
