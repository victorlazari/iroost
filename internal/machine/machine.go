// Package machine runs a POSIX sh script on a profile's machine: this computer, or another over SSH. It is the
// zsh tool's `on`: the same sh call, the same shared SSH connection per machine.
package machine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
)

// Host runs scripts for the person whose home folder is Home (where the shared SSH connections live).
type Host struct{ Home string }

// extraDirs are where Homebrew puts tmux. A panel opened from Finder, a launcher or an SSH command has a PATH
// without them, and a non-interactive sh never reads the profile that would add them.
var extraDirs = []string{"/opt/homebrew/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin"}

// UseExtraDirs replaces the directories Extend and the scripts add, and returns what puts them back: a test's way
// to stand in for a computer with or without Homebrew.
func UseExtraDirs(dirs ...string) (restore func()) {
	old := extraDirs
	extraDirs = dirs
	return func() { extraDirs = old }
}

// defaultPath is what a shell searches when it has been given no PATH.
const defaultPath = "/usr/bin:/bin"

// Extend is path with extraDirs after it, so a tmux the person already has on PATH still wins. An empty path is the
// default one, never "." (an empty entry).
func Extend(path string) string {
	if path == "" {
		path = defaultPath
	}
	return strings.Join(append([]string{path}, extraDirs...), ":")
}

// withPath makes script run with Extend's PATH. The script ends the assignment itself: the shell reads the value
// of $PATH on the machine that runs it, which over SSH is not this one.
func withPath(script string) string {
	if len(extraDirs) == 0 {
		return script
	}
	return `PATH="${PATH:-` + defaultPath + `}:` + strings.Join(extraDirs, ":") + `"; export PATH; ` + script
}

// Argv is the command that runs script with args on the profile's machine.
func Argv(p profile.Profile, home, script string, args ...string) []string {
	script = withPath(script)
	if p.Type == profile.Local {
		return append([]string{"sh", "-c", script, "sh"}, args...)
	}
	// One shared connection per machine keeps refreshes and switches fast.
	// ConnectTimeout covers only connecting: the keepalives are what end a connection whose link died, and every
	// command waiting on it.
	argv := []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-o", "ServerAliveInterval=5",
		"-o", "ServerAliveCountMax=3", "-o", "ControlMaster=auto", "-o", controlPath(home), "-o", "ControlPersist=10m"}
	argv = append(argv, identity(p)...)
	remote := "sh -c " + quote(script) + " sh"
	for _, a := range args {
		remote += " " + quote(a)
	}
	// "--" ends the options: a host the profile spells "-oProxyCommand=..." is a host name, never an ssh option.
	return append(argv, "--", p.Host, remote)
}

// controlPath is the option that names the shared connection to a machine.
func controlPath(home string) string {
	return "ControlPath=" + filepath.Join(home, ".ssh", "cm", "iroost-%C")
}

// identity is the profile's key and port as ssh takes them.
func identity(p profile.Profile) (argv []string) {
	if p.Key != "" {
		argv = append(argv, "-i", p.Key)
	}
	if p.Port != "" {
		argv = append(argv, "-p", p.Port)
	}
	return argv
}

// controlArgv asks the shared connection to the profile's machine to do op (ssh -O).
func controlArgv(p profile.Profile, home, op string) []string {
	argv := append([]string{"ssh", "-o", controlPath(home)}, identity(p)...)
	return append(argv, "-O", op, "--", p.Host)
}

// UnstickWithin is how long a machine has to answer Unstick's question.
var UnstickWithin = 4 * time.Second

// Unstick closes the shared connection to the profile's machine when nothing comes back through it: a connection
// made without keepalives never ends by itself. It is for after a command that ran out of time; a machine that
// answers anything now, a failure included, keeps its connection. It reports whether it closed it.
func (h Host) Unstick(ctx context.Context, p profile.Profile) (closed bool) {
	if p.Type != profile.SSH {
		return false
	}
	asked, cancel := context.WithTimeout(ctx, UnstickWithin)
	defer cancel()
	if _, err := h.Run(asked, p, "true"); !errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	told, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	argv := controlArgv(p, h.Home, "exit")
	_ = exec.CommandContext(told, argv[0], argv[1:]...).Run()
	return true
}

type startedKey struct{}

// WhenStarted has a Run under the returned context call started once its command runs: from then on the process is
// there to be found and ended.
func WhenStarted(ctx context.Context, started func()) context.Context {
	return context.WithValue(ctx, startedKey{}, started)
}

// Started calls what WhenStarted left in ctx. A stand-in for Run calls it as Run does.
func Started(ctx context.Context) {
	if started, ok := ctx.Value(startedKey{}).(func()); ok {
		started()
	}
}

// TTYArgv is Argv for a script that needs a terminal (tmux attach): over SSH it asks for one.
func TTYArgv(p profile.Profile, home, script string, args ...string) []string {
	argv := Argv(p, home, script, args...)
	if p.Type == profile.Local {
		return argv
	}
	n := len(argv) - 3
	return append(append(append([]string{}, argv[:n]...), "-t"), argv[n:]...)
}

// TTY is the command that runs script on the profile's machine on this terminal. The machine may not know this
// terminal's TERM (xterm-ghostty, say), and tmux needs one it knows. The caller sets its streams and runs it.
func (h Host) TTY(p profile.Profile, script string, args ...string) *exec.Cmd {
	argv := TTYArgv(p, h.Home, script, args...)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = withoutTmux(os.Environ())
	if p.Type == profile.SSH {
		_ = os.MkdirAll(filepath.Join(h.Home, ".ssh", "cm"), 0o700)
		cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	}
	return cmd
}

// quote makes s one word for the remote shell.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Run runs script on the profile's machine and returns what it printed. When ctx ends first, the script and
// everything it started are killed. A local script never sees the tmux this process may be running in: it asks the
// machine's own default server.
func (h Host) Run(ctx context.Context, p profile.Profile, script string, args ...string) (string, error) {
	out, _, err := h.Both(ctx, p, script, args...)
	return out, err
}

// Both is Run that also returns what the script, or ssh itself, said on stderr: why a machine cannot be reached.
func (h Host) Both(ctx context.Context, p profile.Profile, script string, args ...string) (out, errs string, err error) {
	var o, e bytes.Buffer
	err = h.Exec(ctx, p, &o, &e, script, args...)
	return o.String(), e.String(), err
}

// Exec is Run that writes what the script says as it says it: a script that takes seconds is read while it works.
// When ctx ended first, the error is ctx's too (errors.Is).
func (h Host) Exec(ctx context.Context, p profile.Profile, stdout, stderr io.Writer, script string, args ...string) error {
	argv := Argv(p, h.Home, script, args...)
	h.shared(p)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = withoutTmux(os.Environ())
	cmd.Stdout, cmd.Stderr = stdout, stderr
	// Its own process group: a timeout ends the pipelines the script started too, not only its shell.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return err
	}
	Started(ctx)
	err := cmd.Wait()
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("%w: %w", ctx.Err(), err)
	}
	return err
}

// shared makes the folder the shared SSH connections live in.
func (h Host) shared(p profile.Profile) {
	if p.Type == profile.SSH {
		_ = os.MkdirAll(filepath.Join(h.Home, ".ssh", "cm"), 0o700)
	}
}

// ttyEnv: no tmux of the caller's, and over SSH a TERM the machine knows (it may not know xterm-ghostty, say; tmux
// needs one it does).
func ttyEnv(p profile.Profile, env []string) []string {
	env = withoutTmux(env)
	if p.Type == profile.Local {
		return env
	}
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "TERM=") {
			out = append(out, kv)
		}
	}
	return append(out, "TERM=xterm-256color")
}

// RunTTY runs script on the profile's machine with this process's terminal, and returns when it ends.
func (h Host) RunTTY(p profile.Profile, script string, args ...string) error {
	argv := TTYArgv(p, h.Home, script, args...)
	h.shared(p)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = ttyEnv(p, os.Environ())
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// UnknownHost reports whether what ssh said means this computer has never met that machine: its host key is not
// known, and BatchMode cannot ask. That is not a machine that is down: one `ssh` by hand, answered yes, fixes it.
func UnknownHost(stderr string) bool { return strings.Contains(stderr, "Host key verification failed") }

func withoutTmux(env []string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "TMUX=") && !strings.HasPrefix(kv, "TMUX_PANE=") {
			out = append(out, kv)
		}
	}
	return out
}
