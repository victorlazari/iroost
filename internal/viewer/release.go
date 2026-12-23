package viewer

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// Process is one running process, as Release needs it.
type Process struct {
	PID, Parent int
	Command     string
}

// Processes lists every process of this computer.
func Processes() []Process {
	out, _ := exec.Command("ps", "-axo", "pid=,ppid=,command=").Output()
	return ParseProcesses(string(out))
}

// ParseProcesses reads `ps -axo pid=,ppid=,command=`.
func ParseProcesses(out string) []Process {
	var ps []Process
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		parent, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), f[0])), f[1]))
		ps = append(ps, Process{pid, parent, rest})
	}
	return ps
}

// Release ends what the panel's viewer is running: its attach, or a question to a machine. The viewer then reads
// ID.target again. It is how the panel moves a viewer off a machine without asking that machine for anything; the
// tmux session outlives an ended client. ID.retry, written before the signal, tells the viewer that this was not the
// person leaving the session.
//
// The process at ID.vpid must be a viewer of this panel, its command line ending " _viewer ID", as a pid is reused.
// Any install's: an upgrade moves the program while its viewers run.
func (f Files) Release(processes []Process, signal func(pid int, sig syscall.Signal) error) {
	pid, err := strconv.Atoi(f.read("vpid"))
	if err != nil || pid <= 1 {
		return
	}
	viewing, children := false, []int(nil)
	for _, p := range processes {
		if p.PID == pid {
			viewing = strings.HasSuffix(p.Command, " _viewer "+f.ID)
		}
		if p.Parent == pid {
			children = append(children, p.PID)
		}
	}
	if !viewing || len(children) == 0 {
		return
	}
	f.write("retry", "")
	ended := false
	for _, child := range children {
		if signal(child, syscall.SIGTERM) == nil {
			ended = true
		}
	}
	// Nothing was ended after all: a note left here would make the next Ctrl-b d read as a start over.
	if !ended {
		_ = os.Remove(f.path("retry"))
	}
}
