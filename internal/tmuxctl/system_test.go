package tmuxctl

import (
	"os/exec"
	"strings"
	"testing"
)

// -V prints tmux's version without contacting any server.
func TestSystemRunsTmux(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	out, err := System().Run("-V")
	if err != nil || !strings.HasPrefix(out, "tmux ") {
		t.Fatalf("out %q, err %v", out, err)
	}
}
