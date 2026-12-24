package layout

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/viewer"
	"github.com/victorlazari/iroost/scripts"
)

func (b *box) load(name string) (profile.Profile, error) {
	return profile.Load(b.e.Paths.Profiles, name, b.e.Home)
}

// respawn opens a new viewer pane to the right of panel ID. One at a time: the new viewer gives the turn back when
// it starts (it removes ID.spawn), and a turn kept for ten seconds is taken.
func (b *box) respawn(args []string) int {
	id := arg(args, 0)
	me := b.read(id, "me")
	if me == "" {
		return 0
	}
	turn := b.file(id, "spawn")
	if info, err := os.Stat(turn); err == nil && b.now().Sub(info.ModTime()) > 10*time.Second {
		_ = os.Remove(turn)
	}
	if os.Mkdir(turn, 0o755) != nil {
		return 0
	}
	command := b.me() + " _viewer " + id
	var pane string
	var err error
	if b.mode(id) == "tmux" {
		pane, err = b.tmux("split-window", "-h", "-t", me, "-P", "-F", "#{pane_id}", command)
	} else {
		pane, err = b.ghostty(split(me, "right", command, b.e.Getenv))
	}
	if err != nil {
		return 1
	}
	b.write(id, "vterm", pane)
	return 0
}

type runner func(ctx context.Context, p profile.Profile, script string, args ...string) (string, error)

func (r runner) Run(ctx context.Context, p profile.Profile, script string, args ...string) (string, error) {
	return r(ctx, p, script, args...)
}

// show points panel ID's viewer at a session, as a click on its row does. respawn: a viewer that was closed comes
// back.
func (b *box) show(id, key string, respawn bool) { b.point(id, key, respawn)(context.Background()) }

// point is show in two halves (viewer.Viewer.Point): the files at once, then what asks a machine.
func (b *box) point(id, key string, respawn bool) (move func(context.Context)) {
	v := viewer.Viewer{Files: viewer.Files{State: b.e.Paths.State, ID: id}, Runner: runner(b.run), Load: b.load,
		Respawn: func() {
			if respawn {
				b.respawn([]string{id})
			}
		},
		View:    func(key string, _ collect.State) { b.remoteLast(id, key) },
		Read:    alert.Store{Dir: b.e.Paths.State}.Read,
		Release: func() { b.release(id) },
		Alive:   b.alive,
		Now:     b.now}
	return v.Point(viewer.Pick{Key: key, Force: true})
}

// tab opens a session in a new Ghostty tab; in the tmux layout, which has no tabs, the viewer switches to it.
func (b *box) tab(args []string) int {
	id, key := arg(args, 0), arg(args, 1)
	if _, _, ok := viewer.SplitKey(key); !ok {
		return 0
	}
	if b.mode(id) == "ghostty" {
		_, _ = b.ghostty(newTab(b.me()+" _attach "+sh(key), b.e.Getenv))
		return 0
	}
	start := b.now()
	b.show(id, key, true)
	// The keyboard only once the pane cannot show another session, as for a click on a notification (follow).
	for b.now().Sub(start) < keysWithin && b.read(id, "target") == key {
		if b.read(id, "target.on") == key {
			return b.focus([]string{id})
		}
		b.sleep(50 * time.Millisecond)
	}
	return 0
}

// attach puts this terminal into the session of a row's key (Ctrl-b d leaves it).
func (b *box) attach(args []string) int {
	prof, session := splitKey(arg(args, 0))
	p, err := b.load(prof)
	if err != nil {
		return b.e.Die("%v", err)
	}
	if b.tty(p, nil, scripts.Attach, session) != nil {
		return 1
	}
	return 0
}

// panel runs panel ID in this pane, and closes the viewer with it, so the window closes with the panel.
func (b *box) panel(args []string) int {
	id := arg(args, 0)
	fmt.Fprint(b.e.Stdout, "\x1b]2;iroost\a")
	if b.mode(id) == "tmux" {
		b.write(id, "me", b.e.Getenv("TMUX_PANE"))
	} else {
		b.narrowSplit(id)
	}
	code := b.runPanel(id)
	b.quit([]string{id})
	return code
}

// narrowSplit brings a Ghostty split, which opens at half the window, to the panel's width: move the divider,
// measure, correct once. `open` names the pane (ID.me) right after it starts this panel, so that is waited for.
func (b *box) narrowSplit(id string) {
	for i := 0; i < 20 && b.read(id, "me") == ""; i++ {
		b.sleep(100 * time.Millisecond)
	}
	me, want := b.read(id, "me"), b.sizes.panelW
	before := b.columns()
	if me == "" || before <= want+4 {
		return
	}
	move := func(by int) {
		_, _ = b.ghostty(fmt.Sprintf(`perform action "resize_split:left,%d" on (terminal id "%s")`, by, quoted(me)))
	}
	move(200)
	b.sleep(250 * time.Millisecond)
	if after := b.columns(); before > after && after > want {
		move((after - want) * 200 / (before - after))
	}
}
