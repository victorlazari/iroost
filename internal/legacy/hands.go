package legacy

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/clip"
	"github.com/victorlazari/iroost/internal/panel"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/theme"
	"github.com/victorlazari/iroost/scripts"
)

// This file is what the panel's menus do outside it (panel.Hands).

// Mode is how the panel and the viewer are laid out: ghostty or tmux.
func (b *Bridge) Mode() string { return b.files.Mode() }

// Browser reports whether this panel is a browser's (iroost remote opened it).
func (b *Bridge) Browser() bool { return b.files.Remote() != "" }

// machineWithin is how long a machine has for what a menu asks of it: every one of them says when it failed.
const machineWithin = 20 * time.Second

// Run runs a script on a profile's machine.
func (b *Bridge) Run(ctx context.Context, p profile.Profile, script string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, machineWithin)
	defer cancel()
	return b.Runner.Run(ctx, p, script, args...)
}

// Start starts a session with `iroost start`, in a process of its own (it goes on for seconds: the folder's trust
// question, the Remote Control link), and returns as soon as tmux has the session. A name already running (a second
// agent in the same folder) becomes NAME-2, NAME-3...; start opens those in NAME's folder. The viewer is told to
// wait for it (ID.hold).
func (b *Bridge) Start(ctx context.Context, s panel.Start) (key, log string, err error) {
	name := s.Name
	if free, _ := b.Run(ctx, s.Profile, scripts.FreeName, name); strings.TrimSpace(free) != "" {
		name = strings.TrimSpace(free)
	}
	said := b.mine("startlog")
	out, err := os.Create(said)
	if err != nil {
		return "", err.Error(), err
	}
	defer out.Close()
	c := b.verb("start", s.Profile.Name, s.Model, name)
	c.Env = append(os.Environ(), "IROOST_PROMPT="+s.Prompt, "IROOST_DIR="+s.Dir)
	c.Stdout, c.Stderr = out, out
	detach(c)
	if err := c.Start(); err != nil {
		return "", err.Error(), err
	}
	ended := make(chan struct{})
	go func() { _ = c.Wait(); close(ended) }()
	if _, err := b.Run(ctx, s.Profile, scripts.Started, name); err != nil {
		// A start that failed has said why by now, or is about to.
		select {
		case <-ended:
		case <-time.After(2 * time.Second):
		}
		return "", read(said), err
	}
	key = s.Profile.Name + "/" + name
	replace(b.mine("hold"), key)
	return key, "", nil
}

// End takes a session's row from the profile's last rows, where the next panel to open would read it, then closes
// the session on its machine.
func (b *Bridge) End(ctx context.Context, p profile.Profile, session string) {
	if raw, err := os.ReadFile(b.state("raw-" + p.Name)); err == nil {
		var kept strings.Builder
		for _, line := range strings.SplitAfter(string(raw), "\n") {
			if !strings.HasPrefix(line, session+"\x1f") {
				kept.WriteString(line)
			}
		}
		replace(b.state("raw-"+p.Name), kept.String())
	}
	_, _ = b.Run(ctx, p, scripts.End, session)
}

// Renamed tells the viewer that the session it shows has a new name.
func (b *Bridge) Renamed(old, renamed string) {
	if b.files.Renamed(old, renamed) {
		b.view(renamed, "")
	}
}

// Clear leaves the viewer on no session, and ends its attach from this side: the machine is asked nothing.
func (b *Bridge) Clear(string) {
	b.files.Clear()
	b.release()
}

// RemoveProfile removes a profile's file and what the panel kept about its sessions. The sessions keep running.
func (b *Bridge) RemoveProfile(name string) {
	if name == "" || name == "." || name == ".." || name != filepath.Base(name) {
		return // a profile's name is one file name
	}
	_ = os.Remove(filepath.Join(b.Paths.Profiles, name+".conf"))
	b.seen.Forget(name)
	_ = os.Remove(b.state("raw-" + name))
	_ = os.Remove(b.state("down-" + name))
}

// Output runs a program and returns everything it printed, errors included. It has no terminal: a program that
// asks a question finds nobody there.
func (b *Bridge) Output(ctx context.Context, name string, args ...string) string {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil && len(out) == 0 {
		return err.Error() + "\n"
	}
	return string(out)
}

// Iroost is Output for a bin/iroost command.
func (b *Bridge) Iroost(ctx context.Context, args ...string) string {
	return b.Output(ctx, b.Self, args...)
}

// Edit is `iroost profile edit NAME` on the panel's terminal: it asks its own questions, then waits for a key so
// its answer can be read before the panel draws again.
func (b *Bridge) Edit(name string) *exec.Cmd {
	return exec.Command("zsh", "-c", `"$0" profile edit "$1"; print -n "press a key"; read -k1 -s`, b.Self, name)
}

// Browse opens a link, or a folder, with the desktop's opener.
func (b *Bridge) Browse(url string) {
	c := exec.Command(opener(runtime.GOOS), url)
	go func() { _ = c.Run() }()
}

// opener is the desktop's program that opens a link or a folder.
func opener(goos string) string {
	return cmp.Or(map[string]string{"darwin": "open"}[goos], "xdg-open")
}

// detach gives a command its own session: it outlives a panel that closes, and a signal to the panel's terminal
// does not reach it.
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// Copy puts text on this computer's clipboard; false where only the terminal can (OSC 52).
func (b *Bridge) Copy(text string) bool { return clip.Run(clip.Program(b.Has, b.Getenv), text) }

// SetLocked locks or unlocks the keyboard shortcuts, for every panel and the next one to open.
func (b *Bridge) SetLocked(locked bool) {
	if locked {
		_ = os.WriteFile(b.state("keylock"), nil, 0o644)
		return
	}
	_ = os.Remove(b.state("keylock"))
}

var themes = map[string]bool{"sprite": true, "text": true, "off": true}

func (b *Bridge) themeFile() string { return filepath.Join(b.Paths.Config, "pokemon") }

// Theme is the Pokémon theme: the shell's IROOST_POKEMON, else what the menu saved, else sprites.
func (b *Bridge) Theme() panel.Theme {
	t := panel.Theme{Forced: b.Getenv("IROOST_POKEMON")}
	for _, mode := range []string{t.Forced, strings.TrimSpace(read(b.themeFile()))} {
		if themes[mode] {
			t.Mode = mode
			return t
		}
		if mode != "" {
			break // zsh reads it the same way: a value that is no theme is sprites, whatever the file says
		}
	}
	t.Mode = "sprite"
	return t
}

// SetTheme keeps the menu's choice.
func (b *Bridge) SetTheme(mode string) {
	if themes[mode] {
		_ = os.MkdirAll(b.Paths.Config, 0o755)
		_ = os.WriteFile(b.themeFile(), []byte(mode+"\n"), 0o644)
	}
}

func (b *Bridge) colorsFile() string { return filepath.Join(b.Paths.Config, "colors") }

// Colors is the color theme: the shell's IROOST_COLORS, else what the menu saved, else the terminal's own. A value
// that names no theme is the terminal's own colors.
func (b *Bridge) Colors() panel.Colors {
	c := panel.Colors{Forced: b.Getenv("IROOST_COLORS"), Name: theme.Terminal.Name}
	name := c.Forced
	if name == "" {
		name = strings.TrimSpace(read(b.colorsFile()))
	}
	if _, ok := theme.Named(name); ok {
		c.Name = name
	}
	return c
}

// SetColors keeps the menu's choice of color theme.
func (b *Bridge) SetColors(name string) {
	if _, ok := theme.Named(name); ok {
		_ = os.MkdirAll(b.Paths.Config, 0o755)
		_ = os.WriteFile(b.colorsFile(), []byte(name+"\n"), 0o644)
	}
}

func (b *Bridge) clickFocusFile() string { return filepath.Join(b.Paths.Config, "click-focus") }

// ClickFocus is whether a click on a session moves the keyboard to its terminal: the shell's IROOST_CLICK_FOCUS,
// else what the menu saved, else on. off, 0, no and false are off; any other value is on.
func (b *Bridge) ClickFocus() panel.Toggle {
	t := panel.Toggle{Forced: b.Getenv("IROOST_CLICK_FOCUS")}
	value := t.Forced
	if value == "" {
		value = strings.TrimSpace(read(b.clickFocusFile()))
	}
	switch strings.ToLower(value) {
	case "off", "0", "no", "false":
	default:
		t.On = true
	}
	return t
}

// SetClickFocus keeps the menu's choice.
func (b *Bridge) SetClickFocus(on bool) {
	value := "off\n"
	if on {
		value = "on\n"
	}
	_ = os.MkdirAll(b.Paths.Config, 0o755)
	_ = os.WriteFile(b.clickFocusFile(), []byte(value), 0o644)
}

// Remote is the panel in a browser, as the remote's session file and its allowlist tell it.
func (b *Bridge) Remote() panel.Remote {
	r := panel.Remote{Allow: settings(read(filepath.Join(b.Paths.Config, "remote.conf")))["allow"]}
	rs := settings(read(b.state("remote/session")))
	if !b.published(rs) {
		return r
	}
	secs, _ := strconv.ParseInt(rs["expires"], 10, 64)
	r.On, r.URL, r.Password, r.Expires, r.Browsers = true, rs["url"], rs["password"], time.Unix(secs, 0), b.Browsers(rs["uuid"])
	return r
}
