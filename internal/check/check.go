// Package check is the shape of one line of `iroost doctor` and of the setup's "Looking at this computer": what
// was looked at, how it is, the one fix when there is one. Each part of iroost reports its own lines; doctor prints
// them, `doctor --fix` and the setup apply the fixes.
package check

import (
	"context"
	"io"

	"github.com/victorlazari/iroost/internal/cli"
)

// Status is how a thing is.
type Status int

const (
	OK      Status = iota // there and working
	Info                  // a fact, neither good nor bad: an optional thing that is off or absent
	Missing               // an optional thing that is not there and could be
	Problem               // something iroost cannot work without
)

// Result is one line.
type Result struct {
	Status Status
	Text   string // "tmux 3.8", "gh is signed in as ana"
	Hint   string // what to do about it, one sentence; empty when nothing
	Fix    *Fix   // what iroost can do about it itself; nil when only the person can
}

// Fix is one change iroost offers to make. Nothing in Do runs before the person saw Shows and said yes.
type Fix struct {
	What  string   // "install tmux"
	Shows []string // exactly what will run or which file changes, a line each
	// Changes: it edits a file of the person's own (a startup file, another program's settings). Such a fix is
	// never the suggested answer: the person has to say yes in so many words.
	Changes bool
	Do      func(ctx context.Context, out io.Writer) error
}

// Section is a titled group of lines.
type Section struct {
	Title string
	Run   func(e *cli.Env) []Result
}
