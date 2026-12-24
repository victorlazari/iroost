package machine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
)

func TestLocalRunsShWithTheScriptAndItsArguments(t *testing.T) {
	got := Argv(profile.Profile{Type: profile.Local}, "/h", "echo $1", "a b")
	if !reflect.DeepEqual(got, []string{"sh", "-c", homebrewPath + "echo $1", "sh", "a b"}) {
		t.Fatalf("%q", got)
	}
}

func TestSSHSharesOneConnectionAndQuotesForTheRemoteShell(t *testing.T) {
	p := profile.Profile{Type: profile.SSH, Host: "u@h", Key: "/h/.ssh/k", Port: "2222"}
	got := Argv(p, "/h", "echo 'it''s' $1", "a'b", "")
	want := []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-o", "ServerAliveInterval=5",
		"-o", "ServerAliveCountMax=3", "-o", "ControlMaster=auto",
		"-o", "ControlPath=/h/.ssh/cm/iroost-%C", "-o", "ControlPersist=10m", "-i", "/h/.ssh/k", "-p", "2222", "--", "u@h",
		"sh -c " + quote(homebrewPath+"echo 'it''s' $1") + ` sh 'a'\''b' ''`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	plain := Argv(profile.Profile{Type: profile.SSH, Host: "u@h"}, "/h", "true")
	if strings.Contains(strings.Join(plain, " "), " -i ") || strings.Contains(strings.Join(plain, " "), " -p ") {
		t.Fatalf("no key and no port means neither flag: %q", plain)
	}
}

func TestRunReturnsTheScriptsOutputAndNeverUsesTheCallersTmux(t *testing.T) {
	t.Setenv("TMUX", "/tmp/x,1,1")
	t.Setenv("TMUX_PANE", "%1")
	out, err := Host{Home: t.TempDir()}.Run(context.Background(), profile.Profile{Type: profile.Local},
		`printf '%s|%s|%s' "$1" "${TMUX-unset}" "${TMUX_PANE-unset}"`, "arg")
	if err != nil || out != "arg|unset|unset" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestRunReportsAFailingScript(t *testing.T) {
	if _, err := (Host{Home: t.TempDir()}).Run(context.Background(), profile.Profile{Type: profile.Local}, "exit 3"); err == nil {
		t.Fatal("exit 3 is an error")
	}
}

func TestRunStopsAMachineThatDoesNotAnswerAndWhatItStarted(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Host{Home: t.TempDir()}.Run(ctx, profile.Profile{Type: profile.Local}, "sleep 30 | sleep 30")
	if err == nil {
		t.Fatal("a timeout is an error")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("it waited %v for the script's own children", d)
	}
}

func TestATerminalScriptAsksSSHForATerminalBeforeTheHost(t *testing.T) {
	p := profile.Profile{Type: profile.SSH, Host: "u@h", Port: "2222"}
	got := TTYArgv(p, "/h", "exec tmux attach", "a b")
	plain := Argv(p, "/h", "exec tmux attach", "a b")
	n := len(got)
	if n != len(plain)+1 || got[n-4] != "-t" || got[n-3] != "--" || got[n-2] != "u@h" || got[n-1] != plain[len(plain)-1] {
		t.Fatalf("%q", got)
	}
	local := profile.Profile{Type: profile.Local}
	if !reflect.DeepEqual(TTYArgv(local, "/h", "true", "x"), Argv(local, "/h", "true", "x")) {
		t.Fatal("this computer needs no -t")
	}
}

func TestATerminalScriptRunsOnTheCallersStreamsWithoutItsTmux(t *testing.T) {
	t.Setenv("TMUX", "/tmp/x,1,1")
	var out strings.Builder
	h := Host{Home: t.TempDir()}
	c := h.TTY(profile.Profile{Type: profile.Local}, `printf '%s|%s' "$1" "${TMUX-unset}"; exit 3`, "arg")
	c.Stdout = &out
	err := c.Run()
	if out.String() != "arg|unset" || err == nil {
		t.Fatalf("%q %v", out.String(), err)
	}
}

func TestATerminalOverSSHNamesATermTheMachineKnows(t *testing.T) {
	t.Setenv("TERM", "xterm-ghostty")
	c := Host{Home: t.TempDir()}.TTY(profile.Profile{Type: profile.SSH, Host: "u@h"}, "true")
	term := ""
	for _, kv := range c.Env {
		if strings.HasPrefix(kv, "TERM=") {
			term = kv
		}
	}
	if term != "TERM=xterm-256color" {
		t.Fatalf("TERM is %q", term)
	}
	l := Host{Home: t.TempDir()}.TTY(profile.Profile{Type: profile.Local}, "true")
	for _, kv := range l.Env {
		if kv == "TERM=xterm-256color" {
			t.Fatal("this computer keeps its own TERM")
		}
	}
}

func fakeTmux(t *testing.T, says string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte("#!/bin/sh\necho "+says+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAScriptFindsTmuxWhereHomebrewPutsItEvenWhenThePanelStartedWithoutIt(t *testing.T) {
	defer UseExtraDirs(fakeTmux(t, "extra"))()
	// A PATH with sh and nothing else: a computer that has tmux in /usr/bin (CI does) must not find it first.
	shOnly := t.TempDir()
	if err := os.Symlink("/bin/sh", filepath.Join(shOnly, "sh")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shOnly)
	out, err := Host{Home: t.TempDir()}.Run(context.Background(), profile.Profile{Type: profile.Local}, "tmux")
	if err != nil || strings.TrimSpace(out) != "extra" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestThePathItAddsComesAfterTheOneTheMachineHas(t *testing.T) {
	defer UseExtraDirs(fakeTmux(t, "extra"))()
	t.Setenv("PATH", fakeTmux(t, "own")+":/usr/bin:/bin")
	out, _ := Host{Home: t.TempDir()}.Run(context.Background(), profile.Profile{Type: profile.Local}, "tmux")
	if strings.TrimSpace(out) != "own" {
		t.Fatalf("the person's own tmux wins: %q", out)
	}
}

// homebrewPath is what every script starts with: the PATH it has, else the shell's default, then Homebrew's folders.
const homebrewPath = `PATH="${PATH:-/usr/bin:/bin}:/opt/homebrew/bin:/usr/local/bin:/home/linuxbrew/.linuxbrew/bin"; export PATH; `

func TestExtendPutsHomebrewAfterThePathTheProgramHasAndNeverAddsTheCurrentFolder(t *testing.T) {
	if got := Extend("/a:/b"); got != "/a:/b:/opt/homebrew/bin:/usr/local/bin:/home/linuxbrew/.linuxbrew/bin" {
		t.Fatalf("%q", got)
	}
	if got := Extend(""); strings.HasPrefix(got, ":") || !strings.HasPrefix(got, "/usr/bin:/bin:") {
		t.Fatalf("an empty PATH is the default one, not '.': %q", got)
	}
}

func TestAHostThatLooksLikeAnSSHOptionStaysAHost(t *testing.T) {
	got := Argv(profile.Profile{Type: profile.SSH, Host: "-oProxyCommand=touch /tmp/x"}, "/h", "true")
	n := len(got)
	if got[n-3] != "--" || got[n-2] != "-oProxyCommand=touch /tmp/x" {
		t.Fatalf("%q", got)
	}
}
