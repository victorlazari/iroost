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

// Until phase 2 deletes zsh's _select and viewer_detach, bin/iroost holds its own copy of these two scripts: this
// fails when one side changes without the other.
func TestTheViewerScriptsMatchTheCopiesInZsh(t *testing.T) {
	b, err := os.ReadFile("../bin/iroost")
	if err != nil {
		t.Fatal(err)
	}
	zsh := strings.Join(strings.Fields(string(b)), " ")
	for name, s := range map[string]string{"switch.sh": Switch, "detach.sh": Detach} {
		if !strings.Contains(zsh, strings.Join(strings.Fields(s), " ")) {
			t.Errorf("%s differs from bin/iroost's copy", name)
		}
		if out, err := exec.Command("sh", "-n", "-c", s).CombinedOutput(); err != nil {
			t.Errorf("%s: sh -n: %v: %s", name, err, out)
		}
	}
}
