package machine

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/profile"
)

func TestBothReturnsWhatWasSaidOnEachStream(t *testing.T) {
	out, errs, err := Host{Home: t.TempDir()}.Both(context.Background(), profile.Profile{Type: profile.Local},
		`echo "to $1"; echo "why" >&2; exit 3`, "you")
	if out != "to you\n" || errs != "why\n" || err == nil {
		t.Fatalf("out %q, errs %q, err %v", out, errs, err)
	}
}

func TestExecWritesAsTheScriptSpeaks(t *testing.T) {
	var out, errs bytes.Buffer
	err := Host{Home: t.TempDir()}.Exec(context.Background(), profile.Profile{Type: profile.Local}, &out, &errs, `echo one; echo two >&2`)
	if err != nil || out.String() != "one\n" || errs.String() != "two\n" {
		t.Fatalf("out %q, errs %q, err %v", out.String(), errs.String(), err)
	}
}

func TestATerminalScriptAsksSSHForATerminal(t *testing.T) {
	local := TTYArgv(profile.Profile{Type: profile.Local}, "/h", "exec tmux attach", "s")
	if !reflect.DeepEqual(local, []string{"sh", "-c", homebrewPath + "exec tmux attach", "sh", "s"}) {
		t.Fatalf("local: %q", local)
	}
	ssh := TTYArgv(profile.Profile{Type: profile.SSH, Host: "u@h", Port: "2200"}, "/h", "exec tmux attach", "it's")
	want := Argv(profile.Profile{Type: profile.SSH, Host: "u@h", Port: "2200"}, "/h", "exec tmux attach", "it's")
	n := len(ssh)
	if n != len(want)+1 || ssh[n-4] != "-t" || ssh[n-3] != "--" || ssh[n-2] != "u@h" || ssh[n-1] != want[len(want)-1] ||
		!reflect.DeepEqual(ssh[:n-4], want[:len(want)-3]) {
		t.Fatalf("ssh: %q\nwant -t before the host of %q", ssh, want)
	}
}

func TestATerminalScriptOverSSHNamesATermTheMachineKnows(t *testing.T) {
	env := ttyEnv(profile.Profile{Type: profile.SSH}, []string{"TERM=xterm-ghostty", "TMUX=/x,1,0", "TMUX_PANE=%1", "A=b"})
	if strings.Join(env, " ") != "A=b TERM=xterm-256color" {
		t.Fatalf("ssh: %q", env)
	}
	env = ttyEnv(profile.Profile{Type: profile.Local}, []string{"TERM=xterm-ghostty", "TMUX=/x,1,0", "A=b"})
	if strings.Join(env, " ") != "TERM=xterm-ghostty A=b" {
		t.Fatalf("local: %q", env)
	}
}

func TestRunTTYRunsTheScriptOnThisTerminalAndReportsItsEnd(t *testing.T) {
	t.Setenv("TMUX", "/nowhere,1,0")
	h := Host{Home: t.TempDir()}
	if err := h.RunTTY(profile.Profile{Type: profile.Local}, `[ -z "$TMUX" ] && [ "$1" = a ]`, "a"); err != nil {
		t.Fatalf("the script ran with the caller's tmux, or without its argument: %v", err)
	}
	if err := h.RunTTY(profile.Profile{Type: profile.Local}, `exit 3`); err == nil {
		t.Fatal("a failing script is reported")
	}
}

func TestAnUnknownHostKeyIsToldFromAMachineThatIsDown(t *testing.T) {
	for said, want := range map[string]bool{
		"Host key verification failed.\r\n": true,
		"No ED25519 host key is known for 10.0.0.1 and you have requested strict checking.\nHost key verification failed.\n": true,
		"ssh: connect to host 10.0.0.1 port 22: Operation timed out\n":                                                       false,
		"user@host: Permission denied (publickey).\n":                                                                        false,
		"": false,
	} {
		if got := UnknownHost(said); got != want {
			t.Errorf("%q: %v, want %v", said, got, want)
		}
	}
}
