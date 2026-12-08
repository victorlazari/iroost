package remote

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

// The test binary stands in for two programs, by the name it is started under: iroost (its remote command, with a
// clipboard and a notifier that write to files) and ttyd (a Unix socket that answers).
func TestMain(m *testing.M) {
	switch filepath.Base(os.Args[0]) {
	case "iroost":
		Clip = func(text string) { os.WriteFile(os.Getenv("FAKE_DIR")+"/clip", []byte(text), 0o600) }
		Notify = func(_, _, body, group string) {
			f, _ := os.OpenFile(os.Getenv("FAKE_DIR")+"/alerts", os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
			fmt.Fprintln(f, group+": "+body)
			f.Close()
		}
		e := &cli.Env{Getenv: os.Getenv, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Home: os.Getenv("HOME"),
			Paths: profile.PathsFromEnv(os.Getenv), Self: os.Args[0]}
		os.Exit(Verbs()["remote"](e, os.Args[2:]))
	case "ttyd":
		l, err := net.Listen("unix", os.Args[2]) // ttyd -i SOCKET ...
		if err != nil {
			os.Exit(1)
		}
		_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "ttyd") }))
	}
	os.Exit(m.Run())
}

const fakeTailscale = `#!/bin/sh
S=$FAKE_DIR
case "$1 $2" in
"status --json") cat "$S/status.json" ;;
"serve status") if [ -e "$S/route" ]; then cat "$S/route"; else echo '{}'; fi ;;
"serve --yes")
  printf '{"Foreground":{"x":{"Web":{"m.ts.net:443":{"Handlers":{"%s":{"Proxy":"%s"}}}}}}}' "$5" "$6" >"$S/route"
  trap 'rm -f "$S/route"; exit 0' INT TERM
  while :; do sleep 0.1; done ;;
"serve reset"|"serve --https=443") rm -f "$S/route" ;;
"version "*) echo 1.99.0 ;;
esac
`

type install struct {
	t   *testing.T
	dir string
	env []string
}

// newInstall is a home of its own with stand-ins first on PATH: nothing here reaches Tailscale, ttyd, tmux, the
// clipboard or a person's files.
func newInstall(t *testing.T) *install {
	t.Helper()
	if testing.Short() {
		t.Skip("starts real processes")
	}
	dir, err := os.MkdirTemp("/tmp", "ir") // short: a Unix socket's path has about 100 characters
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	bin := filepath.Join(dir, "bin")
	must(t, os.MkdirAll(bin, 0o755))
	self, err := os.Executable()
	must(t, err)
	must(t, os.Symlink(self, bin+"/iroost"))
	must(t, os.Symlink(self, bin+"/ttyd"))
	must(t, os.WriteFile(bin+"/tailscale", []byte(fakeTailscale), 0o755))
	must(t, os.WriteFile(bin+"/tmux", []byte("#!/bin/sh\nexit 1\n"), 0o755))
	must(t, os.WriteFile(dir+"/status.json", []byte(`{"BackendState":"Running","CertDomains":["m.ts.net"],"Self":{"DNSName":"m.ts.net.","UserID":1},"User":{"1":{"LoginName":"ana@x.com"}}}`), 0o644))
	i := &install{t: t, dir: dir, env: []string{"HOME=" + dir, "PATH=" + bin + ":/usr/bin:/bin", "FAKE_DIR=" + dir, "IROOST_TAILSCALE=" + bin + "/tailscale",
		"IROOST_REMOTE_LISTENER=serve", // the real gateway here must never join a real tailnet: tsnet is tested with a fake one
		"IROOST_TMUX_SOCKET=iroost-p3-remote-" + strconv.Itoa(os.Getpid()), "TZ=UTC"}}
	t.Cleanup(func() {
		i.run("", "off")
		for _, pid := range i.pids() {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	return i
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (i *install) run(stdin string, args ...string) (stdout, stderr string, code int) {
	c := exec.Command(i.dir+"/bin/iroost", append([]string{"remote"}, args...)...)
	c.Env = i.env
	c.Stdin = strings.NewReader(stdin)
	var o, e bytes.Buffer
	c.Stdout, c.Stderr = &o, &e
	t0 := time.Now()
	err := c.Run()
	i.t.Logf("%v took %v", args, time.Since(t0).Round(time.Millisecond))
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		i.t.Fatal(err)
	}
	return o.String(), e.String(), code
}

func (i *install) rdir() string { return i.dir + "/.cache/iroost/remote" }

func (i *install) session() session {
	data, _ := os.ReadFile(i.rdir() + "/session")
	return parseSession(string(data))
}

// pids are the processes this install started, from its session file and its keeper's.
func (i *install) pids() []int {
	rs := i.session()
	var out []int
	for _, k := range []string{"watchpid", "servepid", "gwpid", "ttydpid"} {
		if n, _ := strconv.Atoi(rs[k]); n > 1 {
			out = append(out, n)
		}
	}
	return out
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func within(d time.Duration, ok func() bool) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return true
		}
	}
	return ok()
}

func (i *install) file(name string) string {
	data, _ := os.ReadFile(i.dir + "/" + name)
	return string(data)
}

func TestARemoteFromOnToOffWithRealProcesses(t *testing.T) {
	i := newInstall(t)
	if out, _, code := i.run("", "status"); out != "remote: off\n" || code != 0 {
		t.Fatalf("before: %q %d", out, code)
	}
	// The allowlist is asked for: Enter takes this machine's login.
	out, errs, code := i.run("\n", "on", "--ttl", "1h")
	if code != 0 {
		t.Fatalf("on: code %d\n%s\n%s\n%s", code, out, errs, i.logs())
	}
	rs := i.session()
	u, pw := rs["uuid"], rs["password"]
	if !regexp.MustCompile(`^remote: on, for ana@x\.com until \d\d:\d\d; idle browsers log out after 30m\n  url:      https://m\.ts\.net/`+u+`/\n  password: `+pw+`\ncopied the URL`).MatchString(out) ||
		!isUUID(u) || len(pw) != 16 || !strings.Contains(errs, "[ana@x.com]") || i.file("clip") != rs["url"] {
		t.Fatalf("on said:\n%s\n%s", out, errs)
	}
	first := i.pids()
	if len(first) != 4 {
		t.Fatalf("the session names four processes: %v", rs)
	}
	for _, pid := range first {
		if !alive(pid) {
			t.Fatalf("pid %d is not running\n%s", pid, i.logs())
		}
	}
	for what, key := range map[string]string{"watch": "watchpid", "serve": "servepid", "gw": "gwpid", "ttyd": "ttydpid"} {
		pid, _ := strconv.Atoi(rs[key])
		if !ours(psArgs(pid), what, u) {
			t.Errorf("%s (pid %d) is not recognized: %q", what, pid, psArgs(pid))
		}
	}
	if strings.Contains(psArgs(first[2]), pw) {
		t.Fatal("the password is in the gateway's command line")
	}
	if fi, _ := os.Stat(i.rdir() + "/session"); fi.Mode().Perm() != 0o600 {
		t.Fatalf("the session file is %v", fi.Mode().Perm())
	}
	if out, _, _ = i.run("", "status"); !strings.Contains(out, "remote: on\n") || !strings.Contains(out, "logins:   none yet") ||
		!strings.Contains(out, "ttyd:     pid "+rs["ttydpid"]+", 0 browser(s) connected") || strings.Contains(out, pw) {
		t.Fatalf("status:\n%s", out)
	}
	if out, _, _ = i.run("", "who"); out != "signed in: none\nbrowsers open now: 0\n" {
		t.Fatalf("who: %q", out)
	}
	if out, _, _ = i.run("", "password"); out != "copied the password\n" || i.file("clip") != pw {
		t.Fatalf("password: %q", out)
	}
	if _, errs, code = i.run("", "on", "--allow", "x@y"); code != 1 || !strings.Contains(errs, "remote is already on") {
		t.Fatalf("on twice: %d %q", code, errs)
	}

	out, errs, code = i.run("", "rotate")
	now := i.session()
	if code != 0 || !strings.Contains(out, "rotated: every browser was logged out; the URL is the same\n  password: "+now["password"]) ||
		now["password"] == pw || now["uuid"] != u || now["ttydpid"] != rs["ttydpid"] || now["gwpid"] == rs["gwpid"] || now["expires"] != rs["expires"] {
		t.Fatalf("rotate: code %d\n%s\n%s\n%s", code, out, errs, i.logs())
	}
	if alive(first[0]) || alive(first[1]) || alive(first[2]) || !alive(first[3]) {
		t.Fatal("rotate ends the old watcher, serve and gateway, and keeps ttyd")
	}
	second := i.pids()

	if out, errs, code = i.run("", "off"); out != "remote: off (unpublished, stopped)\n" || code != 0 {
		t.Fatalf("off: %q %q %d", out, errs, code)
	}
	if !within(3*time.Second, func() bool {
		for _, pid := range second {
			if alive(pid) {
				return false
			}
		}
		return true
	}) {
		t.Fatalf("still running after off: %v", second)
	}
	if _, err := os.Stat(i.rdir() + "/session"); err == nil || i.file("route") != "" {
		t.Fatal("off leaves no session file and no route")
	}
	if i.file("alerts") != "" {
		t.Fatalf("an off you type is never alerted: %q", i.file("alerts"))
	}
}

func TestThePathNeverOutlivesAGatewayThatIsKilled(t *testing.T) {
	i := newInstall(t)
	if out, errs, code := i.run("", "on", "--allow", "ana@x.com"); code != 0 {
		t.Fatalf("on: %d\n%s\n%s\n%s", code, out, errs, i.logs())
	}
	rs := i.session()
	pids := i.pids()
	gw, _ := strconv.Atoi(rs["gwpid"])
	if i.file("route") == "" {
		t.Fatal("not published")
	}
	must(t, syscall.Kill(gw, syscall.SIGKILL))
	if !within(15*time.Second, func() bool {
		_, err := os.Stat(i.rdir() + "/session")
		return err != nil && i.file("route") == "" && !alive(pids[0]) && !alive(pids[1]) && !alive(pids[3])
	}) {
		t.Fatalf("the watcher and the keeper did not turn it off: route %q, alive %v %v %v\n%s", i.file("route"), alive(pids[0]), alive(pids[1]), alive(pids[3]), i.logs())
	}
	if i.file("alerts") != "iroost-remote-stopped: the gateway stopped; turned off\n" {
		t.Fatalf("alerts: %q", i.file("alerts"))
	}
	if out, _, _ := i.run("", "status"); out != "remote: off\n" {
		t.Fatalf("status after: %q", out)
	}
}

func (i *install) logs() string {
	var b strings.Builder
	for _, f := range []string{"remote.log", "ttyd.log", "serve.out", "gw.out"} {
		data, _ := os.ReadFile(i.rdir() + "/" + f)
		fmt.Fprintf(&b, "--- %s\n%s", f, data)
	}
	return b.String()
}
