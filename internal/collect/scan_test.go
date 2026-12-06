package collect

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

type fakeRunner struct {
	script string
	args   []string
	left   time.Duration
	out    string
	err    error
}

func (f *fakeRunner) Run(ctx context.Context, _ profile.Profile, script string, args ...string) (string, error) {
	f.script, f.args = script, args
	if d, ok := ctx.Deadline(); ok {
		f.left = time.Until(d)
	}
	return f.out, f.err
}

func TestScanRunsTheSharedScriptWithTheProfilesFolderAndADeadline(t *testing.T) {
	r := &fakeRunner{out: rec("a", "work") + "\n"}
	raw, err := Scan(context.Background(), r, profile.Profile{Only: "~/r"})
	if err != nil || raw != r.out {
		t.Fatalf("%q %v", raw, err)
	}
	if r.script != scripts.Scan() || len(r.args) != 1 || r.args[0] != "~/r" {
		t.Fatalf("script or args: %q", r.args)
	}
	if r.left <= 0 || r.left > ScanTimeout {
		t.Fatalf("a machine gets %v to answer, got %v", ScanTimeout, r.left)
	}
}

func TestScanFailsWhenTheMachineDoes(t *testing.T) {
	if _, err := Scan(context.Background(), &fakeRunner{err: errors.New("down")}, profile.Profile{}); err == nil {
		t.Fatal("want the error")
	}
}

// The real scan on a tmux server of this test's own (a stand-in tmux on PATH keeps every call on its socket).
func TestScanReadsARealTmuxServer(t *testing.T) {
	real, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("needs tmux")
	}
	base, err := os.MkdirTemp("/tmp", "ircollect")
	if err != nil {
		t.Fatal(err)
	}
	base, _ = filepath.EvalSymlinks(base)
	sock := filepath.Join(base, "t.sock")
	tm := func(args ...string) {
		t.Helper()
		cmd := exec.Command(real, append([]string{"-S", sock, "-f", "/dev/null"}, args...)...)
		cmd.Env = append(os.Environ(), "TMUX=", "TMUX_PANE=")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("tmux %v: %v: %s", args, err, out)
		}
	}
	t.Cleanup(func() {
		exec.Command(real, "-S", sock, "kill-server").Run()
		os.RemoveAll(base)
	})
	bin := filepath.Join(base, "bin")
	os.MkdirAll(bin, 0o755)
	os.MkdirAll(filepath.Join(base, "w", "proj"), 0o755)
	os.MkdirAll(filepath.Join(base, "elsewhere"), 0o755)
	os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\nexec \""+real+"\" -S \""+sock+"\" \"$@\"\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	tm("new-session", "-d", "-s", "busy", "-c", filepath.Join(base, "w", "proj"), "printf 'esc to interrupt\\n'; exec sleep 600")
	tm("new-session", "-d", "-s", "ask", "-c", filepath.Join(base, "w", "proj"), "printf 'Do you want to run make test?\\n'; exec sleep 600")
	tm("new-session", "-d", "-s", "calm", "-c", filepath.Join(base, "w"), "/bin/sh")
	tm("set-option", "-t", "=calm:", "@iroost_agent", "term")
	tm("new-session", "-d", "-s", "outside", "-c", filepath.Join(base, "elsewhere"), "/bin/sh")
	time.Sleep(400 * time.Millisecond)

	raw, err := Scan(context.Background(), machine.Host{Home: base}, profile.Profile{Type: profile.Local, Only: filepath.Join(base, "w")})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	got := map[string]Session{}
	for _, s := range ParseSessions(raw) {
		got[s.Name] = s
	}
	if len(got) != 3 {
		t.Fatalf("want the 3 sessions inside the folder, got %+v", got)
	}
	if got["busy"].State != Work || got["ask"].State != Wait || got["calm"].State != Idle {
		t.Fatalf("states: %+v", got)
	}
	if got["ask"].WaitFor != "Do you want to run make test?" || got["calm"].Model != "shell" || got["busy"].Repo() != "proj" {
		t.Fatalf("fields: %+v", got)
	}

	tm("kill-server")
	raw, err = Scan(context.Background(), machine.Host{Home: base}, profile.Profile{Type: profile.Local})
	if err != nil || len(ParseSessions(raw)) != 0 {
		t.Fatalf("no server running is a fresh, empty answer: %q %v", raw, err)
	}
}
