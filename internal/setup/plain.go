package setup

import (
	"context"
	"fmt"
	"io"

	"github.com/victorlazari/iroost/internal/ask"
)

// perform runs an Effect to its end, the command on the terminal first, and hands the result to the session.
func perform(ctx context.Context, o Outside, s *Session, eff *Effect, out io.Writer) {
	if eff.Doing != "" {
		fmt.Fprintln(out, eff.Doing)
		fmt.Fprintln(out)
	}
	var err error
	if eff.Shell != "" {
		err = o.System.Shell(ctx, eff.Shell)
		fmt.Fprintln(out)
	}
	s.Apply(eff.Run(ctx, o, err))
}

// runPlain is the line-by-line front end: each screen is printed once, top to bottom, and the answer is a line. No
// colour, no cursor movement: it reads well through a pipe and with a screen reader. When the answers run out, it
// stops and keeps the progress, as q does.
func runPlain(ctx context.Context, o Outside, s *Session, in io.Reader, out io.Writer) {
	lines := ask.New(in, out)
	st := Style{Lines: true}
	eff := s.Start()
	for {
		if eff != nil {
			perform(ctx, o, s, eff, out)
		}
		if s.Quit || s.Done {
			return
		}
		sc := s.Screen()
		for _, l := range Render(sc, st, -1) {
			fmt.Fprintln(out, l)
		}
		for _, l := range Controls() {
			fmt.Fprintln(out, l)
		}
		line, ok := lines.Read(sc.Prompt(st))
		fmt.Fprintln(out)
		if !ok {
			line = "q"
		}
		eff = s.Input(line)
	}
}
