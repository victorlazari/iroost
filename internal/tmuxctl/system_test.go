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

func TestTheLayoutServerIsIroostUnlessTheEnvironmentNamesAnother(t *testing.T) {
	none := func(string) string { return "" }
	if got := Socket(none); got != "iroost" {
		t.Fatalf("default socket %q", got)
	}
	named := func(k string) string { return map[string]string{"IROOST_TMUX_SOCKET": "mine"}[k] }
	if got := Socket(named); got != "mine" {
		t.Fatalf("named socket %q", got)
	}
	if got := strings.Join(Argv(named, "ls"), " "); got != "tmux -L mine ls" {
		t.Fatalf("argv %q", got)
	}
}
