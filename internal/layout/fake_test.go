package layout

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

// world is a box whose hands record what they were asked and answer from tables.
type world struct {
	*box
	t       *testing.T
	out     *bytes.Buffer
	errs    *bytes.Buffer
	calls   []string          // tmux commands, words joined by spaces
	answers map[string]string // a tmux command containing the key prints the value
	refuse  []string          // a tmux command containing one of these fails
	scripts []string          // AppleScripts run
	osaOut  []string          // their answers, in turn; the last one repeats
	osaErr  error
	killed  []string // "PID SIGNAL"
	slept   time.Duration
	again   [][]string
	ps      []proc
	became  []string // the program this one was replaced with
	env     []string
	fronted []string // the Mac apps brought forward
}

func fake(t *testing.T, kv ...string) *world {
	t.Helper()
	dir := t.TempDir()
	w := &world{t: t, out: &bytes.Buffer{}, errs: &bytes.Buffer{}, answers: map[string]string{}}
	paths := profile.Paths{Config: filepath.Join(dir, "config"), Profiles: filepath.Join(dir, "config", "profiles"),
		State: filepath.Join(dir, "state")}
	for _, d := range []string{paths.Profiles, paths.State} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := &cli.Env{Getenv: env(kv...), Stdout: w.out, Stderr: w.errs, Paths: paths, Home: dir, Self: "/opt/iroost"}
	w.box = &box{e: e, sizes: sizes{panelW: 56, narrow: 86}, goos: "linux", pid: 4242, now: time.Now,
		has: func(...string) bool { return false }, adopter: func() int { return 1 }, alive: func(int) bool { return true }}
	w.box.tmux = func(args ...string) (string, error) {
		line := strings.Join(args, " ")
		w.calls = append(w.calls, line)
		for _, r := range w.refuse {
			if strings.Contains(line, r) {
				return "", os.ErrInvalid
			}
		}
		for k, v := range w.answers {
			if strings.Contains(line, k) {
				return v, nil
			}
		}
		return "", nil
	}
	w.box.osascript = func(script string) (string, error) {
		w.scripts = append(w.scripts, script)
		if len(w.osaOut) == 0 {
			return "", w.osaErr
		}
		out := w.osaOut[0]
		if len(w.osaOut) > 1 {
			w.osaOut = w.osaOut[1:]
		}
		return out, w.osaErr
	}
	w.box.front = func(app string) { w.fronted = append(w.fronted, app) }
	w.box.signal = func(pid int, sig syscall.Signal) error {
		w.killed = append(w.killed, strconv.Itoa(pid)+" "+sig.String())
		return nil
	}
	w.box.sleep = func(d time.Duration) { w.slept += d }
	w.box.procs = func() []proc { return w.ps }
	w.box.again = func(args ...string) int { w.again = append(w.again, args); return 0 }
	w.box.replace = func(argv, env []string) int { w.became, w.env = argv, env; return 0 }
	w.box.environ = func() []string { return []string{"TMUX=/outer,1,1", "KEEP=1"} }
	w.box.columns = func() int { return 0 }
	w.box.lines = func() int { return 0 }
	return w
}

// ran reports whether a tmux command containing every one of parts was run.
func (w *world) ran(parts ...string) bool {
next:
	for _, c := range w.calls {
		for _, p := range parts {
			if !strings.Contains(c, p) {
				continue next
			}
		}
		return true
	}
	return false
}

func (w *world) mustRun(parts ...string) {
	w.t.Helper()
	if !w.ran(parts...) {
		w.t.Errorf("no tmux command with %q in:\n%s", parts, strings.Join(w.calls, "\n"))
	}
}

func (w *world) mustNotRun(parts ...string) {
	w.t.Helper()
	if w.ran(parts...) {
		w.t.Errorf("a tmux command with %q was run:\n%s", parts, strings.Join(w.calls, "\n"))
	}
}

func (w *world) profile(name, body string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.e.Paths.Profiles, name+".conf"), []byte(body), 0o600); err != nil {
		w.t.Fatal(err)
	}
}
