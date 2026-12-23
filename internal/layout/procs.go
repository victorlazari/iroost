package layout

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/viewer"
)

// sweep: `open` clears the files earlier panels left two days ago or more (ID.cache, ID.target, ...). Only those:
// the state folder also holds what must outlive a panel (pokemon/, pokemon-art/, remote/, seen/, unread/, keylock),
// and a folder's age says nothing about the age of what is in it.
func (b *box) sweep([]string) int {
	entries, _ := os.ReadDir(b.e.Paths.State)
	open := b.openPanels()
	for _, entry := range entries {
		id := panelFile(entry.Name())
		info, err := entry.Info()
		if id == "" || err != nil || b.now().Sub(info.ModTime()) < 48*time.Hour {
			continue
		}
		// A panel left open for days still reads its files (ID.mode, ID.me, ID.vterm were written when it opened).
		if !open[id] {
			_ = os.RemoveAll(b.state(entry.Name()))
		}
	}
	return 0
}

// openPanels are the IDs of the panels a process runs: a command line ending " _panel ID". An ID is digits only: it
// names files.
func (b *box) openPanels() map[string]bool {
	open := map[string]bool{}
	for _, p := range b.procs() {
		if id := idIn(panelCommand, p.cmd); id != "" {
			open[id] = true
		}
	}
	return open
}

// orphanScript prints who took this process in once the shell that started it is gone ($1: that shell).
const orphanScript = `n=0
while [ $n -lt 100 ] && [ "$(ps -o ppid= -p $$ | tr -d " ")" = "$1" ]; do sleep 0.01; n=$((n+1)); done
ps -o ppid= -p $$ | tr -d " "`

// adopter is the process an orphan's parent becomes: PID 1, or on Linux the user's service manager when it adopts
// orphans (systemd --user). Found by leaving a process of our own behind and reading who took it.
func adopter() int {
	out, _ := exec.Command("sh", "-c", `sh -c "$0" sh $$ &`, orphanScript).Output()
	if pid, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && pid > 0 {
		return pid
	}
	return 1
}

// reap ends the panels (and their quits and viewers) a dead layout left running: they would poll for ever. Only
// this install's, and only those with no parent left.
func (b *box) reap([]string) int {
	adopter := b.adopter()
	for _, p := range b.procs() {
		if (p.ppid == 1 || p.ppid == adopter) && endsOurs(p.cmd, b.e.Self) {
			_ = b.signal(p.pid, syscall.SIGKILL)
		}
	}
	return 0
}

// end sends TERM to a process's children.
func (b *box) endChildren(pid int) {
	for _, p := range b.procs() {
		if p.ppid == pid {
			_ = b.signal(p.pid, syscall.SIGTERM)
		}
	}
}

// release is viewer.Files.Release for panel ID, over this box's processes.
func (b *box) release(id string) {
	var list []viewer.Process
	for _, p := range b.procs() {
		list = append(list, viewer.Process{PID: p.pid, Parent: p.ppid, Command: p.cmd})
	}
	viewer.Files{State: b.e.Paths.State, ID: id}.Release(list, b.signal)
}

// close ends every open iroost (panels, viewers, layouts); the machines' tmux sessions stay.
func (b *box) close([]string) int {
	_, _ = b.tmux("kill-server") // the layouts (a tmux layout, a browser's) live on this server only
	panels := 0
	for _, p := range b.procs() {
		verb, _, ok := ours(p.cmd, b.e.Self)
		if !ok {
			continue
		}
		if verb == "_viewer" {
			b.endChildren(p.pid) // its attach: detaches, the session stays
		}
		if b.signal(p.pid, syscall.SIGTERM) == nil && verb == "_panel" {
			panels++
		}
	}
	fmt.Fprintf(b.e.Stdout, "closed %d iroost panel(s); the tmux sessions keep running\n", panels)
	return 0
}

// quit closes panel ID's viewer and, in the tmux layout, the layout itself.
func (b *box) quit(args []string) int {
	id := arg(args, 0)
	if b.mode(id) != "tmux" {
		// Never 0 or below (a whole process group) and never 1: only a viewer's own process.
		if pid, err := strconv.Atoi(b.read(id, "vpid")); err == nil && pid > 1 {
			b.endChildren(pid)
			_ = b.signal(pid, syscall.SIGTERM)
		}
		return 0
	}
	clients, _ := b.tmux("list-clients", "-t", "iroost-"+id, "-F", "#{client_tty}")
	tty, _, _ := strings.Cut(clients, "\n")
	_, _ = b.tmux("kill-session", "-t", "iroost-"+id)
	// macOS Terminal keeps a window open after its shell ends ("[Process completed]"): close the one that held the
	// layout, unless it has other tabs.
	if b.read(id, "term") == "Apple_Terminal" && tty != "" {
		b.sleep(500 * time.Millisecond)
		_, _ = b.osascript(closeTerminalWindow(tty))
	}
	return 0
}
