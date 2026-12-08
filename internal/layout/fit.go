package layout

import (
	"os"
	"regexp"
	"time"

	"github.com/victorlazari/iroost/internal/tmuxctl"
)

// These are the tmux layout's moves: one pane at a time in a narrow window, the panel beside the viewer in a wide
// one, and the yellow line that brings the panel back.

func (b *box) flag(target, format string) string {
	out, _ := b.tmux("display", "-p", "-t", target, format)
	return out
}

func (b *box) zoomedWindow(target string) bool { return b.flag(target, "#{window_zoomed_flag}") == "1" }

// zoomPane shows pane alone in its window (the narrow layout, full), with the keyboard.
func (b *box) zoomPane(pane string) {
	if _, err := b.tmux("select-pane", "-Z", "-t", pane); err != nil { // -Z: a zoomed window stays zoomed, on pane now
		return
	}
	if !b.zoomedWindow(pane) {
		_, _ = b.tmux("resize-pane", "-Z", "-t", pane)
	}
	b.statusSync(b.flag(pane, "#{session_name}"))
}

// statusSync shows the yellow "◀ panel · tap here" line only while a session fills the window (zoomed on the
// viewer): never over the panel itself, and never in a browser's layout, whose page has its own back button.
func (b *box) statusSync(session string) {
	id := layoutID(session)
	me := b.read(id, "me")
	if id == "" || !b.exists(id, "me") {
		return
	}
	t, status := "="+session+":", "off"
	if !b.exists(id, "remote") && b.zoomedWindow(t) && b.flag(t, "#{pane_id}") != me {
		status = "on"
	}
	_, _ = b.tmux("set", "-t", t, "status-position", "bottom", ";", "set", "-t", t, "status-style", "fg=black,bg=yellow",
		";", "set", "-t", t, "status-left", " ◀ panel · tap here", ";", "set", "-t", t, "status-left-length", "40",
		";", "set", "-t", t, "status-right", "", ";", "set", "-t", t, "window-status-format", "",
		";", "set", "-t", t, "window-status-current-format", "", ";", "set", "-t", t, "status", status)
}

// toPanel goes back to the panel: alone in a narrow layout, beside the viewer again in a wide one after `full`.
func (b *box) toPanel(id string) {
	me, session := b.read(id, "me"), "iroost-"+id
	switch {
	case me == "":
	case b.exists(id, "narrow"):
		b.zoomPane(me)
	case b.zoomedWindow("=" + session + ":"):
		if _, err := b.tmux("resize-pane", "-Z", "-t", me); err == nil {
			_, _ = b.tmux("select-pane", "-t", me)
		}
		b.statusSync(session)
	}
}

// back is a tap on a layout's status line: the panel again.
func (b *box) back(args []string) int {
	if id := layoutID(arg(args, 0)); id != "" {
		b.toPanel(id)
	}
	return 0
}

// full shows the viewer alone, so a terminal app's own selection (Termius on a phone) cannot run across the panel.
func (b *box) full(args []string) int {
	id := arg(args, 0)
	if vt := b.read(id, "vterm"); vt != "" && b.mode(id) == "tmux" {
		b.zoomPane(vt)
	}
	return 0
}

// focus moves the keyboard to the viewer (narrow: the viewer alone).
func (b *box) focus(args []string) int {
	id := arg(args, 0)
	vt := b.read(id, "vterm")
	switch {
	case vt == "":
	case b.mode(id) != "tmux":
		_, _ = b.ghostty(`focus (terminal id "` + quoted(vt) + `")`)
	case b.exists(id, "narrow"):
		b.zoomPane(vt)
	default:
		_, _ = b.tmux("select-pane", "-t", vt)
	}
	return 0
}

// turn takes panel ID's fit turn: one fit at a time (an attach and a resize come together), each reading the width
// when its turn comes, so the last wins. A turn never given back is taken after two seconds.
func (b *box) turn(id string) (done func()) {
	lock := b.file(id, "fit")
	for i := 0; i < 40 && os.Mkdir(lock, 0o755) != nil; i++ {
		b.sleep(50 * time.Millisecond)
	}
	return func() { _ = os.Remove(lock) }
}

var widthAndZoom = regexp.MustCompile(`^([0-9]+) ([01])$`)

// fit is the tmux layout's hook (open sets it on every attach and resize): under the narrow width the panel or the
// viewer alone, with a status line to come back to the panel; wide, the panel beside the viewer.
func (b *box) fit(args []string) int {
	id := arg(args, 0)
	session, me := "iroost-"+id, b.read(id, "me")
	if me == "" {
		return 0
	}
	defer b.turn(id)()
	out, _ := b.tmux("display", "-p", "-t", "="+session+":", "#{window_width} #{window_zoomed_flag}")
	m := widthAndZoom.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	if width, zoomed := number(m[1]), m[2] == "1"; b.sizes.narrow > 0 && width < b.sizes.narrow {
		b.fitNarrow(id, session, me, zoomed)
	} else if b.exists(id, "narrow") || !zoomed { // never unzoom what this did not zoom
		b.fitWide(id, session, me, zoomed)
	}
	return 0
}

// fitNarrow: one pane at a time, the panel first.
func (b *box) fitNarrow(id, session, me string, zoomed bool) {
	b.write(id, "narrow", "")
	if !zoomed { // already zoomed (the panel, or the viewer showing a session): keep it
		b.zoomPane(me)
	}
	b.statusSync(session)
	// A browser's layout (a phone): the title says whether the list or a session shows, for its header.
	if b.exists(id, "remote") {
		b.titles(session, me, narrowTitle(id))
	}
}

// fitWide: the panel, at its width, beside the viewer.
func (b *box) fitWide(id, session, me string, zoomed bool) {
	b.remove(id, "narrow")
	if b.exists(id, "remote") {
		b.titles(session, me, wideTitle(id))
	} else {
		_, _ = b.tmux("set", "-t", session, "set-titles", "off")
	}
	if zoomed {
		_, _ = b.tmux("resize-pane", "-Z", "-t", me)
	}
	_, _ = b.tmux("set", "-t", session, "status", "off", ";", "resize-pane", "-t", me, "-x", itoa(b.sizes.panelW))
}

func (b *box) titles(session, me, title string) {
	_, _ = b.tmux("set", "-t", session, "@iroost_me", me, ";", "set", "-t", session, "set-titles", "on",
		";", "set", "-t", session, "set-titles-string", title)
}

var uuidForm = regexp.MustCompile(`^[0-9a-f-]+$`)

// remoteLast: a browser's layout shows key. The remote's UUID.last keeps it for a reconnect, and the layout's
// title names it with its state (work, wait or idle), which the phone's header reads.
func (b *box) remoteLast(id, key string) {
	if !b.exists(id, "remote") {
		return
	}
	if u := b.read(id, "remote"); uuidForm.MatchString(u) && exists(b.state("remote")) {
		_ = os.WriteFile(b.state("remote/"+u+".last"), []byte(key), 0o644)
	}
	prof, session := splitKey(key)
	tmuxctl.Layout{Run: b.tmux}.SetView(id, key, stateOf(readFile(b.state("raw-"+prof)), session))
}
