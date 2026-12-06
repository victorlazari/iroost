// Package machine runs a POSIX sh script on a profile's machine: this computer, or another over SSH. It is the
// zsh tool's `on`: the same sh call, the same shared SSH connection per machine.
package machine

import (
	"bytes"
	"context"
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

// Argv is the command that runs script with args on the profile's machine.
func Argv(p profile.Profile, home, script string, args ...string) []string {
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
	return append(argv, p.Host, remote)
}

// TTYArgv is Argv for a script that needs a terminal (tmux attach): over SSH it asks for one.
func TTYArgv(p profile.Profile, home, script string, args ...string) []string {
	argv := Argv(p, home, script, args...)
	if p.Type == profile.Local {
		return argv
	}
	n := len(argv) - 2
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
	argv := Argv(p, h.Home, script, args...)
	if p.Type == profile.SSH {
		_ = os.MkdirAll(filepath.Join(h.Home, ".ssh", "cm"), 0o700)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = withoutTmux(os.Environ())
	var out bytes.Buffer
	cmd.Stdout = &out
	// Its own process group: a timeout ends the pipelines the script started too, not only its shell.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	return out.String(), err
}

func withoutTmux(env []string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "TMUX=") && !strings.HasPrefix(kv, "TMUX_PANE=") {
			out = append(out, kv)
		}
	}
	return out
}
