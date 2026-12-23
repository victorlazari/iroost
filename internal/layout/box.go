// Package layout is the window iroost opens: the panel on the left and the viewer on the right, as a Ghostty split
// on a Mac or as a tmux layout on a server of its own anywhere else (a browser's too). It starts both, keeps the
// viewer on the session the panel picks, fits the layout to a narrow window, and closes what a layout left behind.
//
// A panel has an ID, the process ID of the `iroost open` that made it. Its files in the state folder are named
// after it: ID.mode (ghostty or tmux), ID.me (the panel's pane), ID.vterm (the viewer's pane), ID.vpid (the viewer's
// process), ID.target (the session to show) and the viewer's notes beside it, ID.narrow, ID.remote (a browser's).
package layout

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/panelcmd"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/tmuxctl"
)

// Splash plays the opening animation before `iroost open` lays its window out. The command wires the real one.
var Splash = func(e *cli.Env, mode string) {}

// box is a layout command's hands: everything it does outside its own rules. A test replaces them.
type box struct {
	e     *cli.Env
	sizes sizes
	goos  string
	pid   int
	// tmux runs a command on the layout server and returns what it printed, without the last newline.
	tmux func(args ...string) (string, error)
	// osascript runs an AppleScript, given on stdin, and returns what it printed.
	osascript func(script string) (string, error)
	front     func(app string) // bring a Mac app forward
	// run runs a script on a profile's machine; tty runs one on this terminal and returns when it ends. overtaken,
	// when there is one, is asked once the command runs: true ends it.
	run      func(ctx context.Context, p profile.Profile, script string, args ...string) (string, error)
	tty      func(p profile.Profile, overtaken func() bool, script string, args ...string) error
	procs    func() []proc
	signal   func(pid int, sig syscall.Signal) error
	sleep    func(d time.Duration)
	now      func() time.Time
	has      func(names ...string) bool            // one of these programs is on PATH
	replace  func(argv []string, env []string) int // become another program (exec)
	environ  func() []string
	again    func(args ...string) int // run this iroost with other arguments, and wait
	columns  func() int               // this terminal's width; 0 when it has none
	lines    func() int
	runPanel func(id string) int
	adopter  func() int // the process that takes orphans in
	alive    func(pid int) bool
	forever  func() bool // false ends the viewer's loop: a test's way out
	exit     func(code int)
}

func system(e *cli.Env) *box {
	host := machine.Host{Home: e.Home}
	b := &box{e: e, goos: runtime.GOOS, pid: os.Getpid(), sleep: time.Sleep, now: time.Now, has: onPath,
		signal: syscall.Kill, replace: become, environ: os.Environ, procs: processes, adopter: adopter, alive: running,
		forever: func() bool { return true }, exit: os.Exit}
	saved, _ := os.ReadFile(filepath.Join(e.Paths.Config, "pokemon"))
	b.sizes = settings(e.Getenv, string(saved), onPath)
	b.tmux = func(args ...string) (string, error) { return output(nil, tmuxctl.Argv(e.Getenv, args...)...) }
	b.osascript = func(script string) (string, error) { return output(strings.NewReader(script), "osascript", "-") }
	b.front = func(app string) { _ = exec.Command("open", "-a", app).Run() }
	b.run = func(ctx context.Context, p profile.Profile, script string, args ...string) (string, error) {
		return host.Run(ctx, p, script, args...)
	}
	b.tty = func(p profile.Profile, overtaken func() bool, script string, args ...string) error {
		c := host.TTY(p, script, args...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := c.Start(); err != nil {
			return err
		}
		if overtaken != nil && overtaken() {
			_ = c.Process.Signal(syscall.SIGTERM)
		}
		return c.Wait()
	}
	b.again = func(args ...string) int {
		c := exec.Command(e.Self, args...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		_ = c.Run()
		return c.ProcessState.ExitCode()
	}
	// The terminal's own answer, else the variable a shell set.
	b.columns = func() int {
		w, _ := terminalSize(term.GetSize, os.Stdout, os.Stdin, os.Stderr)
		return or(w, number(e.Getenv("COLUMNS")))
	}
	b.lines = func() int {
		_, h := terminalSize(term.GetSize, os.Stdout, os.Stdin, os.Stderr)
		return or(h, number(e.Getenv("LINES")))
	}
	b.runPanel = func(id string) int {
		getenv := func(k string) string {
			if k == "IROOST_SELF" {
				return e.Self
			}
			return e.Getenv(k)
		}
		return panelcmd.Main([]string{"--id", id}, getenv, e.Stderr)
	}
	return b
}

// terminalSize is the size of the terminal this process is on, asked of each of its streams in turn; 0, 0 when none
// of them is a terminal.
func terminalSize(sizeOf func(fd uintptr) (int, int, error), streams ...*os.File) (width, height int) {
	for _, f := range streams {
		if w, h, err := sizeOf(f.Fd()); err == nil && w > 0 && h > 0 {
			return w, h
		}
	}
	return 0, 0
}

func output(stdin *strings.Reader, argv ...string) (string, error) {
	c := exec.Command(argv[0], argv[1:]...)
	if stdin != nil {
		c.Stdin = stdin
	}
	var out, said bytes.Buffer
	c.Stdout, c.Stderr = &out, &said
	err := c.Run()
	if why := strings.TrimSpace(said.String()); err != nil && why != "" {
		err = errors.New(why) // what the program said went wrong, not only its exit code
	}
	return strings.TrimRight(out.String(), "\n"), err
}

func onPath(names ...string) bool {
	for _, n := range names {
		if _, err := exec.LookPath(n); err == nil {
			return true
		}
	}
	return false
}

func processes() []proc {
	out, _ := output(nil, "ps", "-axo", "pid=,ppid=,command=")
	return parsePs(out)
}

// become replaces this process with argv, as a shell's exec does: the terminal and the signals are the new
// program's. It only returns when the program cannot be started.
func become(argv []string, env []string) int {
	path, err := exec.LookPath(argv[0])
	if err == nil {
		err = syscall.Exec(path, argv, env)
	}
	os.Stderr.WriteString("iroost: " + err.Error() + "\n")
	return 1
}

// ---- a panel's files ------------------------------------------------------------------------------------------------

func (b *box) state(name string) string   { return filepath.Join(b.e.Paths.State, name) }
func (b *box) file(id, ext string) string { return b.state(id + "." + ext) }
func (b *box) read(id, ext string) string { return readFile(b.file(id, ext)) }
func (b *box) write(id, ext, text string) { _ = os.WriteFile(b.file(id, ext), []byte(text), 0o644) }
func (b *box) exists(id, ext string) bool { return exists(b.file(id, ext)) }
func (b *box) remove(id string, exts ...string) {
	for _, ext := range exts {
		_ = os.RemoveAll(b.file(id, ext))
	}
}

func readFile(path string) string {
	text, _ := os.ReadFile(path)
	return strings.TrimRight(string(text), "\n")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// mode is how panel ID and its viewer are laid out: ghostty (a split) or tmux (a layout).
func (b *box) mode(id string) string { return b.read(id, "mode") }

// me is this iroost, as one word of a command line a pane or a hook runs.
func (b *box) me() string { return sh(b.e.Self) }

// ghostty has Ghostty run an AppleScript.
func (b *box) ghostty(body string) (string, error) { return b.osascript(tell(body)) }

// number is s as a count; 0 when it is not one.
func number(s string) int {
	n, _ := strconv.Atoi(s)
	return max(n, 0)
}

// running reports whether a process with that pid runs: it can be signalled, or it is there and another's.
func running(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
