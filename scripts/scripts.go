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
// did. Detach lets go of the viewer's client (panel $1). bin/iroost keeps its own copy of both, in _select and
// viewer_detach, until phase 2 deletes them; a test compares the two.
var (
	Switch = strings.TrimRight(switchFile, "\n")
	Detach = strings.TrimRight(detachFile, "\n")
)
