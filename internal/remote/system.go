package remote

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
)

// Notify shows one alert of the remote (a login, a lockout, why it turned off) on this computer: a title, a
// subtitle, the text, and a group, so a later alert never replaces one of another kind. iroost's command wires the
// notifier in; by itself this package shows nothing.
var Notify = func(title, subtitle, body, group string) {}

// Clip puts text on the clipboard of the computer in front of you: pbcopy, wl-copy, xclip, or the terminal's own
// (OSC 52).
var Clip = func(text string) {
	argv := []string{"pbcopy"}
	switch {
	case onPath("pbcopy"):
	case os.Getenv("WAYLAND_DISPLAY") != "" && onPath("wl-copy"):
		argv = []string{"wl-copy"}
	case os.Getenv("DISPLAY") != "" && onPath("xclip"):
		argv = []string{"xclip", "-selection", "clipboard"}
	default:
		if tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
			fmt.Fprintf(tty, "\x1b]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(text)))
			tty.Close()
		}
		return
	}
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin = strings.NewReader(text)
	_ = c.Run()
}

func onPath(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

// process is a program to leave running after this command ends.
type process struct {
	argv   []string
	stdin  *os.File // nil: /dev/null
	stdout *os.File // nil: with stderr, appended to log
	log    string   // the file its stderr is appended to (truncated first when fresh)
	fresh  bool
}

// system is the computer the remote runs on. Everything that touches a process, Tailscale, tmux or the clock goes
// through its functions, so the rules run in a test with none of them.
type system struct {
	e     *cli.Env
	rdir  string // the remote's folder in the state folder, 0700
	goos  string
	now   func() time.Time
	sleep func(time.Duration)
	// args is a process's full command line; empty when there is none.
	args func(pid int) string
	// signal sends sig to pid; children sends it to pid's children.
	signal   func(pid int, sig syscall.Signal)
	children func(pid int, sig syscall.Signal)
	alive    func(pid int) bool
	// ts runs the Tailscale CLI and returns what it printed; tsOK says whether there is one.
	ts    func(args ...string) ([]byte, error)
	tsOK  func() bool
	tsBin string // its path, for the serve the keeper starts
	// tmux runs tmux on the server that holds iroost's layouts.
	tmux func(args ...string) (string, error)
	has  func(program string) bool
	// start leaves a process running in a session of its own, out of the terminal's: a terminal or panel closing
	// hangs its foreground group up, and ttyd and serve end on SIGHUP even when it is ignored.
	start func(p process) (pid int, err error)
	me    int  // this process
	root  bool // it runs as root

	lock *os.File // held while not nil
}

func newSystem(e *cli.Env) *system {
	// IROOST_TAILSCALE names another Tailscale CLI, taken as it is (a test's stand-in).
	bin := e.Getenv("IROOST_TAILSCALE")
	if bin == "" {
		bin = tailscaleBin(exec.LookPath, head2, executable)
	}
	socket := orDefault(e.Getenv("IROOST_TMUX_SOCKET"), "iroost")
	return &system{e: e, rdir: filepath.Join(e.Paths.State, "remote"), goos: runtime.GOOS, now: time.Now, sleep: time.Sleep,
		args: psArgs, me: os.Getpid(), root: os.Geteuid() == 0, tsBin: bin,
		signal: func(pid int, sig syscall.Signal) { _ = syscall.Kill(pid, sig) },
		children: func(pid int, sig syscall.Signal) {
			_ = exec.Command("pkill", "-"+strconv.Itoa(int(sig)), "-P", strconv.Itoa(pid)).Run()
		},
		alive: func(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil },
		ts:    func(args ...string) ([]byte, error) { return exec.Command(bin, args...).Output() },
		tsOK:  func() bool { return executable(bin) },
		tmux: func(args ...string) (string, error) {
			out, err := exec.Command("tmux", append([]string{"-L", socket}, args...)...).Output()
			return string(out), err
		},
		has: onPath, start: start}
}

// head2 is a file's first two bytes.
func head2(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, 2)
	n, _ := io.ReadFull(f, b)
	return string(b[:n])
}

func executable(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir() && fi.Mode().Perm()&0o111 != 0
}

func psArgs(pid int) string {
	out, err := exec.Command("ps", "-ww", "-o", "args=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), " \n")
}

func start(p process) (int, error) {
	c := exec.Command(p.argv[0], p.argv[1:]...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	c.Stdin = p.stdin // nil: /dev/null
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if p.fresh {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	log, err := os.OpenFile(p.log, flags, 0o600)
	if err != nil {
		return 0, err
	}
	defer log.Close()
	c.Stdout, c.Stderr = log, log
	if p.stdout != nil {
		c.Stdout = p.stdout
	}
	if err := c.Start(); err != nil {
		return 0, err
	}
	go func() { _ = c.Wait() }() // reaped when it ends while this command still runs, so "is it alive" stays true
	return c.Process.Pid, nil
}

func (s *system) file(name string) string { return filepath.Join(s.rdir, name) }

func (s *system) read(name string) string {
	data, _ := os.ReadFile(s.file(name))
	return strings.TrimSpace(string(data))
}

func (s *system) remove(names ...string) {
	for _, n := range names {
		_ = os.Remove(s.file(n))
	}
}

// ours: pid (as the session file keeps it) is still this remote's what.
func (s *system) ours(pid, what, uuid string) bool {
	n, err := strconv.Atoi(pid)
	return err == nil && n >= 1 && ours(s.args(n), what, uuid)
}

// stop ends pid while it is still this remote's what: TERM (INT for serve, with its children: the Tailscale client
// only ends its foreground session, and so drops the path, on SIGINT), then KILL after 5 s.
func (s *system) stop(pid, what, uuid string) {
	if !s.ours(pid, what, uuid) {
		return
	}
	n, _ := strconv.Atoi(pid)
	sig := syscall.SIGTERM
	if what == "serve" {
		sig = syscall.SIGINT
		s.children(n, sig)
	}
	s.signal(n, sig)
	for i := 0; i < 50; i++ {
		if !s.ours(pid, what, uuid) {
			return
		}
		s.sleep(100 * time.Millisecond)
	}
	if s.ours(pid, what, uuid) {
		s.children(n, syscall.SIGKILL)
		s.signal(n, syscall.SIGKILL)
	}
}

func (s *system) serveStatus() []byte {
	if !s.tsOK() {
		return nil
	}
	out, err := s.ts("serve", "status", "--json")
	if err != nil {
		return nil
	}
	return out
}

func (s *system) funnel(host string) tri { return funnelOn(s.serveStatus(), host) }

// published: the tailnet routes /uuid. Without a Tailscale to ask, it does not.
func (s *system) published(uuid string) tri {
	if !s.tsOK() {
		return no
	}
	return publishedIn(s.serveStatus(), uuid)
}

// browsers counts the browsers' layouts (tmux sessions marked @iroost_remote UUID) that are open; with end, it
// ends them too.
func (s *system) browsers(uuid string, end bool) int {
	out, _ := s.tmux("list-sessions", "-F", "#{session_name} #{@iroost_remote}")
	n := 0
	for _, line := range strings.Split(out, "\n") {
		name, mark, _ := strings.Cut(line, " ")
		if mark != uuid || uuid == "" {
			continue
		}
		n++
		if end {
			_, _ = s.tmux("kill-session", "-t", "="+name)
		}
	}
	return n
}

// audit reads the audit trail's complete lines after pos.
func (s *system) audit(pos int64) ([]string, int64) {
	data, _ := os.ReadFile(s.file("audit.log"))
	return auditAfter(data, pos)
}

// acquire takes the remote's lock: one remote change at a time across processes (on, off, rotate, and live's
// cleanup, which would otherwise take a rotate's gap, its old gateway gone, for a dead remote). Held until this
// process exits or release. Waits up to 30 s.
func (s *system) acquire() error {
	if s.lock != nil {
		return nil
	}
	fail := fmt.Errorf("another iroost remote command is still running after 30 s (or %s cannot be locked)", s.file("lock"))
	if os.MkdirAll(s.rdir, 0o700) != nil || os.Chmod(s.rdir, 0o700) != nil {
		return fail
	}
	f, err := os.OpenFile(s.file("lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return fail
	}
	for i := 0; i < 300; i++ {
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			s.lock = f
			return nil
		}
		s.sleep(100 * time.Millisecond)
	}
	f.Close()
	return fail
}

func (s *system) release() {
	if s.lock != nil {
		s.lock.Close()
		s.lock = nil
	}
}

// globIn lists the names in dir that match pattern.
func globIn(dir, pattern string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, pattern))
	for i, p := range paths {
		paths[i] = filepath.Base(p)
	}
	return paths, err
}
