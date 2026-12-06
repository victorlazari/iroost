package splash

import (
	"context"
	"io"
	"math/rand/v2"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

// on: the splash plays on a terminal, unless IROOST_SPLASH=0.
func on(getenv func(string) string, tty bool) bool { return tty && getenv("IROOST_SPLASH") != "0" }

// seconds reads IROOST_SPLASH_SECONDS: the splash's length, 5 unless it is a number above 0.
func seconds(setting string) float64 {
	if n, err := strconv.ParseFloat(setting, 64); err == nil && n > 0 {
		return n
	}
	return 5
}

// mode is what `iroost splash [--MODE]` asks for: open (the machines are checked), or install.
func mode(args []string) string {
	if len(args) == 0 {
		return "open"
	}
	return strings.TrimPrefix(args[0], "--")
}

// answer reads what a machine printed: "SESSIONS REPOS". Nothing: it could not be reached.
func answer(out string, _ error) reach {
	f := strings.Fields(out)
	if len(f) == 0 {
		return reach{}
	}
	f = append(f, "0")
	s, _ := strconv.Atoi(f[0])
	r, _ := strconv.Atoi(f[1])
	return reach{ok: true, sessions: s, repos: r}
}

// machines is the real work behind the log: every profile is asked at once (this also opens the SSH connections
// the panel then reuses).
type machines struct {
	sync.Mutex
	res  map[string]reach
	left int
}

// askLimit is how long a machine has to answer.
const askLimit = 15 * time.Second

// runner runs a script on a profile's machine.
type runner func(ctx context.Context, p profile.Profile, script string, args ...string) (string, error)

func (m *machines) ask(e *cli.Env, names []string, run runner) {
	m.res, m.left = map[string]reach{}, len(names)
	// Not tied to the splash's end: a machine still connecting when a key skips it goes on connecting.
	ctx, cancel := context.WithTimeout(context.Background(), askLimit)
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := reach{}
			if p, err := profile.Load(e.Paths.Profiles, name, e.Home); err == nil {
				r = answer(run(ctx, p, scripts.Exp+scripts.Splash, p.Repos, p.Only))
			}
			m.Lock()
			m.res[name] = r
			m.left--
			m.Unlock()
		}()
	}
	go func() { wg.Wait(); cancel() }()
}

func (m *machines) results() (map[string]reach, bool) {
	m.Lock()
	defer m.Unlock()
	res := make(map[string]reach, len(m.res))
	for k, v := range m.res {
		res[k] = v
	}
	return res, m.left == 0
}

// tty is the real terminal: keys from in (when it is one), frames to out.
type tty struct {
	in, out *os.File
	keys    bool
}

func (t tty) Size() (rows, cols int) { return size(term.GetSize(t.out.Fd())) }

// size is the terminal's rows and columns, 24 by 80 when it does not say.
func size(cols, rows int, err error) (int, int) {
	if err != nil || rows <= 0 || cols <= 0 {
		return 24, 80
	}
	return rows, cols
}

const frameTime = 45 * time.Millisecond

func (t tty) Key() bool {
	if !t.keys {
		time.Sleep(frameTime)
		return false
	}
	fds := []unix.PollFd{{Fd: int32(t.in.Fd()), Events: unix.POLLIN}}
	if n, err := unix.Poll(fds, int(frameTime.Milliseconds())); err != nil || n == 0 {
		return false
	}
	_, _ = t.in.Read(make([]byte, 64)) // the key, and the rest of it when it is an escape sequence
	return true
}

func (t tty) Write(text string) { _, _ = t.out.WriteString(text) }

// start is the first frame's facts, with every machine of an `open` asked.
func start(e *cli.Env, mode string, run runner) (view, *machines) {
	names := profile.Names(e.Paths.Profiles, profile.LoadLayout(e.Paths.Layout()))
	m := &machines{}
	if mode == "open" {
		m.ask(e, names, run)
	}
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	return view{dur: seconds(e.Getenv("IROOST_SPLASH_SECONDS")), mode: mode, names: names, version: e.Version, host: host,
		arch: runtime.GOARCH, runtime: runtime.Version(), picks: [2]string{fun[rand.IntN(len(fun))], fun[rand.IntN(len(fun))]},
		random: rand.IntN}, m
}

// keys makes in give each key as it is pressed, unechoed, when it is a terminal; restore puts it back.
func keys(in io.Reader) (f *os.File, restore func()) {
	f, _ = in.(*os.File)
	state, err := term.MakeRaw(f.Fd())
	if err != nil { // not a file, or not a terminal
		return nil, func() {}
	}
	return f, func() { _ = term.Restore(f.Fd(), state) }
}

// Play shows the splash on e's terminal and returns when it is over. Nothing when IROOST_SPLASH=0 or e's output is
// not a terminal.
func Play(e *cli.Env, mode string) {
	out, isFile := e.Stdout.(*os.File)
	if !on(e.Getenv, isFile && term.IsTerminal(out.Fd())) {
		return
	}
	v, m := start(e, mode, machine.Host{Home: e.Home}.Run)
	in, restore := keys(e.Stdin)
	defer restore()
	began := time.Now()
	loop(v, tty{in: in, out: out, keys: in != nil}, func() float64 { return time.Since(began).Seconds() }, m.results)
}

// Verbs is `iroost splash [--MODE]`.
func Verbs() map[string]cli.Verb {
	return map[string]cli.Verb{"splash": func(e *cli.Env, args []string) int { Play(e, mode(args)); return 0 }}
}
