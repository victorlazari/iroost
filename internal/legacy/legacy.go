// Package legacy is the bridge between the Go panel and the zsh tool: the panel's World, made of the files in the
// state folder that both read and write, and of the bin/iroost commands the panel still runs. None of them draws:
// the viewer pane and the keyboard (_respawn, _focus, _tab, _full), alerts (_notify), a Pokémon's art (_art) and the
// commands a person can type too (start, profile, remote). Phase 3 ports those; when the zsh tool is gone, so is
// this package.
package legacy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/panel"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/spotify"
	"github.com/victorlazari/iroost/internal/tmuxctl"
	"github.com/victorlazari/iroost/internal/viewer"
)

// Bridge is a panel's World over the zsh tool's files and verbs.
type Bridge struct {
	Paths profile.Paths
	Home  string
	ID    string // the panel's ID
	Self  string // bin/iroost

	Runner   collect.Runner
	Fetch    func(ctx context.Context) (prs.List, error)  // ask GitHub
	PRState  func(ctx context.Context, url string) string // what became of a pull request: OPEN, CLOSED, MERGED; "": unknown
	Args     func(pid int) string                         // a process's command line; empty when there is none
	SetView  func(id, key, state string)                  // a browser layout's title
	Browsers func(uuid string) int                        // how many browsers have the remote open
	Getenv   func(string) string
	Has      func(program string) bool // it is on PATH
	// Unstick closes a machine's shared connection when nothing comes back through it (machine.Host.Unstick).
	Unstick func(ctx context.Context, p profile.Profile) bool
	// Processes and Signal are what releasing the viewer needs. It happens in this process: an open panel keeps
	// working when an upgrade removed the folder Self is in.
	Processes func() []viewer.Process
	Signal    func(pid int, sig syscall.Signal) error
	Player    spotify.Player // the zero Player: no Spotify on this computer

	packOnce sync.Once
	packs    *mascots.Registry
	pets     sync.Mutex // one Pets at a time: two would give two new sessions the same Pokémon
	files    viewer.Files
	seen     alert.Store
	prs      prs.Store
}

var _ panel.World = (*Bridge)(nil)

// New is the bridge for panel id on this computer.
func New(paths profile.Paths, home, id, self string) *Bridge {
	return &Bridge{Paths: paths, Home: home, ID: id, Self: self,
		Runner: machine.Host{Home: home}, Fetch: prs.System().Fetch, PRState: prs.System().State, Args: processArgs, SetView: tmuxctl.System().SetView,
		Browsers: tmuxctl.System().Browsers, Getenv: os.Getenv, Has: cli.OnPath, Player: player(runtime.GOOS, os.Getenv("IROOST_SPOTIFY"), paths.State),
		Unstick: machine.Host{Home: home}.Unstick, Processes: viewer.Processes, Signal: syscall.Kill,
		files: viewer.Files{State: paths.State, ID: id}, seen: alert.Store{Dir: paths.State},
		prs: prs.Store{Path: filepath.Join(paths.State, "prs")}}
}

// player is Spotify on a Mac whose shell does not say IROOST_SPOTIFY=off.
func player(goos, setting, state string) spotify.Player {
	if goos != "darwin" || setting == "off" {
		return spotify.Player{}
	}
	return spotify.System(filepath.Join(state, "spotify"))
}

func processArgs(pid int) string {
	out, err := exec.Command("ps", "-ww", "-o", "args=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (b *Bridge) state(name string) string { return filepath.Join(b.Paths.State, name) }
func (b *Bridge) mine(ext string) string   { return b.state(b.ID + "." + ext) }

func read(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// replace writes a file whole: a reader sees the old text or the new, never half.
func replace(path, text string) {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	tmp := fmt.Sprintf("%s.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil || os.Rename(tmp, path) != nil {
		os.Remove(tmp)
	}
}

// Now is the clock.
func (b *Bridge) Now() time.Time { return time.Now() }

// Load reads the profiles, the layout, the keyboard lock and the viewer's target. A profile that does not load is
// left out, as the zsh panel leaves it.
func (b *Bridge) Load() panel.Loaded {
	l := panel.Loaded{Layout: profile.LoadLayout(b.Paths.Layout()), Profiles: map[string]profile.Profile{},
		Locked: b.Locked(), Web: b.web(), Target: b.Target()}
	for _, name := range profile.Names(b.Paths.Profiles, l.Layout) {
		if p, err := b.profile(name); err == nil {
			l.Names, l.Profiles[name] = append(l.Names, name), p
		}
	}
	return l
}

func (b *Bridge) profile(name string) (profile.Profile, error) {
	return profile.Load(b.Paths.Profiles, name, b.Home)
}

// web reports whether the panel is published to a browser: the remote's session file names a gateway, and that
// process is still this session's gateway (`iroost remote serve`, internal/remote).
func (b *Bridge) web() bool { return b.published(settings(read(b.state("remote/session")))) }

// settings reads KEY=value lines.
func settings(text string) map[string]string {
	rs := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			rs[k] = v
		}
	}
	return rs
}

func (b *Bridge) published(rs map[string]string) bool {
	pid, err := strconv.Atoi(rs["gwpid"])
	if err != nil || pid < 1 || rs["uuid"] == "" {
		return false
	}
	args := b.Args(pid)
	return strings.Contains(args, " remote serve ") && strings.Contains(args, " --base /"+rs["uuid"]+"/ ")
}

// Seed returns a profile's rows from the last run (raw-PROFILE), stale when its machine was down (down-PROFILE).
func (b *Bridge) Seed(name string) (raw string, down, ok bool) {
	data, err := os.ReadFile(b.state("raw-" + name))
	if err != nil {
		return "", false, false
	}
	return string(data), exists(b.state("down-" + name)), true
}

// Scan asks a profile's machine for its sessions. A machine that took all its time may be behind a stalled shared
// connection, which is then closed: the next ask makes a new one.
func (b *Bridge) Scan(ctx context.Context, p profile.Profile) (string, error) {
	raw, err := collect.Scan(ctx, b.Runner, p)
	if p.Type == profile.SSH && errors.Is(err, context.DeadlineExceeded) {
		b.Unstick(ctx, p)
	}
	return raw, err
}

// Keep records a scan where the zsh verbs and other panels read it: an answer replaces raw-PROFILE, a failure keeps
// it and marks the machine down.
func (b *Bridge) Keep(name, raw string, failed bool) {
	if failed {
		_ = os.MkdirAll(b.Paths.State, 0o755)
		_ = os.WriteFile(b.state("down-"+name), nil, 0o644)
		return
	}
	replace(b.state("raw-"+name), raw)
	os.Remove(b.state("down-" + name))
}

// Listed writes the listed rows' keys as the fzf panel's list (ID.cache: a header, then KEY<tab>TEXT items, NUL
// between), which the verbs read to pick "the first session left".
func (b *Bridge) Listed(keys []string) {
	var s strings.Builder
	s.WriteByte(0)
	for _, k := range keys {
		s.WriteString(k + "\t\x00")
	}
	replace(b.mine("cache"), s.String())
}

// CachedPullRequests is the list on disk, nil when there is none.
func (b *Bridge) CachedPullRequests() *prs.List {
	if l, ok := b.prs.Load(); ok {
		return &l
	}
	return nil
}

// PullRequests asks GitHub when the list is a minute old (expire: now), and returns the list.
func (b *Bridge) PullRequests(ctx context.Context, expire bool) *prs.List {
	if expire {
		b.prs.Expire()
	}
	if now := b.Now(); b.prs.Due(now) {
		l, err := b.Fetch(ctx)
		b.prs.Keep(l, err, now)
	}
	return b.CachedPullRequests()
}

// Track compares a refresh with the recorded states.
func (b *Bridge) Track(rows []collect.Rows, current string, snap time.Time, seeded bool) ([]alert.Alert, bool) {
	return alert.Tracker{Store: b.seen, Now: b.Now}.Track(rows, current, snap, seeded)
}

// Unread returns the sessions nobody looked at since they alerted.
func (b *Bridge) Unread(rows []collect.Rows) map[string]alert.Kind { return b.seen.Unread(rows) }

// Notify hands the alerts to `iroost _notify` (the tone, the notification), in a process of its own.
func (b *Bridge) Notify(alerts []alert.Alert) {
	args := []string{"_notify"}
	for _, a := range alerts {
		args = append(args, a.Record())
	}
	c := b.verb(args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // its own session: it outlives a panel that closes
	go func() { _ = c.Run() }()
}

// Select points the viewer at a pick.
func (b *Bridge) Select(pick viewer.Pick) {
	v := viewer.Viewer{Files: b.files, Runner: b.Runner, Load: b.profile,
		Respawn: func() { b.Quiet("_respawn", b.ID) },
		Release: b.release,
		View:    b.view,
		Read:    b.seen.Read,
		Alive:   alive,
		Now:     b.Now}
	v.Select(context.Background(), pick)
}

// release ends what this panel's viewer is running (viewer.Files.Release).
func (b *Bridge) release() { b.files.Release(b.Processes(), b.Signal) }

// alive reports whether a process with that pid runs.
func alive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }

// view keeps a browser layout's pick for a reconnect (the remote's UUID.last) and names it in the layout's title.
func (b *Bridge) view(key string, st collect.State) {
	u := b.files.Remote() // a UUID, or empty: never a path
	if u == "" {
		return
	}
	// After `remote off` the folder is gone, and this write fails: nothing to keep.
	_ = os.WriteFile(b.state("remote/"+u+".last"), []byte(key), 0o644)
	b.SetView(b.ID, key, string(st))
}

// Target is the session in the viewer.
func (b *Bridge) Target() string { return b.files.Target() }

// On is the session the viewer is on.
func (b *Bridge) On() string { return b.files.On() }

// Follow is the session the viewer moved to by itself, once.
func (b *Bridge) Follow() string { return b.files.TakeFollow() }

// Raise is a click on a notification asking this panel to come forward, once.
func (b *Bridge) Raise() (viewer, ok bool) {
	where, ok := b.files.TakeGoto(b.Now())
	return where == "viewer", ok
}

// LastShown is the session a browser's layout showed before it reconnected.
func (b *Bridge) LastShown() string {
	u := b.files.Remote()
	if u == "" {
		return ""
	}
	return read(b.state("remote/" + u + ".last"))
}

// Locked reports whether the keyboard shortcuts are locked.
func (b *Bridge) Locked() bool { return exists(b.state("keylock")) }

// SaveLayout writes the sidebar's layout.
func (b *Bridge) SaveLayout(l profile.Layout) { _ = l.Save(b.Paths.Layout()) }

// verb is a bin/iroost command.
func (b *Bridge) verb(args ...string) *exec.Cmd { return exec.Command(b.Self, args...) }

// Quiet runs a verb that draws nothing, and waits for it.
func (b *Bridge) Quiet(args ...string) { _ = b.verb(args...).Run() }
