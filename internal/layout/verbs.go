package layout

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
)

// Verbs are the layout's commands. `open` and `close` are a person's; the rest are what `open`, the panel and tmux's
// hooks run.
func Verbs() map[string]cli.Verb {
	on := func(run func(*box, []string) int) cli.Verb {
		return func(e *cli.Env, args []string) int { return run(system(e), args) }
	}
	return map[string]cli.Verb{
		"open": on((*box).open), "close": on((*box).close),
		"_panel": on(closing((*box).panel)), "_viewer": on(tidy((*box).viewer)), "_quit": on((*box).quit),
		"_respawn": on((*box).respawn), "_focus": on((*box).focus), "_fit": on((*box).fit), "_back": on((*box).back),
		"_full": on((*box).full), "_tab": on((*box).tab), "_attach": on((*box).attach),
		"_sweep": on((*box).sweep), "_reap": on((*box).reap),
	}
}

// ended runs do when this process is told to end (its window closed, `iroost close`), then ends it. The wait is the
// panel's, to put its terminal back first.
func ended(do func(), wait time.Duration, exit func(code int)) {
	told := make(chan os.Signal, 1)
	signal.Notify(told, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-told
		signal.Stop(told)
		do()
		time.Sleep(wait)
		exit(0)
	}()
}

// closing: a panel that is ended closes its viewer too, as one that is closed with q does.
func closing(panel func(*box, []string) int) func(*box, []string) int {
	return func(b *box, args []string) int {
		ended(func() { b.quit(args) }, time.Second, b.exit)
		return panel(b, args)
	}
}

// tidy: a viewer that is ended leaves none of its files.
func tidy(viewer func(*box, []string) int) func(*box, []string) int {
	return func(b *box, args []string) int {
		ended(func() { b.remove(arg(args, 0), viewerFiles...) }, 0, b.exit)
		return viewer(b, args)
	}
}
