// Package scripts holds the POSIX sh that iroost sends to a profile's machine. Each script is one file, read by
// bin/iroost (zsh) and embedded here, so the two never drift. A machine needs only sh and tmux to run them.
package scripts

import (
	_ "embed"
	"strings"
)

//go:embed exp.sh
var expFile string

//go:embed list.sh
var listFile string

// Exp defines exp(), which expands a leading ~ on the machine that runs it. It ends its line, so a script can follow.
var Exp = strings.TrimRight(expFile, "\n") + "\n"

// List is the session scan: one record per tmux session, fields split by \037 (collect.ParseSession reads them).
// Its first argument, when set, is the profile's only= folder.
var List = strings.TrimRight(listFile, "\n")

// Scan is the script a collection runs: exp() and the session scan.
func Scan() string { return Exp + List }

//go:embed switch.sh
var switchFile string

//go:embed detach.sh
var detachFile string

// Switch moves the viewer's tmux client (panel $1) to session $2 on the same machine, and prints "switched" when it
// did. Detach lets go of the viewer's client (panel $1); bin/iroost reads the same file for its viewer.
var (
	Switch = strings.TrimRight(switchFile, "\n")
	Detach = strings.TrimRight(detachFile, "\n")
)

// What the panel's menus run on a session's machine.
var (
	// Repos lists the folders in $1, the profile's repositories folder (after Exp).
	//go:embed repos.sh
	Repos string
	// FreeName prints $1 when no session has that name, else $1-2, $1-3...
	//go:embed free-name.sh
	FreeName string
	// Started waits up to 10 s for session $1 to exist.
	//go:embed started.sh
	Started string
	// End closes session $1.
	//go:embed end.sh
	End string
	// Rename gives session $1 the name $2.
	//go:embed rename.sh
	Rename string
	// Interrupt sends Esc to session $1; twice to opencode (model $2), which stops only on the second.
	//go:embed interrupt.sh
	Interrupt string
	// Origin prints the Git remote of folder $1.
	//go:embed origin.sh
	Origin string
	// PaneTheme colors the panes of sessions $3... with a theme: style $1 and palette $2 (theme.Theme.Pane), or
	// gives them the terminal's own colors back with "-" "-".
	//go:embed pane-theme.sh
	PaneTheme string
)

// Keys is the panel's key legend: `iroost keys` prints the same file.
//
//go:embed keys.txt
var Keys string

// Clip runs on a machine before a viewer attaches. With tmux's mouse on, a drag selects in tmux, out of the
// terminal's reach: releasing the mouse copies the selection and keeps it shown, Ctrl+C copies it and leaves copy
// mode, and the copy reaches the clipboard of the computer in front of you: through pbcopy on a Mac, and through
// the terminal (OSC 52) from any machine, SSH included. window-size smallest keeps a session's height inside the
// viewer pane even when another client is taller. It ends its line, so a script can follow.
//
//go:embed clip.sh
var Clip string

// What the viewer and `iroost attach` run on a session's machine.
var (
	// Has succeeds when session $1 is there.
	//go:embed has.sh
	Has string

	//go:embed attach.sh
	attachFile string
	//go:embed viewer-attach.sh
	viewerAttachFile string
	//go:embed viewer-exec.sh
	viewerExecFile string

	// Attach puts this terminal into session $1 (Ctrl-b d leaves it), after Clip.
	Attach = Clip + attachFile
	// ViewerAttach is Attach for panel $1's viewer and session $2: it exits 3 when the session is gone, and notes the
	// viewer's terminal where Switch and Detach find its tmux client.
	ViewerAttach = viewerAttachFile + Clip + viewerExecFile
)

// What the session and profile commands run on a machine.
var (
	// Start (after Exp) starts session $1 running command $2 (empty: the machine's shell) in the profile's root $3
	// or, when $1 names a folder of the repositories folder $4, in that folder; $7 is a folder asked for. $5 is the
	// model and $6 the agent (claude, agy, opencode or term). It says where it started and waits until the agent is
	// up: it trusts the repository folder on a first run and reads Claude's Remote Control link.
	//go:embed start.sh
	Start string
	// ProfileTest (after Exp) reports, as key=value lines, whether the machine has tmux, claude $1, agy $5 and
	// opencode $4, and the folders repos $2 and root $3. A required thing that is not there reads "missing".
	//go:embed profile-test.sh
	ProfileTest string
	// FindAgents prints claude=, agy= and opencode= with the path of each where it is installed.
	//go:embed find-agents.sh
	FindAgents string
)
