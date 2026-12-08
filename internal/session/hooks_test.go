package session

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type hookFile struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

// tmuxOf is a tmux of this test's own: a stand-in first on PATH that keeps every call on a socket in a temporary
// folder (never the default server, never the socket named iroost).
func tmuxOf(t *testing.T) (env []string, tm func(args ...string) string) {
	t.Helper()
	real, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("needs tmux")
	}
	dir, err := os.MkdirTemp("/tmp", "irs") // short: a socket's path has a length limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	stand := "#!/bin/sh\nexec '" + real + "' -S '" + filepath.Join(dir, "t.sock") + "' -f /dev/null \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(stand), 0o755); err != nil {
		t.Fatal(err)
	}
	env = []string{"PATH=" + dir + ":/usr/bin:/bin", "HOME=" + dir, "LANG=C.UTF-8"}
	tm = func(args ...string) string {
		c := exec.Command(filepath.Join(dir, "tmux"), args...)
		c.Env = env
		out, err := c.CombinedOutput()
		if err != nil && args[0] != "kill-server" {
			t.Logf("tmux %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() { tm("kill-server") })
	return env, tm
}

func TestClaudeHooksSetTheSessionsStateOnTheMachinesOwnTmux(t *testing.T) {
	var f hookFile
	if err := json.Unmarshal([]byte(hookSettings), &f); err != nil {
		t.Fatalf("the --settings JSON does not parse: %v", err)
	}
	env, tm := tmuxOf(t)
	tm("new-session", "-d", "-s", "web", "/bin/sh", "-c", "sleep 60")
	tm("new-session", "-d", "-s", "other", "/bin/sh", "-c", "sleep 60")
	pane := tm("list-panes", "-t", "=web:", "-F", "#{pane_id}")
	for event, want := range map[string]string{"UserPromptSubmit": "work", "PostToolUse": "work", "Notification": "wait", "Stop": "idle"} {
		if len(f.Hooks[event]) != 1 || len(f.Hooks[event][0].Hooks) != 1 || f.Hooks[event][0].Hooks[0].Type != "command" {
			t.Fatalf("%s: want one command hook, got %+v", event, f.Hooks[event])
		}
		c := exec.Command("/bin/sh", "-c", f.Hooks[event][0].Hooks[0].Command)
		c.Env = append(env, "TMUX_PANE="+pane)
		if out, err := c.CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("%s hook: %v %q (a hook must never fail or speak)", event, err, out)
		}
		if got := tm("show-options", "-qv", "-t", "=web:", "@iroost_state"); got != want {
			t.Errorf("%s: @iroost_state = %q, want %q", event, got, want)
		}
		if got := tm("show-options", "-qv", "-t", "=other:", "@iroost_state"); got != "" {
			t.Errorf("%s touched another session: %q", event, got)
		}
	}
	// Outside tmux (no pane) a hook does nothing and does not fail.
	c := exec.Command("/bin/sh", "-c", f.Hooks["Stop"][0].Hooks[0].Command)
	c.Env = env
	if out, err := c.CombinedOutput(); err != nil || len(out) != 0 {
		t.Errorf("outside tmux: %v %q", err, out)
	}
}

func TestOnlyClaudeCarriesTheHooks(t *testing.T) {
	cmd, _ := startCommand(machineP, "opus", "web", nil, "")
	if !strings.Contains(cmd, "--settings "+quote(hookSettings)) {
		t.Errorf("claude's session has no hooks: %s", cmd)
	}
	for _, m := range []string{"agy", "opencode"} {
		if cmd, _ := startCommand(machineP, m, "web", nil, ""); strings.Contains(cmd, "--settings") {
			t.Errorf("%s got Claude's hooks: %s", m, cmd)
		}
	}
	if got := (options{}).command("/b/x", "web", nil); !strings.Contains(got, "--settings "+quote(hookSettings)) {
		t.Errorf("run's claude session has no hooks: %s", got)
	}
	if got := (options{agy: true}).command("/b/x", "web", nil); strings.Contains(got, "--settings") {
		t.Errorf("run's agy got the hooks: %s", got)
	}
	if argv := (options{}).plainArgv("/b/x", nil); strings.Contains(strings.Join(argv, " "), "--settings") {
		t.Errorf("a plain run has no tmux session to mark: %v", argv)
	}
}
