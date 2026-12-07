package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
	"golang.org/x/sys/unix"
)

func TestAProgramIsExecutableAndItsFirstTwoBytesTellAScript(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/script", []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(dir+"/data", []byte("x"), 0o644)
	if !executable(dir+"/script") || executable(dir+"/data") || executable(dir) || executable(dir+"/none") {
		t.Fatal("executable: a file with an x bit, not a folder, not a missing file")
	}
	if head2(dir+"/script") != "#!" || head2(dir+"/data") != "x" || head2(dir+"/none") != "" {
		t.Fatal("head2")
	}
}

func TestAProcessesCommandLine(t *testing.T) {
	c := exec.Command("sleep", "61")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	if got := psArgs(c.Process.Pid); got != "sleep 61" {
		t.Fatalf("%q", got)
	}
	c.Process.Kill()
	c.Wait()
	if got := psArgs(c.Process.Pid); got != "" {
		t.Fatalf("a process that is gone: %q", got)
	}
}

func TestAStartedProcessRunsInItsOwnSessionWithItsOutputInItsLog(t *testing.T) {
	dir := t.TempDir()
	log := dir + "/log"
	os.WriteFile(log, []byte("before\n"), 0o600)
	r, w, _ := os.Pipe()
	w.WriteString("from stdin\n")
	w.Close()
	pid, err := start(process{argv: []string{"sh", "-c", `cat; echo "sid $(ps -o sess= -p $$ 2>/dev/null || ps -o sid= -p $$)"; echo err >&2; echo $$ >"$0"`, dir + "/pid"}, stdin: r, log: log})
	r.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !within(5*time.Second, func() bool { _, err := os.Stat(dir + "/pid"); return err == nil && syscall.Kill(pid, 0) != nil }) {
		t.Fatal("it did not run and end (it is reaped when it ends)")
	}
	data, _ := os.ReadFile(log)
	if got := string(data); !strings.HasPrefix(got, "before\nfrom stdin\nsid ") || !strings.HasSuffix(got, "\nerr\n") {
		t.Fatalf("log: %q", got)
	}
	if sid, _ := unix.Getsid(os.Getpid()); strings.Contains(string(data), "sid "+strconv.Itoa(sid)+"\n") {
		t.Fatal("it runs in this test's session: a terminal closing would hang it up")
	}
	if fi, _ := os.Stat(log); fi.Mode().Perm() != 0o600 {
		t.Fatalf("log is %v", fi.Mode().Perm())
	}

	out, _ := os.Create(dir + "/out")
	pid, err = start(process{argv: []string{"sh", "-c", "cat; echo to stdout; echo to log >&2"}, stdout: out, log: log, fresh: true})
	out.Close()
	if err != nil || !within(5*time.Second, func() bool { return syscall.Kill(pid, 0) != nil }) {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(log)
	got, _ := os.ReadFile(dir + "/out")
	if string(data) != "to log\n" || string(got) != "to stdout\n" {
		t.Fatalf("a fresh log starts empty, stdin is empty, stdout goes where asked: %q %q", data, got)
	}
	if _, err = start(process{argv: []string{dir + "/nothing"}, log: log}); err == nil {
		t.Fatal("a program that is not there")
	}
	if _, err = start(process{argv: []string{"true"}, log: dir + "/no/such/folder/log"}); err == nil {
		t.Fatal("a log that cannot be opened")
	}
}

func TestTheRealSystemUsesTheNamedTailscaleAndTmuxSocket(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/ts", []byte("#!/bin/sh\necho \"ts $*\"\n"), 0o755)
	os.WriteFile(dir+"/tmux", []byte("#!/bin/sh\necho \"tmux $*\"\n"), 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	env := map[string]string{"IROOST_TAILSCALE": dir + "/ts", "IROOST_TMUX_SOCKET": "iroost-p3-remote-test"}
	e := &cli.Env{Getenv: func(k string) string { return env[k] }, Paths: profile.Paths{State: "/s/iroost", Config: "/c"}}
	s := newSystem(e)
	if s.rdir != "/s/iroost/remote" || s.tsBin != dir+"/ts" || !s.tsOK() || s.me != os.Getpid() {
		t.Fatalf("%+v", s)
	}
	if out, err := s.ts("serve", "status", "--json"); err != nil || string(out) != "ts serve status --json\n" {
		t.Fatalf("%q %v", out, err)
	}
	if out, _ := s.tmux("list-sessions"); out != "tmux -L iroost-p3-remote-test list-sessions\n" {
		t.Fatalf("%q", out)
	}
	delete(env, "IROOST_TMUX_SOCKET")
	if out, _ := newSystem(e).tmux("list-sessions"); out != "tmux -L iroost list-sessions\n" {
		t.Fatalf("the layouts' server is iroost: %q", out)
	}
	if !s.has("tmux") || s.has("no-such-program-here") {
		t.Fatal("has")
	}
	c := exec.Command("sleep", "62")
	c.Start()
	defer c.Wait()
	if !s.alive(c.Process.Pid) || s.alive(0) {
		t.Fatal("alive")
	}
	s.signal(c.Process.Pid, syscall.SIGKILL)
	c.Wait()
	if s.alive(c.Process.Pid) {
		t.Fatal("signal did not end it")
	}
	env["IROOST_TAILSCALE"] = dir + "/none"
	if newSystem(e).tsOK() {
		t.Fatal("a Tailscale that is not there")
	}
	t0 := time.Now()
	s.sleep(time.Millisecond)
	if !s.now().After(t0) {
		t.Fatal("the clock")
	}
}

func TestChildrenOfAProcessAreSignalledToo(t *testing.T) {
	dir := t.TempDir()
	c := exec.Command("sh", "-c", `sleep 63 & echo $! >"$0"; wait`, dir+"/child")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	if !within(3*time.Second, func() bool { _, err := os.Stat(dir + "/child"); return err == nil }) {
		t.Fatal("no child")
	}
	time.Sleep(50 * time.Millisecond)
	data, _ := os.ReadFile(dir + "/child")
	child, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	newSystem(&cli.Env{Getenv: func(string) string { return "" }}).children(c.Process.Pid, syscall.SIGKILL)
	if !within(3*time.Second, func() bool { return syscall.Kill(child, 0) != nil }) {
		syscall.Kill(child, syscall.SIGKILL)
		t.Fatal("the child still runs")
	}
}

func TestTheKeeperPublishesTheGatewaysAddressAndEndsServeWithTheGateway(t *testing.T) {
	w := newWorld(t)
	r, pw, _ := os.Pipe()
	w.e.Stdin = r
	done, serving := make(chan int), make(chan bool)
	w.start = func(p process) (int, error) {
		w.started = append(w.started, p)
		w.procs[77] = strings.Join(p.argv, " ")
		close(serving)
		return 77, nil
	}
	go func() { done <- run(w.system, []string{"keep", u1}) }()
	pw.WriteString("ready 127.0.0.1:4321\n")
	<-serving
	select {
	case <-done:
		t.Fatal("the keeper left while the gateway still runs")
	case <-time.After(100 * time.Millisecond):
	}
	pw.Close() // the gateway ended, however it did
	if code := <-done; code != 0 || !reflect.DeepEqual(w.signals, []string{"children of 77:2", "77:2"}) {
		t.Fatalf("code %d, signals %v", code, w.signals)
	}
	if w.read("gw.out") != "ready 127.0.0.1:4321" || w.read("serve.pid") != "77" {
		t.Fatalf("gw.out %q, serve.pid %q", w.read("gw.out"), w.read("serve.pid"))
	}
	want := process{argv: []string{"/x/tailscale", "serve", "--yes", "--https=443", "--set-path", "/" + u1, "http://127.0.0.1:4321/" + u1},
		log: filepath.Join(w.rdir, "serve.out"), fresh: true}
	if !reflect.DeepEqual(w.started, []process{want}) {
		t.Fatalf("%+v", w.started)
	}
}

func TestTheKeeperPublishesNothingForAGatewayThatNeverGotReady(t *testing.T) {
	w := newWorld(t)
	w.e.Stdin = strings.NewReader("")
	if code := run(w.system, []string{"keep", u1}); code != 0 || w.started != nil || w.exists("serve.pid") || !w.exists("gw.out") {
		t.Fatal("no ready line: no serve")
	}
	w.e.Stdin = strings.NewReader("ready\n")
	w.start = func(process) (int, error) { return 0, os.ErrNotExist }
	if code := run(w.system, []string{"keep", u1}); code != 1 || w.exists("serve.pid") {
		t.Fatal("a serve that cannot start fails the keeper")
	}
}
