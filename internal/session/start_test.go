package session

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

var machineP = profile.Profile{Name: "mac", Type: profile.Local, Claude: "/b/claude", Agy: "/b/my agy", Opencode: "opencode"}

func TestStartBuildsEachAgentsCommand(t *testing.T) {
	for _, c := range []struct {
		model, prompt string
		args          []string
		agent         string
		first, resume string
	}{
		{"opus", "", nil, "claude",
			"/b/claude --model opus --dangerously-skip-permissions --effort medium --remote-control web" + claudeHooks,
			"/b/claude --model opus --dangerously-skip-permissions --effort medium --remote-control web" + claudeHooks + " --continue"},
		{"sonnet", "fix the bug", []string{"--verbose", "a b"}, "claude",
			"/b/claude --model sonnet --dangerously-skip-permissions --effort medium --remote-control web" + claudeHooks + " --verbose 'a b' 'fix the bug'",
			"/b/claude --model sonnet --dangerously-skip-permissions --effort medium --remote-control web" + claudeHooks + " --verbose 'a b' --continue"},
		{"agy", "", nil, "agy", "'/b/my agy' --dangerously-skip-permissions", "'/b/my agy' --dangerously-skip-permissions --continue"},
		{"agy", "do it", []string{"-x"}, "agy", "'/b/my agy' --dangerously-skip-permissions -x --prompt-interactive 'do it'",
			"'/b/my agy' --dangerously-skip-permissions --continue"},
		{"opencode", "", nil, "opencode", "opencode --auto", "opencode --auto --continue"},
		{"opencode", "do it", []string{"-x"}, "opencode", "opencode --auto -x --prompt 'do it'", "opencode --auto --continue"},
	} {
		cmd, agent := startCommand(machineP, c.model, "web", c.args, c.prompt)
		shown := map[string]string{"claude": "Claude", "agy": "agy", "opencode": "opencode"}[c.agent]
		if agent != c.agent || cmd != keep(shown, c.first, c.resume) {
			t.Errorf("%s %v %q:\n got %s (%s)\nwant %s (%s)", c.model, c.args, c.prompt, cmd, agent, keep(shown, c.first, c.resume), c.agent)
		}
	}
	if cmd, agent := startCommand(machineP, "term", "web", []string{"ignored"}, "ignored"); cmd != "" || agent != "term" {
		t.Errorf("a terminal has no command (tmux starts the machine's shell): %q %s", cmd, agent)
	}
}

func TestStartRefusesWhatTmuxCannotName(t *testing.T) {
	usage := "usage: iroost start PROFILE opus|sonnet|agy|opencode|term NAME [claude, agy or opencode args]"
	for _, c := range []struct{ model, name, want string }{
		{"opus", "web", ""}, {"sonnet", "a-b_c", ""}, {"agy", "x", ""}, {"opencode", "x", ""}, {"term", "x", ""},
		{"haiku", "web", usage}, {"", "web", usage}, {"opus", "", usage},
		{"opus", "a.b", `session names cannot contain ".", ":", "/" or "|"`},
		{"opus", "a:b", `session names cannot contain ".", ":", "/" or "|"`},
		{"opus", "a/b", `session names cannot contain ".", ":", "/" or "|"`},
		{"opus", "a|b", `session names cannot contain ".", ":", "/" or "|"`},
	} {
		if got := startProblem(c.model, c.name); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.model, c.name, got, c.want)
		}
	}
}

// world is a home with one local profile, and a stand-in for tmux first on PATH that records what it is asked: no
// tmux server is ever touched. Its capture-pane shows what a started Claude shows.
func world(t *testing.T, conf string) (e *cli.Env, out *bytes.Buffer, calls func() string) {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	log := filepath.Join(home, "tmux.log")
	must(t, os.MkdirAll(filepath.Join(home, "repos", "web"), 0o755))
	must(t, os.MkdirAll(bin, 0o755))
	must(t, os.WriteFile(filepath.Join(bin, "tmux"), []byte(`#!/bin/sh
for a in "$@"; do printf '[%s]' "$a"; done >>"`+log+`"; echo >>"`+log+`"
case $1 in
  has-session) [ -e "`+home+`/made" ] ;;
  new-session) [ -e "`+home+`/refuse" ] && exit 1; : >"`+home+`/made" ;;
  capture-pane) cat "`+home+`/screen" 2>/dev/null ;;
  display) echo /private/sock ;;
esac
`), 0o755))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("HOME", home)
	paths := profile.Paths{Config: filepath.Join(home, "cfg"), Profiles: filepath.Join(home, "cfg", "profiles"), State: filepath.Join(home, "state")}
	must(t, profile.Save(paths.Profiles, "mac", strings.ReplaceAll(conf, "HOME", home)))
	out = &bytes.Buffer{}
	env := map[string]string{"HOME": home}
	e = &cli.Env{Getenv: func(k string) string { return env[k] }, Stdin: strings.NewReader(""), Stdout: out, Stderr: out,
		Paths: paths, Home: home, Dir: filepath.Join(home, "repos", "web"), Self: "/x/iroost"}
	t.Cleanup(func() { env = nil })
	return e, out, func() string { b, _ := os.ReadFile(log); return string(b) }
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setenv(e *cli.Env, kv ...string) {
	old := e.Getenv
	e.Getenv = func(k string) string {
		for i := 0; i+1 < len(kv); i += 2 {
			if kv[i] == k {
				return kv[i+1]
			}
		}
		return old(k)
	}
}

func TestStartATerminalInTheRepositoryItsNameNames(t *testing.T) {
	e, out, calls := world(t, "type=local\nrepos=HOME/repos\nroot=HOME/repos\n")
	if code := start(e, []string{"mac", "term", "web-pr12"}); code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	want := "starting: web-pr12 on mac\nfolder: " + e.Home + "/repos/web\nstarted\n"
	if out.String() != want {
		t.Fatalf("said\n%s\nwant\n%s", out, want)
	}
	c := calls()
	for _, line := range []string{
		"[new-session][-d][-s][web-pr12][-c][" + e.Home + "/repos/web][-x][200][-y][50]\n", // no command: the machine's shell
		"[set-option][-t][=web-pr12:][set-titles-string][#{session_name}]\n",
		"[set-option][-t][=web-pr12:][@iroost_model][term]\n", "[set-option][-t][=web-pr12:][@iroost_agent][term]\n",
		"[set-option][-t][=web-pr12:][window-size][smallest]\n",
	} {
		if !strings.Contains(c, line) {
			t.Errorf("tmux was not asked: %s\n%s", line, c)
		}
	}
}

func TestStartClaudeInTheFolderAskedForAndReadsItsLink(t *testing.T) {
	e, out, calls := world(t, "type=local\nrepos=HOME/repos\nclaude=/b/claude\n")
	must(t, os.MkdirAll(filepath.Join(e.Home, "else where"), 0o755))
	must(t, os.WriteFile(filepath.Join(e.Home, "screen"), []byte("Remote Control https://claude.ai/code/session_Ab12 ready\n"), 0o644))
	setenv(e, "IROOST_DIR", filepath.Join(e.Home, "else where"), "IROOST_PROMPT", "say 'hi'")
	if code := start(e, []string{"mac", "opus", "web", "--verbose"}); code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	if !strings.Contains(out.String(), "folder: "+e.Home+"/else where\n") ||
		!strings.HasSuffix(out.String(), "remote control: https://claude.ai/code/session_Ab12\n") {
		t.Fatalf("said\n%s", out)
	}
	cmd, _ := startCommand(profile.Profile{Claude: "/b/claude"}, "opus", "web", []string{"--verbose"}, "say 'hi'")
	c := calls()
	if !strings.Contains(c, "[-c]["+e.Home+"/else where][-x][200][-y][50]["+cmd+"]\n") {
		t.Errorf("the session's command is not the one built:\n%s", c)
	}
	if !strings.Contains(c, "[@rc_url][https://claude.ai/code/session_Ab12]") || !strings.Contains(c, "[@iroost_model][opus]") {
		t.Errorf("the link or the model was not kept on the session:\n%s", c)
	}
}

func TestStartSaysWhyItCannotAndFails(t *testing.T) {
	e, out, calls := world(t, "type=local\nrepos=HOME/repos\n")
	if code := start(e, []string{"nope", "term", "x"}); code != 1 || out.String() != "iroost: no profile 'nope' (see: iroost profile list)\n" {
		t.Fatalf("no profile: code %d, said %q", code, out)
	}
	out.Reset()
	if code := start(e, nil); code != 1 || !strings.Contains(out.String(), "no profile ''") {
		t.Fatalf("bare start: code %d, said %q", code, out)
	}
	out.Reset()
	if code := start(e, []string{"mac", "term"}); code != 1 || !strings.Contains(out.String(), "iroost: usage: iroost start PROFILE") {
		t.Fatalf("no name: code %d, said %q", code, out)
	}
	if calls() != "" {
		t.Fatalf("nothing is started before the arguments are right:\n%s", calls())
	}
	out.Reset()
	must(t, os.WriteFile(filepath.Join(e.Home, "refuse"), nil, 0o644))
	if code := start(e, []string{"mac", "term", "x"}); code != 1 || strings.Contains(out.String(), "started") {
		t.Fatalf("tmux refused: code %d, said %q", code, out)
	}
}

func TestStartLeavesARunningSessionAlone(t *testing.T) {
	e, out, calls := world(t, "type=local\nrepos=HOME/repos\n")
	must(t, os.WriteFile(filepath.Join(e.Home, "made"), nil, 0o644))
	if code := start(e, []string{"mac", "term", "web"}); code != 0 || !strings.HasSuffix(out.String(), "already running\n") {
		t.Fatalf("code %d, said %q", code, out)
	}
	if strings.Contains(calls(), "new-session") {
		t.Fatal("a second session was started under the same name")
	}
}

func TestAttachPutsThisTerminalIntoTheSession(t *testing.T) {
	e, out, calls := world(t, "type=local\nrepos=HOME/repos\n")
	if code := attach(e, []string{"mac", "web"}); code != 0 {
		t.Fatalf("code %d: %s", code, out)
	}
	c := calls()
	if !strings.HasSuffix(c, "[attach][-t][=web]\n") || !strings.Contains(c, "[set][-s][set-clipboard][on]\n") {
		t.Fatalf("tmux was asked:\n%s", c)
	}
	if code := attach(e, []string{"mac"}); code != 1 || out.String() != "iroost: usage: iroost attach PROFILE NAME\n" {
		t.Fatalf("no name: code %d, said %q", code, out)
	}
	out.Reset()
	if code := attach(e, []string{"nope", "web"}); code != 1 || !strings.Contains(out.String(), "no profile 'nope'") {
		t.Fatalf("no profile: code %d, said %q", code, out)
	}
}

func TestACommandsExitCodeIsItsOwn(t *testing.T) {
	e, _, _ := world(t, "type=local\nrepos=HOME/repos\n")
	must(t, os.WriteFile(filepath.Join(e.Home, "bin", "tmux"), []byte("#!/bin/sh\n[ \"$1\" = attach ] && exit 7\nexit 0\n"), 0o755))
	if got := attach(e, []string{"mac", "web"}); got != 7 {
		t.Fatalf("code %d, want tmux's 7", got)
	}
	must(t, os.WriteFile(filepath.Join(e.Home, "bin", "tmux"), []byte("#!/bin/sh\n[ \"$1\" = attach ] && kill -9 $$\nexit 0\n"), 0o755))
	if got := attach(e, []string{"mac", "web"}); got != 1 {
		t.Fatalf("code %d for a session that was killed, want 1", got)
	}
	must(t, os.WriteFile(filepath.Join(e.Home, "bin", "tmux"), []byte("#!/bin/sh\n[ \"$1\" = attach ] && exit 1\nexit 0\n"), 0o755))
	if got := attach(e, []string{"mac", "web"}); got != 1 {
		t.Fatalf("code %d, want tmux's 1", got)
	}
	if code(errors.New("could not start")) != 1 || code(nil) != 0 {
		t.Fatal("a command that never ran fails with 1; one that worked, 0")
	}
}
