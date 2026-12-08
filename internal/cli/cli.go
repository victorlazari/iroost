// Package cli is what every iroost command is given: the arguments after its name, the terminal's streams, the
// folders iroost keeps its files in, and the path of iroost itself, for the commands that start another iroost
// (a tmux pane, a hook, a watcher).
package cli

import (
	"fmt"
	"io"

	"github.com/victorlazari/iroost/internal/profile"
)

// Env is one run of iroost.
type Env struct {
	Getenv  func(string) string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Paths   profile.Paths
	Home    string
	Dir     string // the folder iroost was started in
	Self    string // this program's path
	Version string // the release it was built from
}

// Verb is a command: args are the words after its name; it returns the exit code.
type Verb func(e *Env, args []string) int

// Die says what went wrong, as every iroost command does, and returns the failing exit code.
func (e *Env) Die(format string, a ...any) int {
	fmt.Fprintf(e.Stderr, "iroost: "+format+"\n", a...)
	return 1
}

// Merge is one table of the commands of every set; a later set never replaces an earlier command.
func Merge(sets ...map[string]Verb) map[string]Verb {
	all := map[string]Verb{}
	for _, set := range sets {
		for name, v := range set {
			if _, taken := all[name]; !taken {
				all[name] = v
			}
		}
	}
	return all
}
