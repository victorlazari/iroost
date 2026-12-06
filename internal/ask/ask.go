// Package ask reads a person's answers a line at a time, for the commands that ask in plain lines: `iroost doctor
// --fix` and `iroost setup --plain`. It works the same on a terminal, through a pipe and with a screen reader.
package ask

import (
	"bufio"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/x/term"
)

// IsTerminal says whether x is a terminal a person is at.
func IsTerminal(x any) bool {
	f, ok := x.(*os.File)
	return ok && term.IsTerminal(f.Fd())
}

// Lines asks on out and reads the answers from in.
type Lines struct {
	in     *bufio.Reader
	out    io.Writer
	echoes bool // a terminal shows the Enter the person pressed; a pipe shows nothing
}

func New(in io.Reader, out io.Writer) *Lines {
	return &Lines{in: bufio.NewReader(in), out: out, echoes: IsTerminal(in)}
}

// Read prints prompt and returns the line typed, without the spaces around it. Not ok: there are no more answers.
func (l *Lines) Read(prompt string) (line string, ok bool) {
	io.WriteString(l.out, prompt)
	text, err := l.in.ReadString('\n')
	if !l.echoes {
		io.WriteString(l.out, "\n")
	}
	return strings.TrimSpace(text), err == nil || text != ""
}
