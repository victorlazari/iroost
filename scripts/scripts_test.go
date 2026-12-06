package scripts

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestListIsTheScriptZshSends(t *testing.T) {
	if !strings.HasPrefix(List, "\n  now=$(date +%s)") || !strings.HasSuffix(List, "done") {
		t.Fatalf("List is not the session scan as bin/iroost reads it: %q ... %q", List[:30], List[len(List)-30:])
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

// One copy of each: bin/iroost reads the scripts and the key legend it still needs from this folder.
func TestZshReadsTheSharedCopies(t *testing.T) {
	b, err := os.ReadFile("../bin/iroost")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"exp.sh", "detach.sh", "keys.txt"} {
		if !strings.Contains(string(b), "${SELF:h:h}/scripts/"+name) {
			t.Errorf("bin/iroost does not read scripts/%s", name)
		}
	}
	if strings.Contains(string(b), "tmux detach-client -t \"$c\"") {
		t.Error("bin/iroost holds its own copy of detach.sh again")
	}
}

func TestTheViewerScriptsParseAsPOSIXSh(t *testing.T) {
	for name, s := range map[string]string{"switch.sh": Switch, "detach.sh": Detach} {
		if out, err := exec.Command("sh", "-n", "-c", s).CombinedOutput(); err != nil {
			t.Errorf("%s: sh -n: %v: %s", name, err, out)
		}
	}
}

func TestTheSessionAndProfileScriptsParseAsPOSIXSh(t *testing.T) {
	for name, s := range map[string]string{"start.sh": Exp + Start, "profile-test.sh": Exp + ProfileTest, "find-agents.sh": FindAgents,
		"clip.sh + attach": Clip + Attach} {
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
