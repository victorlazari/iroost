package machine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
)

// fakeSSH puts an ssh on PATH that writes each call's arguments to the log it returns, then does does ($@ is them).
func fakeSSH(t *testing.T, does string) (log func() []string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$*\" | tr '\\n' ' ' >>" + calls + "\necho >>" + calls + "\n" +
		"case \" $* \" in *\" -O \"*) exit 0 ;; esac\n" + does + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return func() []string {
		text, _ := os.ReadFile(calls)
		return strings.FieldsFunc(string(text), func(r rune) bool { return r == '\n' })
	}
}

func quickUnstick(t *testing.T, within time.Duration) {
	t.Helper()
	old := UnstickWithin
	UnstickWithin = within
	t.Cleanup(func() { UnstickWithin = old })
}

var srv = profile.Profile{Name: "srv", Type: profile.SSH, Host: "u@h", Key: "/k", Port: "2222"}

func TestASharedConnectionIsKeptAliveSoADeadOneEnds(t *testing.T) {
	got := Argv(srv, "/h", "true")
	end := slices.Index(got, "--")
	for _, want := range []string{"ServerAliveInterval=5", "ServerAliveCountMax=3"} {
		if at := slices.Index(got, want); at < 0 || at > end || got[at-1] != "-o" {
			t.Errorf("%s is not an option of %q", want, got)
		}
	}
}

func TestAStalledConnectionIsClosedAfterASecondSilence(t *testing.T) {
	log := fakeSSH(t, "exec sleep 30")
	quickUnstick(t, 300*time.Millisecond)
	if !(Host{Home: t.TempDir()}).Unstick(context.Background(), srv) {
		t.Fatal("nothing was closed")
	}
	calls := log()
	if len(calls) != 2 {
		t.Fatalf("calls %q", calls)
	}
	path := calls[0][strings.Index(calls[0], "ControlPath="):]
	path, _, _ = strings.Cut(path, " ")
	if !strings.Contains(calls[1], path) || !strings.Contains(calls[1], "-i /k -p 2222 -O exit -- u@h") {
		t.Fatalf("closed with %q, asked with %q", calls[1], calls[0])
	}
}

func TestAMachineThatAnswersAnythingKeepsItsConnection(t *testing.T) {
	quickUnstick(t, 5*time.Second)
	for _, does := range []string{"exit 0", "exit 255"} {
		log := fakeSSH(t, does)
		if (Host{Home: t.TempDir()}).Unstick(context.Background(), srv) || len(log()) != 1 {
			t.Errorf("%s: calls %q", does, log())
		}
	}
}

func TestThisComputerHasNoConnectionToClose(t *testing.T) {
	log := fakeSSH(t, "exit 0")
	if (Host{Home: t.TempDir()}).Unstick(context.Background(), profile.Profile{Type: profile.Local}) || len(log()) != 0 {
		t.Fatalf("calls %q", log())
	}
}

func TestARunCutByItsContextSaysSo(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := Host{Home: t.TempDir()}.Run(ctx, profile.Profile{Type: profile.Local}, "sleep 30")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%v", err)
	}
	var exit interface{ ExitCode() int }
	if !errors.As(err, &exit) || exit.ExitCode() != -1 {
		t.Fatalf("the program's own end is still in it: %v", err)
	}
}

func TestWhatWaitsForARunToStartIsCalledOnceItRuns(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Cancelled from the hook: only a command that has started can be cut that way and still report its own end.
	ctx = WhenStarted(ctx, cancel)
	_, err := Host{Home: t.TempDir()}.Run(ctx, profile.Profile{Type: profile.Local}, "sleep 30")
	var exit interface{ ExitCode() int }
	if !errors.Is(err, context.Canceled) || !errors.As(err, &exit) {
		t.Fatalf("%v", err)
	}
}
