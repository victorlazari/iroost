package scripts

import (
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
