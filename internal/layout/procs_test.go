package layout

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func old(t *testing.T, path string, age time.Duration) {
	t.Helper()
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func TestSweepClearsWhatPanelsLeftMoreThanADayAgo(t *testing.T) {
	w := fake(t)
	for _, name := range []string{"11.cache", "11.target", "22.cache", "33.cache", "pokemon", "keylock", "raw-mac"} {
		w.write(strings.SplitN(name, ".", 2)[0], "x", "") // make sure the helper's folder is there
		os.Remove(w.file(strings.SplitN(name, ".", 2)[0], "x"))
		if err := os.WriteFile(w.state(name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.Mkdir(w.state("44.fit"), 0o755)
	os.Mkdir(w.state("pokemon-art"), 0o755)
	for _, name := range []string{"11.cache", "11.target", "33.cache", "44.fit", "pokemon", "keylock", "raw-mac", "pokemon-art"} {
		old(t, w.state(name), 49*time.Hour)
	}
	old(t, w.state("22.cache"), 47*time.Hour) // not two whole days: zsh's (md+1)
	// A panel left open for days still reads its files.
	w.ps = []proc{{900, 1, "/any/iroost _panel 33"}, {901, 1, "/any/iroost _panel 110"}}
	if code := w.sweep(nil); code != 0 {
		t.Fatal(code)
	}
	var left []string
	for _, name := range []string{"11.cache", "11.target", "22.cache", "33.cache", "44.fit", "pokemon", "keylock", "raw-mac", "pokemon-art"} {
		if exists(w.state(name)) {
			left = append(left, name)
		}
	}
	want := []string{"22.cache", "33.cache", "pokemon", "keylock", "raw-mac", "pokemon-art"}
	if !reflect.DeepEqual(left, want) {
		t.Fatalf("left %q, want %q", left, want)
	}
}

func TestReapEndsOnlyThisInstallsOrphanedPanelsViewersAndQuits(t *testing.T) {
	w := fake(t)
	w.box.adopter = func() int { return 77 }
	w.ps = []proc{
		{10, 1, "/opt/iroost _panel 5"},        // orphan
		{11, 77, "/opt/iroost _viewer 5"},      // adopted by the user's service manager
		{12, 1, "/opt/iroost _quit 5"},         // orphan
		{13, 500, "/opt/iroost _panel 6"},      // still has its parent
		{14, 1, "/other/iroost _panel 7"},      // another install
		{15, 1, "sleep 60"},                    // not iroost
		{16, 1, "/opt/iroost _panel 5 --more"}, // not exactly a panel's command line
	}
	if code := w.reap(nil); code != 0 {
		t.Fatal(code)
	}
	if want := []string{"10 killed", "11 killed", "12 killed"}; !reflect.DeepEqual(w.killed, want) {
		t.Fatalf("killed %q, want %q", w.killed, want)
	}
}

func TestCloseEndsEveryOpenIroostAndSaysTheSessionsStay(t *testing.T) {
	w := fake(t)
	w.ps = []proc{
		{10, 1, "/opt/iroost _panel 5"},
		{11, 3, "/opt/iroost _viewer 5"},
		{12, 11, "ssh -t host tmux attach"}, // the viewer's attach: detaches, the session stays
		{13, 3, "/opt/iroost _panel 6"},
		{14, 3, "/other/iroost _panel 7"},
		{15, 3, "sleep 60"},
		{16, 3, "/opt/iroost close"},
	}
	if code := w.close(nil); code != 0 {
		t.Fatal(code)
	}
	if len(w.calls) != 1 || w.calls[0] != "kill-server" {
		t.Errorf("tmux: %q", w.calls)
	}
	if want := []string{"10 terminated", "12 terminated", "11 terminated", "13 terminated"}; !reflect.DeepEqual(w.killed, want) {
		t.Errorf("signals %q, want %q", w.killed, want)
	}
	if got := w.out.String(); got != "closed 2 iroost panel(s); the tmux sessions keep running\n" {
		t.Errorf("said %q", got)
	}
}

func TestCloseWithNothingOpenSaysSo(t *testing.T) {
	w := fake(t)
	w.close(nil)
	if got := w.out.String(); got != "closed 0 iroost panel(s); the tmux sessions keep running\n" {
		t.Errorf("said %q", got)
	}
}

func TestQuitEndsATmuxLayout(t *testing.T) {
	w := fake(t)
	w.write("7", "mode", "tmux")
	w.answers["list-clients"] = "/dev/ttys004\n/dev/ttys009"
	if code := w.quit([]string{"7"}); code != 0 {
		t.Fatal(code)
	}
	w.mustRun("kill-session -t iroost-7")
	if len(w.scripts) != 0 {
		t.Error("only macOS Terminal's window is closed by hand")
	}
}

func TestQuitClosesTheMacTerminalWindowThatHeldTheLayout(t *testing.T) {
	w := fake(t)
	w.write("7", "mode", "tmux")
	w.write("7", "term", "Apple_Terminal")
	w.answers["list-clients"] = "/dev/ttys004\n/dev/ttys009"
	w.quit([]string{"7"})
	if len(w.scripts) != 1 || !strings.Contains(w.scripts[0], `tty of tab 1 of w is "/dev/ttys004"`) ||
		!strings.HasPrefix(w.scripts[0], "tell application \"Terminal\"") || w.slept != 500*time.Millisecond {
		t.Fatalf("%q after %v", w.scripts, w.slept)
	}
	// No client was attached: no window to close.
	w = fake(t)
	w.write("7", "mode", "tmux")
	w.write("7", "term", "Apple_Terminal")
	w.quit([]string{"7"})
	if len(w.scripts) != 0 {
		t.Fatalf("%q", w.scripts)
	}
}

func TestQuitEndsAGhosttyViewerAndItsAttach(t *testing.T) {
	w := fake(t)
	w.write("7", "mode", "ghostty")
	w.write("7", "vpid", "40")
	w.ps = []proc{{41, 40, "ssh host"}, {42, 1, "x"}, {40, 1, "/opt/iroost _viewer 7"}}
	if code := w.quit([]string{"7"}); code != 0 {
		t.Fatal(code)
	}
	if want := []string{"41 terminated", "40 terminated"}; !reflect.DeepEqual(w.killed, want) {
		t.Fatalf("%q", w.killed)
	}
	// What is not a viewer's process is never signalled: 0 and below name whole groups, 1 is the system's.
	for _, vpid := range []string{"none", "", "0", "-40", "1"} {
		w = fake(t)
		w.write("7", "mode", "ghostty")
		w.write("7", "vpid", vpid)
		w.ps = []proc{{41, 1, "a"}, {42, 0, "b"}, {43, -40, "c"}}
		w.quit([]string{"7"})
		w.quit(nil)
		if len(w.killed)+len(w.calls) != 0 {
			t.Fatalf("vpid %q: %q %q", vpid, w.killed, w.calls)
		}
	}
}

func TestTheAdopterOfOrphansIsARunningProcess(t *testing.T) {
	pid := adopter()
	if pid < 1 {
		t.Fatalf("adopter %d", pid)
	}
	found := false
	for _, p := range processes() {
		found = found || p.pid == pid
	}
	if !found {
		t.Fatalf("adopter %d is not running", pid)
	}
}
