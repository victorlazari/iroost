// Package collect asks every profile's machine for its sessions and keeps what each said last. The scan itself is
// the POSIX sh in scripts/list.sh; this package parses its records and holds the rules about machines that do not
// answer: their last rows stay, stale, and they are asked again at the next 15 s refresh.
package collect

import (
	"path"
	"strconv"
	"strings"
)

// State is what a session is doing.
type State string

const (
	Work State = "work" // the agent is working
	Wait State = "wait" // it asks something, or it exited
	Idle State = "idle"
)

// Session is one tmux session on a machine, as the scan reports it.
type Session struct {
	Name     string
	State    State
	Attached int    // terminals attached to it
	IdleSecs int    // since its last activity
	URL      string // Claude Code's Remote Control link
	Model    string
	Dir      string
	Title    string // its task
	Branch   string
	Changed  string // changed files, as the scan counted them
	WaitFor  string // the question it waits on
	Detail   string // the lines around it, for a notification
}

const exitedSuffix = " exited · Enter resumes"

// Exited reports whether the session's agent has left (its session stays; Enter resumes it).
func (s Session) Exited() bool { return s.State == Wait && strings.HasSuffix(s.WaitFor, exitedSuffix) }

// Repo is the name of the session's folder.
func (s Session) Repo() string {
	if s.Dir == "" {
		return ""
	}
	return path.Base(s.Dir)
}

// ParseSessions reads the scan's output: one record per line, fields split by \037.
func ParseSessions(out string) []Session {
	var all []Session
	for _, line := range strings.Split(out, "\n") {
		if line != "" {
			all = append(all, parseSession(line))
		}
	}
	return all
}

func parseSession(line string) Session {
	f := make([]string, 12)
	copy(f, strings.Split(line, "\x1f"))
	s := Session{Name: f[0], State: State(f[1]), URL: f[4], Model: f[5], Dir: f[6], Title: f[7], Branch: f[8],
		Changed: f[9], WaitFor: f[10], Detail: f[11]}
	if s.State != Work && s.State != Wait {
		s.State = Idle
	}
	s.Attached, _ = strconv.Atoi(f[2])
	s.IdleSecs, _ = strconv.Atoi(f[3])
	return s
}
