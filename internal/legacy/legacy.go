// Package legacy is phase 1's bridge between the Go panel and the zsh tool: the panel's World, made of the files in
// the state folder that both read and write, and of the bin/iroost verbs the panel still runs (menus, prompts, the
// viewer pane, alerts). Each later phase moves a piece of it into Go; when the zsh tool is gone, so is this package.
package legacy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/panel"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/tmuxctl"
	"github.com/victorlazari/iroost/internal/viewer"
)

// Bridge is a panel's World over the zsh tool's files and verbs.
type Bridge struct {
	Paths profile.Paths
	Home  string
	ID    string // the panel's ID
	Self  string // bin/iroost

	Runner  collect.Runner
	Fetch   func(ctx context.Context) (prs.List, error) // ask GitHub
	Args    func(pid int) string                        // a process's command line; empty when there is none
	SetView func(id, key, state string)                 // a browser layout's title

	files viewer.Files
	seen  alert.Store
	prs   prs.Store
	out   bool // the scroll positions were handed to a verb
}

var _ panel.World = (*Bridge)(nil)

// New is the bridge for panel id on this computer.
func New(paths profile.Paths, home, id, self string) *Bridge {
	return &Bridge{Paths: paths, Home: home, ID: id, Self: self,
		Runner: machine.Host{Home: home}, Fetch: prs.System().Fetch, Args: processArgs, SetView: tmuxctl.System().SetView,
		files: viewer.Files{State: paths.State, ID: id}, seen: alert.Store{Dir: paths.State},
		prs: prs.Store{Path: filepath.Join(paths.State, "prs")}}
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
// process is still this session's gateway (zsh: _remote_read && _ours gwpid gw uuid).
func (b *Bridge) web() bool {
	rs := map[string]string{}
	for _, line := range strings.Split(read(b.state("remote/session")), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			rs[k] = v
		}
	}
	pid, err := strconv.Atoi(rs["gwpid"])
	if err != nil || pid < 1 || rs["uuid"] == "" {
		return false
	}
	args := b.Args(pid)
	return strings.Contains(args, "iroost-remote-gw ") && strings.Contains(args, " --base /"+rs["uuid"]+"/ ")
}

// Seed returns a profile's rows from the last run (raw-PROFILE), stale when its machine was down (down-PROFILE).
func (b *Bridge) Seed(name string) (raw string, down, ok bool) {
	data, err := os.ReadFile(b.state("raw-" + name))
	if err != nil {
		return "", false, false
	}
	return string(data), exists(b.state("down-" + name)), true
}

// Scan asks a profile's machine for its sessions.
func (b *Bridge) Scan(ctx context.Context, p profile.Profile) (string, error) {
	return collect.Scan(ctx, b.Runner, p)
}

// Keep records a scan where the zsh verbs and other panels read it: an answer replaces raw-PROFILE, a failure keeps
// it and marks the machine down.
func (b *Bridge) Keep(name, raw string, failed bool) {
	if failed {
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
	c := b.Verb(args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // its own session: it outlives a panel that closes
	go func() { _ = c.Run() }()
}

// Select points the viewer at a pick.
func (b *Bridge) Select(pick viewer.Pick) {
	v := viewer.Viewer{Files: b.files, Runner: b.Runner, Load: b.profile,
		Respawn: func() { b.Quiet("_respawn", b.ID) },
		View:    b.view,
		Read:    b.seen.Read,
		Alive:   alive,
		Now:     b.Now}
	v.Select(context.Background(), pick)
}

// alive reports whether a process with that pid runs.
func alive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }

func isUUID(s string) bool {
	return s != "" && strings.Trim(s, "0123456789abcdef-") == ""
}

// view keeps a browser layout's pick for a reconnect (the remote's UUID.last) and names it in the layout's title.
func (b *Bridge) view(key string, st collect.State) {
	u := b.files.Remote()
	if u == "" {
		return
	}
	if isUUID(u) && exists(b.state("remote")) {
		_ = os.WriteFile(b.state("remote/"+u+".last"), []byte(key), 0o644)
	}
	b.SetView(b.ID, key, string(st))
}

// Target is the session in the viewer.
func (b *Bridge) Target() string { return b.files.Target() }

// Follow is the session the viewer moved to by itself, once.
func (b *Bridge) Follow() string { return b.files.TakeFollow() }

// LastShown is the session a browser's layout showed before it reconnected.
func (b *Bridge) LastShown() string {
	u := b.files.Remote()
	if !isUUID(u) {
		return ""
	}
	return read(b.state("remote/" + u + ".last"))
}

// Locked reports whether the keyboard shortcuts are locked.
func (b *Bridge) Locked() bool { return exists(b.state("keylock")) }

// SaveLayout writes the sidebar's layout.
func (b *Bridge) SaveLayout(l profile.Layout) { _ = l.Save(b.Paths.Layout()) }

// Verb is a bin/iroost verb. FZF_PORT=- tells it no fzf panel listens: the verbs that would reload one skip it, and
// the Go panel refreshes itself when the verb ends.
func (b *Bridge) Verb(args ...string) *exec.Cmd {
	c := exec.Command(b.Self, args...)
	c.Env = append(os.Environ(), "FZF_PORT=-")
	return c
}

// Quiet runs a verb that needs no terminal, and waits for it.
func (b *Bridge) Quiet(args ...string) { _ = b.Verb(args...).Run() }

// ScrollOut gives the sections' scroll positions to a verb's menu (the layout menu scrolls and resets them).
func (b *Bridge) ScrollOut(sess, pr int) {
	b.out = true
	_ = os.WriteFile(b.mine("sscroll"), []byte(strconv.Itoa(sess)), 0o644)
	_ = os.WriteFile(b.mine("pscroll"), []byte(strconv.Itoa(pr)), 0o644)
}

// ScrollIn takes them back; ok is false before any ScrollOut.
func (b *Bridge) ScrollIn() (sess, pr int, ok bool) {
	if !b.out {
		return 0, 0, false
	}
	sess, _ = strconv.Atoi(strings.TrimSpace(read(b.mine("sscroll"))))
	pr, _ = strconv.Atoi(strings.TrimSpace(read(b.mine("pscroll"))))
	return max(sess, 0), max(pr, 0), true
}
