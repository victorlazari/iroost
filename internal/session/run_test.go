package session

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/cli"
)

func TestRunReadsItsOwnOptionsAndLeavesTheAgentsAlone(t *testing.T) {
	for _, c := range []struct {
		args []string
		want options
		rest []string
	}{
		{nil, options{}, nil},
		{[]string{"--model", "opus", "--effort", "high", "--name", "n", "fix", "--model", "x"}, options{model: "opus", effort: "high", name: "n"},
			[]string{"fix", "--model", "x"}},
		{[]string{"--agy", "-p", "hi"}, options{agy: true}, []string{"-p", "hi"}},
		{[]string{"--opencode", "--", "--agy"}, options{opencode: true}, []string{"--agy"}},
		{[]string{"-p", "--agy"}, options{}, []string{"-p", "--agy"}},
		{[]string{"--model"}, options{}, nil},
		{[]string{"--agy"}, options{agy: true}, nil},
		{[]string{"fix"}, options{}, []string{"fix"}},
	} {
		o, rest := parse(c.args)
		if o != c.want || !reflect.DeepEqual(rest, c.rest) {
			t.Errorf("%v: %+v %v, want %+v %v", c.args, o, rest, c.want, c.rest)
		}
	}
}

func TestRunRefusesClaudesOptionsForAnotherAgent(t *testing.T) {
	for _, c := range []struct {
		o    options
		want string
	}{
		{options{}, ""}, {options{model: "opus", effort: "high"}, ""}, {options{agy: true}, ""}, {options{opencode: true}, ""},
		{options{agy: true, opencode: true}, "run: choose either --agy or --opencode"},
		{options{opencode: true, model: "x"}, "run --opencode: --model is for Claude"},
		{options{opencode: true, effort: "x"}, "run --opencode: --effort is for Claude"},
		{options{agy: true, model: "x"}, "run --agy: --model is for Claude"},
		{options{agy: true, effort: "x"}, "run --agy: --effort is for Claude"},
	} {
		if got := c.o.problem(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.o, got, c.want)
		}
	}
}

func TestWhatIsNotAConversationRunsPlain(t *testing.T) {
	dirs := func(p string) bool { return p == "src" }
	for _, c := range []struct {
		name string
		o    options
		rest []string
		want bool
	}{
		{"claude, a conversation", options{}, []string{"fix it"}, false},
		{"claude -p", options{}, []string{"-p", "hi"}, true},
		{"claude --print=x", options{}, []string{"--print=json"}, true},
		{"claude --print", options{}, []string{"--print"}, true},
		{"claude --version", options{}, []string{"--version"}, true},
		{"claude -v", options{}, []string{"-v"}, true},
		{"claude -h", options{}, []string{"-h"}, true},
		{"claude --help", options{}, []string{"--help"}, true},
		{"claude, a word is a prompt", options{}, []string{"mcp"}, false},
		{"agy, a conversation", options{agy: true}, []string{"Fix it"}, false},
		{"agy --prompt", options{agy: true}, []string{"--prompt", "x"}, true},
		{"agy --prompt=x", options{agy: true}, []string{"--prompt=x"}, true},
		{"agy -p", options{agy: true}, []string{"-p"}, true},
		{"agy --print", options{agy: true}, []string{"--print"}, true},
		{"agy mcp", options{agy: true}, []string{"mcp", "list"}, true},
		{"agy update", options{agy: true}, []string{"update"}, true},
		{"agy, a subcommand later is a word", options{agy: true}, []string{"fix", "mcp"}, false},
		{"agy --help", options{agy: true}, []string{"--help"}, true},
		{"opencode, a conversation", options{opencode: true}, nil, false},
		{"opencode run", options{opencode: true}, []string{"run", "x"}, true},
		{"opencode a folder", options{opencode: true}, []string{"src"}, false},
		{"opencode a path", options{opencode: true}, []string{"a/b"}, false},
		{"opencode Capital", options{opencode: true}, []string{"Fix"}, false},
		{"opencode --version", options{opencode: true}, []string{"--version"}, true},
		{"opencode -p is its own", options{opencode: true}, []string{"-p"}, false},
	} {
		if got := c.o.plain(c.rest, dirs); got != c.want {
			t.Errorf("%s: plain %v, want %v", c.name, got, c.want)
		}
	}
}

func TestThePlainCommandOfEachAgent(t *testing.T) {
	for _, c := range []struct {
		o    options
		want string
	}{
		{options{}, "/b/x --dangerously-skip-permissions --effort medium -p hi"},
		{options{model: "opus", effort: "high"}, "/b/x --model opus --dangerously-skip-permissions --effort high -p hi"},
		{options{agy: true}, "/b/x --dangerously-skip-permissions -p hi"},
		{options{opencode: true}, "/b/x -p hi"},
	} {
		if got := strings.Join(c.o.plainArgv("/b/x", []string{"-p", "hi"}), " "); got != c.want {
			t.Errorf("%+v: %s, want %s", c.o, got, c.want)
		}
	}
}

func TestTheSessionsCommandOfEachAgent(t *testing.T) {
	rest := []string{"fix it"}
	for _, c := range []struct {
		o    options
		want string
	}{
		{options{}, keep("Claude", "/b/x --dangerously-skip-permissions --effort medium --remote-control web"+claudeHooks+" 'fix it'",
			"/b/x --dangerously-skip-permissions --effort medium --remote-control web"+claudeHooks+" --continue")},
		{options{model: "claude-opus-4-5", effort: "high"},
			keep("Claude", "/b/x --model claude-opus-4-5 --dangerously-skip-permissions --effort high --remote-control web"+claudeHooks+" 'fix it'",
				"/b/x --model claude-opus-4-5 --dangerously-skip-permissions --effort high --remote-control web"+claudeHooks+" --continue")},
		{options{agy: true}, keep("agy", "/b/x --dangerously-skip-permissions 'fix it'", "/b/x --dangerously-skip-permissions --continue")},
		{options{opencode: true}, keep("opencode", "/b/x --auto 'fix it'", "/b/x --auto --continue")},
	} {
		if got := c.o.command("/b/x", "web", rest); got != c.want {
			t.Errorf("%+v:\n got %s\nwant %s", c.o, got, c.want)
		}
	}
}

func TestEachAgentIsFoundOnThePathOrWhereItsInstallerPutsIt(t *testing.T) {
	none := func(string) (string, error) { return "", errors.New("not found") }
	path := func(n string) (string, error) { return "/usr/bin/" + n, nil }
	for _, c := range []struct {
		o          options
		found, not string
	}{
		{options{}, "/usr/bin/claude", "/h/.local/bin/claude"},
		{options{agy: true}, "/usr/bin/agy", "/h/.local/bin/agy"},
		{options{opencode: true}, "/usr/bin/opencode", "/h/.opencode/bin/opencode"},
	} {
		if got := c.o.program(path, "/h"); got != c.found {
			t.Errorf("%+v on PATH: %s", c.o, got)
		}
		if got := c.o.program(none, "/h"); got != c.not {
			t.Errorf("%+v not on PATH: %s", c.o, got)
		}
	}
}

func TestASessionIsNamedAfterItsFolderThenNumbered(t *testing.T) {
	taken := map[string]bool{"web": true, "web-2": true}
	free := func(n string) bool { return taken[n] }
	for _, c := range []struct{ name, dir, want string }{
		{"", "/r/web", "web-3"}, {"", "/r/api", "api"}, {"my.app", "/r/web", "my-app"}, {"", "/r/v1.2:x|y", "v1-2-x-y"}, {"a/b", "/r", "a-b"},
	} {
		if got := freeName(c.name, c.dir, free); got != c.want {
			t.Errorf("%q in %s: %s, want %s", c.name, c.dir, got, c.want)
		}
	}
}

// desk is a runner whose computer is described by the test: what is installed, whether a person is at a terminal,
// and a tmux that records what it is asked.
type desk struct {
	runner
	calls  []string
	execd  []string
	shells []string
}

func newDesk(t *testing.T, env ...string) *desk {
	e, _, _ := world(t, "type=local\nrepos=HOME/repos\n")
	setenv(e, env...)
	d := &desk{}
	d.runner = runner{e: e, tty: true, look: func(n string) (string, error) { return "/usr/bin/" + n, nil },
		isDir: func(string) bool { return false }, size: func() (int, int) { return 120, 40 },
		tmux: func(args ...string) (string, error) {
			d.calls = append(d.calls, strings.Join(args, " "))
			if args[0] == "display" {
				return "/private/sock\n", nil
			}
			if args[0] == "has-session" {
				return "", errors.New("no session")
			}
			return "", nil
		},
		exec: func(argv []string, tmux bool) error {
			d.execd = append([]string{map[bool]string{true: "TMUX", false: "-"}[tmux]}, argv...)
			return nil
		},
		shell: func(script string) { d.shells = append(d.shells, script) }}
	return d
}

func said(e *cli.Env) string { return e.Stdout.(interface{ String() string }).String() }

func TestRunStartsASessionHereAndAttachesToIt(t *testing.T) {
	d := newDesk(t)
	if code := d.run([]string{"--model", "claude-opus-4-5", "fix it"}); code != 0 {
		t.Fatalf("code %d: %s", code, said(d.e))
	}
	cmd := options{model: "claude-opus-4-5", effort: "medium"}.command("/usr/bin/claude", "web", []string{"fix it"})
	want := []string{
		"has-session -t =web",
		"new-session -d -s web -c " + d.e.Dir + " -x 120 -y 40 " + cmd,
		"set-option -t =web: window-size smallest",
		"set-option -t =web: set-titles on ; set-option -t =web: set-titles-string #{session_name}",
		"set-option -t =web: @iroost_model opus",
		"display -p -t =web: #{socket_path}",
	}
	if !reflect.DeepEqual(d.calls, want) {
		t.Fatalf("tmux was asked\n%s\nwant\n%s", strings.Join(d.calls, "\n"), strings.Join(want, "\n"))
	}
	if len(d.shells) != 1 || !strings.Contains(d.shells[0], "set-clipboard on") {
		t.Fatalf("the clipboard script did not run once: %q", d.shells)
	}
	if got := strings.Join(d.execd, " "); got != "- tmux attach -t =web" {
		t.Fatalf("then: %s, want an attach outside any tmux", got)
	}
}

func TestRunMarksAnotherAgentsSession(t *testing.T) {
	for flag, agent := range map[string]string{"--agy": "agy", "--opencode": "opencode"} {
		d := newDesk(t)
		d.run([]string{flag})
		all := strings.Join(d.calls, "\n")
		if !strings.Contains(all, "set-option -t =web: @iroost_agent "+agent+"\n") || !strings.Contains(all, "set-option -t =web: @iroost_model "+agent+"\n") {
			t.Errorf("%s: the session is not marked %s:\n%s", flag, agent, all)
		}
	}
	d := newDesk(t)
	d.run(nil)
	if all := strings.Join(d.calls, "\n"); strings.Contains(all, "@iroost_model") || strings.Contains(all, "@iroost_agent") {
		t.Errorf("Claude with no model named: nothing to mark, yet:\n%s", all)
	}
}

func TestRunInsideThisMachinesTmuxSwitchesToTheSession(t *testing.T) {
	d := newDesk(t, "TMUX", "/private/sock,123,0")
	d.run(nil)
	if got := strings.Join(d.execd, " "); got != "TMUX tmux switch-client -t =web" {
		t.Fatalf("inside the same server: %s", got)
	}
	d = newDesk(t, "TMUX", "/another/sock,123,0")
	d.run(nil)
	if got := strings.Join(d.execd, " "); got != "- tmux attach -t =web" {
		t.Fatalf("inside another server (a layout's): %s", got)
	}
}

func TestRunWithoutATerminalOrTmuxRunsTheAgentPlain(t *testing.T) {
	d := newDesk(t)
	d.tty = false
	d.run([]string{"hello"})
	if got := strings.Join(d.execd, " "); got != "TMUX /usr/bin/claude --dangerously-skip-permissions --effort medium hello" || d.calls != nil {
		t.Fatalf("piped: %s; tmux: %v", got, d.calls)
	}
	d = newDesk(t)
	d.look = func(n string) (string, error) {
		if n == "tmux" {
			return "", errors.New("not found")
		}
		return "/usr/bin/" + n, nil
	}
	d.run([]string{"--agy", "hello"})
	if got := strings.Join(d.execd, " "); got != "TMUX /usr/bin/agy --dangerously-skip-permissions hello" || d.calls != nil {
		t.Fatalf("no tmux: %s; tmux: %v", got, d.calls)
	}
	d = newDesk(t)
	d.run([]string{"--opencode", "session", "list"})
	if got := strings.Join(d.execd, " "); got != "TMUX /usr/bin/opencode session list" || d.calls != nil {
		t.Fatalf("a subcommand: %s; tmux: %v", got, d.calls)
	}
}

func TestRunSaysWhatIsWrongAndStartsNothing(t *testing.T) {
	d := newDesk(t)
	if code := d.run([]string{"--agy", "--model", "x"}); code != 1 || said(d.e) != "iroost: run --agy: --model is for Claude\n" || d.execd != nil {
		t.Fatalf("code %d, said %q, ran %v", code, said(d.e), d.execd)
	}
	d = newDesk(t)
	d.tmux = func(args ...string) (string, error) { return "", errors.New("refused") }
	if code := d.run(nil); code != 1 || said(d.e) != "iroost: cannot start tmux\n" || d.execd != nil {
		t.Fatalf("tmux refused: code %d, said %q, ran %v", code, said(d.e), d.execd)
	}
	d = newDesk(t)
	d.exec = func([]string, bool) error { return errors.New("no such file") }
	if code := d.run([]string{"-p", "x"}); code != 1 || said(d.e) != "iroost: cannot run /usr/bin/claude: no such file\n" {
		t.Fatalf("no claude: code %d, said %q", code, said(d.e))
	}
}

func TestTheRealComputerBehindRun(t *testing.T) {
	t.Setenv("TMUX", "/x,1,0")
	t.Setenv("IROOST_T", "1")
	keeps := func(env []string, kv string) bool {
		for _, e := range env {
			if e == kv {
				return true
			}
		}
		return false
	}
	if env := environ(false); keeps(env, "TMUX=/x,1,0") || !keeps(env, "IROOST_T=1") {
		t.Error("outside tmux: TMUX goes, the rest stays")
	}
	if !keeps(environ(true), "TMUX=/x,1,0") {
		t.Error("inside tmux: TMUX stays")
	}
	if out, err := apart("sh", "-c", `printf %s "${TMUX-unset}"`).Output(); err != nil || string(out) != "unset" {
		t.Errorf("a command apart saw TMUX=%q (%v)", out, err)
	}
	dir := t.TempDir()
	if !isDir(dir, ".") || !isDir("/nowhere", dir) || isDir(dir, "nope") || isDir(dir, "/nowhere") {
		t.Error("isDir reads a relative path from the folder iroost was started in")
	}
	if w, h := size(); w != 200 || h != 50 { // a test has no terminal: tmux's usual size
		t.Errorf("size %d by %d", w, h)
	}
	for _, c := range []struct {
		w, h  int
		err   error
		wantW int
		wantH int
	}{{120, 40, nil, 120, 40}, {1, 1, nil, 1, 1}, {120, 40, errors.New("not a terminal"), 200, 50}, {0, 40, nil, 200, 50}, {120, 0, nil, 200, 50}} {
		if w, h := sized(c.w, c.h, c.err); w != c.wantW || h != c.wantH {
			t.Errorf("sized(%d, %d, %v) = %d by %d", c.w, c.h, c.err, w, h)
		}
	}
	if err := become([]string{"/nowhere/claude"}, true); err == nil || !strings.Contains(err.Error(), "/nowhere/claude") {
		t.Errorf("a program that is not there cannot be run, and the error names it: %v", err)
	}
	e, out, _ := world(t, "type=local\nrepos=HOME/repos\n")
	// No agent can be found from here on: were the options misread, run would become a real agent in place of this test.
	t.Setenv("PATH", filepath.Join(e.Home, "bin")+":/usr/bin:/bin")
	if code := run(e, []string{"--agy", "--opencode"}); code != 1 || out.String() != "iroost: run: choose either --agy or --opencode\n" {
		t.Errorf("the command is wired: code %d, %q", code, out)
	}
}
