package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestListIsTheSessionScan(t *testing.T) {
	if !strings.HasPrefix(List, "\n  now=$(date +%s)") || !strings.HasSuffix(List, "done") {
		t.Fatalf("List is not the session scan : %q ... %q", List[:30], List[len(List)-30:])
	}
}

func TestExpEndsItsLine(t *testing.T) {
	if !strings.HasPrefix(Exp, "exp() {") || !strings.HasSuffix(Exp, "}\n") || strings.Count(Exp, "\n") != 1 {
		t.Fatalf("Exp must be one line ending in a newline, so a script can follow it: %q", Exp)
	}
}

func TestScanParsesAsPOSIXSh(t *testing.T) {
	cmd := exec.Command("sh", "-n", "-c", Scan())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sh -n: %v: %s", err, out)
	}
	if !strings.HasPrefix(Scan(), Exp) {
		t.Fatal("Scan must start with exp(), which the scan calls")
	}
}

// A machine runs these with sh, whatever its login shell is.
func TestEveryScriptFileParsesAsPOSIXSh(t *testing.T) {
	files, _ := filepath.Glob("*.sh")
	if len(files) < 10 {
		t.Fatalf("found %d scripts here, want them all", len(files))
	}
	for _, f := range files {
		if out, err := exec.Command("sh", "-n", f).CombinedOutput(); err != nil {
			t.Errorf("%s: sh -n: %v: %s", f, err, out)
		}
	}
}

func TestTheViewerScriptsParseAsPOSIXSh(t *testing.T) {
	for name, s := range map[string]string{"switch.sh": Switch} {
		if out, err := exec.Command("sh", "-n", "-c", s).CombinedOutput(); err != nil {
			t.Errorf("%s: sh -n: %v: %s", name, err, out)
		}
	}
}

func TestTheSessionAndProfileScriptsParseAsPOSIXSh(t *testing.T) {
	for name, s := range map[string]string{"start.sh": Exp + Start, "profile-test.sh": Exp + ProfileTest, "find-agents.sh": FindAgents,
		"attach.sh": Attach} {
		if out, err := exec.Command("sh", "-n", "-c", s).CombinedOutput(); err != nil {
			t.Errorf("%s: sh -n: %v: %s", name, err, out)
		}
	}
}

// A stray ' inside the script once broke every new session: the file is sent whole, inside one quoted word.
func TestStartIsTheScriptThatNamesAFolderAndWaitsForTheAgent(t *testing.T) {
	for _, want := range []string{`name=$1 cmd=$2 root=$(exp "$3") repos=$(exp "$4")`, `echo "already running"`,
		`tmux set-option -t "=$name:" set-titles-string "#{session_name}"`, `@iroost_model "$5"`,
		`echo "started (Remote Control link not shown yet)"`} {
		if !strings.Contains(Start, want) {
			t.Errorf("start.sh lost: %s", want)
		}
	}
}

// The viewer lets go of this panel's own client that a dead link left on the machine, and of nothing else.
func TestAViewerAttachLetsGoOfTheClientThisPanelLeftThere(t *testing.T) {
	for name, c := range map[string]struct {
		tty, pid, listed string
		want             bool
	}{
		"its own, still there": {"/dev/pts/4", "4100", "/dev/pts/4 4100", true},
		"another process":      {"/dev/pts/4", "4100", "/dev/pts/4 999", false},
		"another terminal":     {"/dev/pts/4", "4100", "/dev/pts/9 4100", false},
		"no pid recorded":      {"/dev/pts/4", "", "/dev/pts/4 4100", false},
		"no tty recorded":      {"", "4100", "/dev/pts/4 4100", false},
	} {
		home := t.TempDir()
		bin, calls, dir := filepath.Join(home, "bin"), filepath.Join(home, "calls"), filepath.Join(home, ".cache", "iroost-viewer")
		for _, d := range []string{bin, dir} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		tmux := "#!/bin/sh\necho \"$*\" >>'" + calls + "'\ncase $1 in list-clients) echo '" + c.listed + "' ;; esac\n"
		files := map[string]string{filepath.Join(bin, "tmux"): tmux}
		if c.tty != "" {
			files[filepath.Join(dir, "7")] = c.tty + "\n"
		}
		if c.pid != "" {
			files[filepath.Join(dir, "7.pid")] = c.pid + "\n"
		}
		for path, text := range files {
			if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command("sh", "-c", ViewerAttach, "sh", "7", "a")
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", name, err, out)
		}
		text, _ := os.ReadFile(calls)
		if got := strings.Contains(string(text), "detach-client -t /dev/pts/4"); got != c.want {
			t.Errorf("%s: detached %v:\n%s", name, got, text)
		}
		// Both are written for next time: tty(1)'s answer and the client's own process.
		tty, _ := os.ReadFile(filepath.Join(dir, "7"))
		pid, _ := os.ReadFile(filepath.Join(dir, "7.pid"))
		if string(tty) != "not a tty\n" || strings.TrimSpace(string(pid)) != strconv.Itoa(cmd.Process.Pid) {
			t.Errorf("%s: tty %q, pid %q, want this shell's %d", name, tty, pid, cmd.Process.Pid)
		}
	}
}
