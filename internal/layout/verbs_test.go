package layout

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// told has the world note that "the process" was ended, in place of ending this test.
func told(t *testing.T, w *world) chan int {
	t.Helper()
	exited := make(chan int, 1)
	w.box.exit = func(code int) { exited <- code }
	return exited
}

func waitExit(t *testing.T, exited chan int) {
	t.Helper()
	select {
	case code := <-exited:
		if code != 0 {
			t.Errorf("exit code %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the process was told to end and did not")
	}
}

func TestAViewerToldToEndLeavesNoneOfItsFiles(t *testing.T) {
	w := fake(t)
	exited := told(t, w)
	code := tidy(func(b *box, args []string) int {
		for _, ext := range viewerFiles {
			b.write(args[0], ext, "x")
		}
		syscall.Kill(os.Getpid(), syscall.SIGTERM)
		waitExit(t, exited)
		return 5
	})(w.box, []string{"7"})
	if code != 5 {
		t.Errorf("code %d", code)
	}
	for _, ext := range viewerFiles {
		if w.exists("7", ext) {
			t.Errorf("left %s", ext)
		}
	}
}

func TestAPanelToldToEndClosesItsViewerThenWaitsToPutTheTerminalBack(t *testing.T) {
	w := fake(t)
	w.write("7", "mode", "tmux")
	exited := told(t, w)
	start := time.Now()
	closing(func(b *box, args []string) int {
		syscall.Kill(os.Getpid(), syscall.SIGHUP)
		waitExit(t, exited)
		return 0
	})(w.box, []string{"7"})
	w.mustRun("kill-session -t iroost-7")
	if d := time.Since(start); d < time.Second {
		t.Errorf("ended after %v, before the panel could restore its terminal", d)
	}
}

func TestTheVerbsAreTheLayouts(t *testing.T) {
	verbs := Verbs()
	for _, name := range strings.Fields("open close _panel _viewer _quit _respawn _focus _fit _back _full _tab _attach _sweep _reap") {
		if verbs[name] == nil {
			t.Errorf("no %s", name)
		}
	}
	if len(verbs) != 14 {
		t.Errorf("%d verbs", len(verbs))
	}
}

func TestAProgramOnPathIsAnyOfTheNamesGiven(t *testing.T) {
	if !onPath("sh") || onPath("no-such-program-xyz") || !onPath("no-such-program-xyz", "sh") {
		t.Fatal("sh is on PATH; no-such-program-xyz is not")
	}
}

// Becoming another program replaces this process: the test runs itself again as a helper that becomes sh.
func TestBecomingAnotherProgramIsAnExec(t *testing.T) {
	if os.Getenv("IROOST_TEST_BECOME") == "1" {
		os.Exit(become([]string{"sh", "-c", `echo "became $WHO"; exit 7`}, append(os.Environ(), "WHO=sh")))
	}
	c := exec.Command(os.Args[0], "-test.run=TestBecomingAnotherProgramIsAnExec")
	c.Env = append(os.Environ(), "IROOST_TEST_BECOME=1")
	var out bytes.Buffer
	c.Stdout = &out
	err := c.Run()
	if c.ProcessState.ExitCode() != 7 || out.String() != "became sh\n" {
		t.Fatalf("code %d (%v), said %q", c.ProcessState.ExitCode(), err, out.String())
	}
}

func TestAProgramThatIsNotThereCannotBeBecome(t *testing.T) {
	if code := become([]string{"/no/such/program"}, nil); code != 1 {
		t.Fatalf("code %d", code)
	}
}
