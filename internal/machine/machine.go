// Package machine runs a POSIX sh script on a profile's machine: this computer, or another over SSH. It is the
// zsh tool's `on`: the same sh call, the same shared SSH connection per machine.
package machine

import (
	"bytes"
	"context"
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
	argv := []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-o", "ControlMaster=auto",
		"-o", "ControlPath=" + filepath.Join(home, ".ssh", "cm", "iroost-%C"), "-o", "ControlPersist=10m"}
	if p.Key != "" {
		argv = append(argv, "-i", p.Key)
	}
	if p.Port != "" {
		argv = append(argv, "-p", p.Port)
	}
	remote := "sh -c " + quote(script) + " sh"
	for _, a := range args {
		remote += " " + quote(a)
	}
	// "--" ends the options: a host the profile spells "-oProxyCommand=..." is a host name, never an ssh option.
	return append(argv, "--", p.Host, remote)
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
	return cmd.Run()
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
