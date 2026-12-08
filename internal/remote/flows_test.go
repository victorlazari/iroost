package remote

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

// world is a computer made of maps: its processes, what Tailscale routes, the tmux layouts.
type world struct {
	*system
	out, errs bytes.Buffer
	procs     map[int]string // pid => command line
	deaf      map[int]bool   // processes that only KILL ends
	signals   []string
	routes    string // what `tailscale serve status --json` prints; "!" makes it fail
	status    string // what `tailscale status --json` prints
	tsCalls   []string
	offWorks  bool // `serve ... off` drops the route
	layouts   string
	killed    []string
	started   []process
	clock     time.Time
	env       map[string]string
	prefs     string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	dir := t.TempDir()
	w := &world{procs: map[int]string{}, deaf: map[int]bool{}, routes: "{}", clock: at("10:00:00"), env: map[string]string{"USER": "ana", "IROOST_REMOTE_LISTENER": "serve"},
		status: `{"BackendState":"Running","CertDomains":["m.ts.net"],"Self":{"DNSName":"m.ts.net.","UserID":1},"User":{"1":{"LoginName":"ana@x.com"}}}`}
	e := &cli.Env{Stdout: &w.out, Stderr: &w.errs, Stdin: strings.NewReader(""), Getenv: func(k string) string { return w.env[k] },
		Paths: profile.Paths{Config: filepath.Join(dir, "config"), State: filepath.Join(dir, "state")}, Self: "/x/iroost"}
	w.system = &system{e: e, rdir: filepath.Join(dir, "state", "remote"), goos: "linux", me: 1, tsBin: "/x/tailscale",
		now:   func() time.Time { return w.clock },
		sleep: func(d time.Duration) { w.clock = w.clock.Add(d) },
		args:  func(pid int) string { return w.procs[pid] },
		alive: func(pid int) bool { return w.procs[pid] != "" },
		signal: func(pid int, sig syscall.Signal) {
			w.signals = append(w.signals, fmt.Sprintf("%d:%d", pid, sig))
			if sig == syscall.SIGKILL || !w.deaf[pid] {
				delete(w.procs, pid)
			}
		},
		children: func(pid int, sig syscall.Signal) {
			w.signals = append(w.signals, fmt.Sprintf("children of %d:%d", pid, sig))
		},
		tsOK: func() bool { return true },
		ts: func(args ...string) ([]byte, error) {
			call := strings.Join(args, " ")
			w.tsCalls = append(w.tsCalls, call)
			switch {
			case call == "status --json":
				return []byte(w.status), nil
			case call == "serve status --json" && w.routes == "!":
				return nil, errors.New("not running")
			case call == "serve status --json":
				return []byte(w.routes), nil
			case call == "version":
				return []byte("1.99.0\n  tailscale commit: abc\n"), nil
			case call == "debug prefs" && w.prefs == "":
				return nil, errors.New("no")
			case call == "debug prefs":
				return []byte(w.prefs), nil
			case (strings.HasSuffix(call, " off") && w.offWorks) || call == "serve reset":
				w.routes = "{}"
			}
			return nil, nil
		},
		tmux: func(args ...string) (string, error) {
			if args[0] == "kill-session" {
				w.killed = append(w.killed, args[2])
			}
			return w.layouts, nil
		},
		has:   func(p string) bool { return p == "ttyd" },
		start: func(p process) (int, error) { w.started = append(w.started, p); return 900 + len(w.started), nil },
	}
	if err := os.MkdirAll(w.rdir, 0o700); err != nil {
		t.Fatal(err)
	}
	return w
}

func route(uuid string) string {
	return `{"Foreground":{"s":{"Web":{"m.ts.net:443":{"Handlers":{"/` + uuid + `":{}}}}}}}`
}

// running puts a whole remote in the world: its four processes, its route and its session file.
func (w *world) running() session {
	w.procs[11] = "/x/iroost remote watch " + u1
	w.procs[12] = "/x/tailscale serve --yes --https=443 --set-path /" + u1 + " unix:" + w.rdir + "/gw.sock"
	w.procs[13] = "/x/iroost remote serve --listen s --base /" + u1 + "/ --allow ana@x.com"
	w.procs[14] = "ttyd -i s -b /" + u1 + " -W"
	w.routes = route(u1)
	rs := session{"uuid": u1, "host": "m.ts.net", "url": "https://m.ts.net/" + u1 + "/", "password": "secretsecret1", "allow": "ana@x.com",
		"watchpid": "11", "servepid": "12", "gwpid": "13", "ttydpid": "14", "expires": itoa(w.clock.Unix() + 3600), "idle": "30m", "auditpos": "0"}
	w.save(rs)
	return rs
}

func TestStopSignalsOnlyAProcessThatIsStillOurs(t *testing.T) {
	w := newWorld(t)
	w.procs[5] = "vim notes"
	w.stop("5", "gw", u1)
	w.stop("", "gw", u1)
	w.stop("0", "gw", u1)
	w.stop("x", "gw", u1)
	if w.signals != nil || w.procs[5] == "" {
		t.Fatalf("a reused PID was signalled: %v", w.signals)
	}
	rs := w.running()
	w.stop(rs["gwpid"], "gw", u1)
	if !reflect.DeepEqual(w.signals, []string{"13:15"}) {
		t.Fatalf("the gateway gets TERM: %v", w.signals)
	}
}

func TestServeIsEndedWithIntAndItsChildrenToo(t *testing.T) {
	w := newWorld(t)
	w.running()
	w.stop("12", "serve", u1)
	if !reflect.DeepEqual(w.signals, []string{"children of 12:2", "12:2"}) {
		t.Fatalf("%v", w.signals)
	}
}

func TestAProcessThatIgnoresTheSignalIsKilledAfterFiveSeconds(t *testing.T) {
	w := newWorld(t)
	w.running()
	w.deaf[14] = true
	t0 := w.clock
	w.stop("14", "ttyd", u1)
	if !reflect.DeepEqual(w.signals, []string{"14:15", "children of 14:9", "14:9"}) || w.clock.Sub(t0) != 5*time.Second {
		t.Fatalf("%v after %v", w.signals, w.clock.Sub(t0))
	}
}

func TestOffStopsEverythingUnpublishesAndRemovesTheSession(t *testing.T) {
	w := newWorld(t)
	w.running()
	w.layouts = "iroost-1 " + u1 + "\niroost-2 other\niroost-3 \niroost-4 " + u1 + "\n"
	for _, f := range []string{"gw.sock", "ttyd.sock", u1 + ".last", "gw.out", "serve.out", "serve.pid", "audit.log", "remote.log"} {
		os.WriteFile(w.file(f), []byte("x"), 0o600)
	}
	// The route goes when serve ends, as Tailscale drops a foreground path.
	w.children = func(int, syscall.Signal) { w.routes = "{}" }
	if code := run(w.system, []string{"off"}); code != 0 || w.out.String() != "remote: off (unpublished, stopped)\n" {
		t.Fatalf("code %d, %q, %q", code, w.out.String(), w.errs.String())
	}
	if len(w.procs) != 0 {
		t.Fatalf("still running: %v", w.procs)
	}
	if !reflect.DeepEqual(w.killed, []string{"=iroost-1", "=iroost-4"}) {
		t.Fatalf("browsers' layouts ended: %v", w.killed)
	}
	left, _ := filepath.Glob(w.rdir + "/*")
	for i := range left {
		left[i] = filepath.Base(left[i])
	}
	if !reflect.DeepEqual(left, []string{"audit.log", "lock", "remote.log"}) {
		t.Fatalf("left behind: %v", left)
	}
	w.out.Reset()
	if code := run(w.system, []string{"off"}); code != 0 || w.out.String() != "remote: off\n" {
		t.Fatalf("again: code %d, %q", code, w.out.String())
	}
}

func TestOffNeverStopsTheProcessThatRunsIt(t *testing.T) {
	w := newWorld(t)
	rs := w.running()
	w.me = 11 // the watcher turning its own remote off
	w.routes = "{}"
	if err := w.off(rs); err != nil || w.procs[11] == "" || len(w.procs) != 1 {
		t.Fatalf("%v %v", err, w.procs)
	}
}

func TestARouteThatStaysIsTakenOffThenResetOnlyWhenItIsTheSoleRoute(t *testing.T) {
	w := newWorld(t)
	rs := w.running()
	w.offWorks = true
	if err := w.off(rs); err != nil || !contains(w.tsCalls, "serve --https=443 --set-path /"+u1+" off") || contains(w.tsCalls, "serve reset") {
		t.Fatalf("%v %v", err, w.tsCalls)
	}
	w = newWorld(t)
	rs = w.running() // off does nothing for a foreground route whose client is gone
	if err := w.off(rs); err != nil || !contains(w.tsCalls, "serve reset") {
		t.Fatalf("%v %v", err, w.tsCalls)
	}
}

func TestOffKeepsTheSessionAndSaysHowWhenThePathCannotBeUnpublished(t *testing.T) {
	for name, routes := range map[string]string{
		"someone else serves too": `{"TCP":{},"Web":{"m.ts.net:443":{"Handlers":{"/` + u1 + `":{},"/mine":{}}}}}`,
		"Tailscale cannot say":    "!",
	} {
		w := newWorld(t)
		w.running()
		w.routes = routes
		code := run(w.system, []string{"off"})
		want := "iroost: could not unpublish https://m.ts.net/" + u1 + "/ (is Tailscale running?); everything else is stopped; kept " +
			w.rdir + "/session. Run iroost remote off again, or: tailscale serve --https=443 --set-path /" + u1 + " off\n"
		if code != 1 || w.errs.String() != want || !w.exists("session") || w.out.Len() != 0 || contains(w.tsCalls, "serve reset") {
			t.Errorf("%s: code %d, stderr %q, stdout %q, calls %v", name, code, w.errs.String(), w.out.String(), w.tsCalls)
		}
		w.out.Reset()
		if code := run(w.system, []string{"status"}); code != 1 || !strings.Contains(w.out.String(), "remote: off, but its path may still be published (above)") {
			t.Errorf("%s: status: code %d, %q", name, code, w.out.String())
		}
		if code := run(w.system, []string{"on", "--allow", "a@b"}); code != 1 || !strings.Contains(w.errs.String(), "iroost: remote on: the last remote is still published (above)") {
			t.Errorf("%s: on: code %d, %q", name, code, w.errs.String())
		}
	}
}

func TestAStaleSessionIsCleanedUpAndReadsAsOff(t *testing.T) {
	w := newWorld(t)
	w.running()
	delete(w.procs, 13) // the gateway is gone: a reboot, or it expired
	w.children = func(int, syscall.Signal) { w.routes = "{}" }
	if code := run(w.system, []string{"status"}); code != 0 || w.out.String() != "remote: off\n" || w.exists("session") || len(w.procs) != 0 {
		t.Fatalf("code %d, %q, procs %v", code, w.out.String(), w.procs)
	}
	if w.lock != nil {
		t.Fatal("the lock is released when the caller did not hold it")
	}
	for _, verb := range []string{"url", "password", "who", "rotate"} {
		w.errs.Reset()
		if code := run(w.system, []string{verb}); code != 1 || w.errs.String() != "iroost: remote is off\n" {
			t.Errorf("%s: code %d, %q", verb, code, w.errs.String())
		}
	}
	os.WriteFile(w.file("session"), []byte("url=x\n"), 0o600) // no UUID: not a session
	if _, on, _ := w.live(); on || w.exists("session") {
		t.Fatal("a session file without a UUID is removed")
	}
}

func TestStatusUrlPasswordAndWhoOfARunningRemote(t *testing.T) {
	w := newWorld(t)
	rs := w.running()
	w.layouts = "iroost-9 " + u1 + "\n"
	os.WriteFile(w.file("audit.log"), []byte("2026-12-06T09:59:00Z login user=ana@x.com sid=aa11bb22\n"), 0o600)
	var clips []string
	defer func(old func(string)) { Clip = old }(Clip)
	Clip = func(s string) { clips = append(clips, s) }
	for _, args := range [][]string{{"status"}, nil} {
		w.out.Reset()
		if code := run(w.system, args); code != 0 || !strings.Contains(w.out.String(), "remote: on\n  url:      "+rs["url"]) ||
			!strings.Contains(w.out.String(), "ttyd:     pid 14, 1 browser(s) connected") || strings.Contains(w.out.String(), rs["password"]) {
			t.Fatalf("%v: code %d:\n%s", args, code, w.out.String())
		}
	}
	w.out.Reset()
	run(w.system, []string{"url"})
	run(w.system, []string{"password"})
	run(w.system, []string{"who"})
	want := "copied the URL: " + rs["url"] + "\ncopied the password\nsigned in: 1\n  ana@x.com since 09:59\nbrowsers open now: 1\n"
	if w.out.String() != want || !reflect.DeepEqual(clips, []string{rs["url"], rs["password"]}) {
		t.Fatalf("%q, clips %d", w.out.String(), len(clips))
	}
	if strings.Contains(w.out.String(), rs["password"]) {
		t.Fatal("the password is copied, never printed")
	}
	if code := run(w.system, []string{"on", "--allow", "a@b"}); code != 1 || !strings.HasSuffix(w.errs.String(), "iroost: remote is already on (iroost remote off turns it off)\n") {
		t.Fatalf("on twice: %d %q", code, w.errs.String())
	}
}

func TestAnUnknownSubcommandSaysTheUsage(t *testing.T) {
	w := newWorld(t)
	for _, args := range [][]string{{"build"}, {"nope"}, {"watch"}, {"watch", "x"}, {"keep", "../x"}} {
		w.errs.Reset()
		if code := run(w.system, args); code != 1 || !strings.HasPrefix(w.errs.String(), "iroost: usage: iroost remote ") {
			t.Errorf("%v: code %d, %q", args, code, w.errs.String())
		}
	}
}

func TestOnRefusesBeforeAnythingStarts(t *testing.T) {
	cases := []struct {
		name string
		set  func(w *world)
		args []string
		want string
	}{
		{"a bad option", nil, []string{"--nope"}, onUsage},
		{"a short password", func(w *world) { w.env["IROOST_REMOTE_PWLEN"] = "8" }, nil, "IROOST_REMOTE_PWLEN must be 12 or more (got 8)"},
		{"a bad ttl", nil, []string{"--ttl", "soon"}, "--ttl takes hours, minutes or seconds, like 8h, 90m or 1h30m (got soon)"},
		{"a bad ttl variable", func(w *world) { w.env["IROOST_REMOTE_TTL"] = "0m" }, nil, "IROOST_REMOTE_TTL must be more than 0"},
		{"a ttl past a day", func(w *world) { w.env["IROOST_REMOTE_TTL"] = "8760h" }, nil, "IROOST_REMOTE_TTL is at most 24h: a shell open to the browser for longer is a shell left behind"},
		{"a bad idle", func(w *world) { w.env["IROOST_REMOTE_IDLE"] = "x" }, nil, "IROOST_REMOTE_IDLE takes hours, minutes or seconds, like 8h, 90m or 1h30m (got x)"},
		{"no Tailscale", func(w *world) { w.tsOK = func() bool { return false } }, nil, "remote needs Tailscale (tailscale.com/download)"},
		{"Tailscale stopped", func(w *world) { w.status = `{"BackendState":"Stopped"}` }, nil, "Tailscale is not connected (Stopped): open Tailscale, or run tailscale up"},
		{"no HTTPS", func(w *world) { w.status = `{"BackendState":"Running","Self":{"DNSName":"m.ts.net."}}` }, nil,
			"turn on HTTPS in the Tailscale admin console: DNS → HTTPS Certificates (login.tailscale.com/admin/dns)"},
		{"no ttyd", func(w *world) { w.has = func(string) bool { return false } }, nil, "remote needs ttyd: brew install ttyd (Linux: apt install ttyd, or github.com/tsl0922/ttyd)"},
		{"Funnel on", func(w *world) { w.routes = `{"AllowFunnel":{"m.ts.net:443":true}}` }, nil,
			"Funnel is on for m.ts.net:443, which would put the panel on the internet: turn it off (tailscale funnel reset)"},
		{"Funnel unknown", func(w *world) { w.routes = "!" }, nil, "could not read tailscale serve status --json, so cannot check Funnel is off: not publishing"},
		{"nobody allowed", nil, []string{"--allow", " , "}, "remote on: no login allowed in"},
		{"not a login", nil, []string{"--allow", "ana"}, "not a Tailscale login (like you@example.com): ana"},
	}
	for _, c := range cases {
		w := newWorld(t)
		if c.set != nil {
			c.set(w)
		}
		args := c.args
		if args == nil {
			args = []string{"--allow", "ana@x.com"}
		}
		code := run(w.system, append([]string{"on"}, args...))
		if code != 1 || w.errs.String() != "iroost: "+c.want+"\n" || w.started != nil || w.exists("session") {
			t.Errorf("%s: code %d, stderr %q, started %d", c.name, code, w.errs.String(), len(w.started))
		}
	}
}

func TestOnAsksWhoIsAllowedSuggestingTheLastAnswerThenThisMachinesLogin(t *testing.T) {
	w := newWorld(t)
	if got := w.askAllow("ana@x.com"); got != "ana@x.com" || w.errs.String() != "Tailscale logins allowed in (comma-separated) [ana@x.com] " {
		t.Fatalf("%q %q", got, w.errs.String())
	}
	os.MkdirAll(w.e.Paths.Config, 0o700)
	os.WriteFile(w.e.Paths.Config+"/remote.conf", []byte("allow=bob@x.com\n"), 0o600)
	w.errs.Reset()
	if got := w.askAllow("ana@x.com"); got != "bob@x.com" || !strings.Contains(w.errs.String(), "[bob@x.com]") {
		t.Fatalf("%q %q", got, w.errs.String())
	}
	w.e.Stdin = strings.NewReader("Eve@X.com, bob@x.com\n")
	if got := normalAllow(w.askAllow("ana@x.com")); got != "eve@x.com,bob@x.com" {
		t.Fatal(got)
	}
}

// answering makes the world's processes behave: the gateway says ready, the keeper's serve publishes the route.
func (w *world) answering(ready string, publish bool) {
	w.start = func(p process) (int, error) {
		w.started = append(w.started, p)
		pid := 900 + len(w.started)
		w.procs[pid] = strings.Join(p.argv, " ")
		switch p.argv[2] {
		case "serve":
			if ready != "" {
				os.WriteFile(w.file("gw.out"), []byte(ready+"\n"), 0o600)
			} else {
				delete(w.procs, pid)
			}
		case "keep":
			delete(w.procs, pid) // it ends by itself, with the gateway
			if ready != "" {
				os.WriteFile(w.file("serve.pid"), []byte("950\n"), 0o600)
				w.procs[950] = "/x/tailscale serve --yes --https=443 --set-path /" + p.argv[3] + " " + keepTarget(ready, w.rdir, p.argv[3])
				if publish {
					w.routes = route(p.argv[3])
				} else {
					os.WriteFile(w.file("serve.out"), []byte("Access denied: serve config denied\nUse sudo\n"), 0o600)
					delete(w.procs, 950)
				}
			}
		}
		return pid, nil
	}
	w.children = func(pid int, _ syscall.Signal) {
		if pid == 950 {
			w.routes = "{}"
		}
	}
}

func TestOnStartsTtydTheGatewayItsKeeperAndTheWatcherAndSavesTheSession(t *testing.T) {
	w := newWorld(t)
	w.answering("ready", true)
	w.env["IROOST_REMOTE_IDLE"] = "10m"
	os.WriteFile(w.file("audit.log"), []byte(strings.Repeat("old line\n", 2500)), 0o644)
	var clip string
	defer func(old func(string)) { Clip = old }(Clip)
	Clip = func(s string) { clip = s }
	if code := run(w.system, []string{"on", "--allow=Ana@X.com,bob@github", "--ttl", "2h"}); code != 0 {
		t.Fatalf("code %d: %s", code, w.errs.String())
	}
	rs, ok := w.load()
	u := rs["uuid"]
	if !ok || !isUUID(u) || rs["url"] != "https://m.ts.net/"+u+"/" || len(rs["password"]) != 16 || rs["allow"] != "ana@x.com,bob@github" ||
		rs["host"] != "m.ts.net" || rs["idle"] != "10m" || rs.num("expires")-rs.num("started") != 7200 || rs["auditpos"] != "18000" ||
		rs["ttydpid"] != "901" || rs["gwpid"] != "902" || rs["servepid"] != "950" || rs["watchpid"] != "904" || rs["port"] != "" {
		t.Fatalf("session %v", rs)
	}
	if fi, _ := os.Stat(w.file("session")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("the session file is %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(w.file("audit.log")); fi.Size() != 18000 || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the audit trail keeps its last 2000 lines, 0600: %d %v", fi.Size(), fi.Mode().Perm())
	}
	if conf, _ := os.ReadFile(w.e.Paths.Config + "/remote.conf"); string(conf) != "allow=ana@x.com,bob@github\n" {
		t.Fatalf("%q", conf)
	}
	want := "remote: on, for ana@x.com,bob@github until 12:00; idle browsers log out after 10m\n  url:      " + rs["url"] + "\n  password: " + rs["password"] +
		"\ncopied the URL; iroost remote password copies the password, iroost remote off ends it\nAnyone who signs in can open a full shell as your user and run commands with your permissions.\n"
	if w.out.String() != want || clip != rs["url"] {
		t.Fatalf("%q", w.out.String())
	}
	gw := strings.Join(w.started[1].argv, " ")
	wantGW := "/x/iroost remote serve --listen " + w.rdir + "/gw.sock --stripped --host m.ts.net --upstream " + w.rdir + "/ttyd.sock --base /" + u +
		"/ --allow ana@x.com,bob@github --ttl 2h --log " + w.rdir + "/remote.log --audit " + w.rdir + "/audit.log --idle 10m --state " + w.e.Paths.State
	if gw != wantGW || strings.Contains(gw, rs["password"]) || w.started[1].stdin == nil || w.started[1].stdout == nil {
		t.Fatalf("gateway: %s", gw)
	}
	if got := strings.Join(w.started[2].argv, " "); got != "/x/iroost remote keep "+u || w.started[2].stdin == nil {
		t.Fatalf("keeper: %s", got)
	}
	if got := strings.Join(w.started[3].argv, " "); got != "/x/iroost remote watch "+u {
		t.Fatalf("watcher: %s", got)
	}
	if !ours(gw, "gw", u) || !ours(strings.Join(w.started[0].argv, " "), "ttyd", u) || !ours(strings.Join(w.started[3].argv, " "), "watch", u) {
		t.Fatal("what on starts must be recognized as this remote's")
	}
}

func TestTheCommandLinesOfTtydAndOfTheGatewayOnAMac(t *testing.T) {
	want := "ttyd -i /r/ttyd.sock -b /" + u1 + " -W -m 4 -t titleFixed=iroost env -u GHOSTTY_RESOURCES_DIR -u TERM_PROGRAM -u TMUX -u TMUX_PANE " +
		"-u COLUMNS -u LINES IROOST_SPLASH=0 IROOST_REMOTE=" + u1 + " /x/iroost open"
	if got := strings.Join(ttydArgv("/r", u1, "/x/iroost"), " "); got != want {
		t.Fatal(got)
	}
	got := strings.Join(gatewayArgv("/x/iroost", "darwin", "/r", "/s", session{"uuid": u1, "host": "h", "allow": "a@b", "idle": "30m"}, "8h"), " ")
	if !strings.HasPrefix(got, "/x/iroost remote serve --listen 127.0.0.1:0 --host h ") || strings.Contains(got, "--stripped") {
		t.Fatal(got)
	}
	if keepTarget("ready 127.0.0.1:5123", "/r", u1) != "http://127.0.0.1:5123/"+u1 || keepTarget("ready", "/r", u1) != "unix:/r/gw.sock" ||
		keepTarget("", "/r", u1) != "" || keepTarget("ready 10.0.0.1:1", "/r", u1) != "" || keepTarget("error", "/r", u1) != "" {
		t.Fatal("what serve proxies to comes from the gateway's ready line only")
	}
}

func TestOnTurnsEverythingOffAgainWhenAPieceDoesNotStart(t *testing.T) {
	w := newWorld(t)
	w.answering("", true)
	os.WriteFile(w.file("remote.log"), []byte("a\nb\nc\nthe password on stdin must have at least 12 characters\n"), 0o600)
	if code := run(w.system, []string{"on", "--allow", "ana@x.com"}); code != 1 ||
		w.errs.String() != "iroost: the gateway did not start: b c the password on stdin must have at least 12 characters \n" || w.exists("session") {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
	w = newWorld(t)
	w.answering("ready 127.0.0.1:4000", false)
	code := run(w.system, []string{"on", "--allow", "ana@x.com"})
	want := "iroost: serve needs root on Linux, or once: sudo tailscale set --operator=$USER\niroost: tailscale serve failed: Access denied: serve config denied Use sudo\n"
	if code != 1 || w.errs.String() != want || w.exists("session") || len(w.procs) != 0 {
		t.Fatalf("code %d, %q, procs %v", code, w.errs.String(), w.procs)
	}
	w = newWorld(t)
	w.answering("ready", true)
	n := 0
	inner := w.ts
	w.ts = func(args ...string) ([]byte, error) {
		// Funnel turned on between the first check and the publishing.
		if strings.Join(args, " ") == "serve status --json" && strings.Contains(w.routes, "Handlers") {
			n++
			return []byte(`{"AllowFunnel":{"m.ts.net:443":true},` + w.routes[1:]), nil
		}
		return inner(args...)
	}
	if code := run(w.system, []string{"on", "--allow", "ana@x.com"}); code != 1 || n == 0 ||
		w.errs.String() != "iroost: Funnel is on for m.ts.net:443, which would put the panel on the internet: turned remote off\n" {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
}

func TestRotateKeepsTheAddressAndExpiryAndGivesANewPassword(t *testing.T) {
	w := newWorld(t)
	rs := w.running()
	w.layouts = "iroost-1 " + u1 + "\n"
	os.WriteFile(w.file("audit.log"), []byte("0123456789\n"), 0o600)
	os.WriteFile(w.file(u1+".last"), []byte("mac/s"), 0o600)
	w.answering("ready", true)
	w.signal = func(pid int, _ syscall.Signal) {
		delete(w.procs, pid)
		if pid == 12 {
			w.routes = "{}"
		}
	}
	var clip string
	defer func(old func(string)) { Clip = old }(Clip)
	Clip = func(s string) { clip = s }
	w.clock = w.clock.Add(10 * time.Minute)
	if code := run(w.system, []string{"rotate"}); code != 0 {
		t.Fatalf("code %d: %s", code, w.errs.String())
	}
	now, _ := w.load()
	if now["uuid"] != u1 || now["url"] != rs["url"] || now["expires"] != rs["expires"] || now["ttydpid"] != "14" || now["password"] == rs["password"] ||
		len(now["password"]) != 16 || now["watchpos"] != "11" || now["rotated"] == "" || now["gwpid"] != "901" || now["watchpid"] != "903" {
		t.Fatalf("%v", now)
	}
	if w.procs[11] != "" || w.procs[13] != "" || w.procs[12] != "" || w.procs[14] == "" {
		t.Fatalf("the old watcher, gateway and serve end; ttyd stays: %v", w.procs)
	}
	if !reflect.DeepEqual(w.killed, []string{"=iroost-1"}) || !w.exists(u1+".last") {
		t.Fatal("every browser's layout is ended, its last pick kept")
	}
	if got := strings.Join(w.started[0].argv, " "); !strings.Contains(got, " --ttl 3000s ") {
		t.Fatalf("the new gateway lives until the same expiry: %s", got)
	}
	want := "rotated: every browser was logged out; the URL is the same\n  password: " + now["password"] + "\ncopied the password\n"
	if w.out.String() != want || clip != now["password"] {
		t.Fatalf("%q", w.out.String())
	}
}

func TestRotateRefusals(t *testing.T) {
	w := newWorld(t)
	rs := w.running()
	rs["expires"] = itoa(w.clock.Unix() + 59)
	w.save(rs)
	if code := run(w.system, []string{"rotate"}); code != 1 || w.errs.String() != "iroost: it expires in under a minute: iroost remote on after it ends\n" || len(w.procs) != 4 {
		t.Fatalf("%d %q", code, w.errs.String())
	}
	w = newWorld(t)
	w.running()
	w.env["IROOST_REMOTE_PWLEN"] = "3"
	if code := run(w.system, []string{"rotate"}); code != 1 || !strings.Contains(w.errs.String(), "IROOST_REMOTE_PWLEN must be 12 or more") || len(w.procs) != 4 {
		t.Fatalf("%d %q", code, w.errs.String())
	}
	w = newWorld(t)
	w.running()
	w.signal = func(pid int, _ syscall.Signal) { delete(w.procs, pid); w.routes = "{}" }
	w.start = func(process) (int, error) { return 0, errors.New("no more processes") }
	if code := run(w.system, []string{"rotate"}); code != 1 || w.exists("session") ||
		w.errs.String() != "iroost: rotate failed: the gateway did not start: no more processes; remote is off\n" {
		t.Fatalf("%d %q", code, w.errs.String())
	}
}

func TestTheWatcherAlertsAndTurnsEverythingOffWhenTheGatewayEnds(t *testing.T) {
	type alert struct{ title, sub, body, group string }
	var got []alert
	defer func(old func(a, b, c, d string)) { Notify = old }(Notify)
	Notify = func(a, b, c, d string) { got = append(got, alert{a, b, c, d}) }
	for name, c := range map[string]struct {
		set  func(w *world, tick int)
		want []alert
		said string
	}{
		"the gateway crashed": {func(w *world, tick int) {
			if tick == 2 {
				os.WriteFile(w.file("audit.log"), []byte("old login user=before@x.com\n2026-12-06T10:00:01Z login user=ana@x.com sid=aa\n"), 0o600)
			}
			if tick == 3 {
				delete(w.procs, 13)
			}
		}, []alert{{"iroost remote", "m", "ana@x.com logged in", "iroost-remote-login"}, {"iroost remote", "m", "the gateway stopped; turned off", "iroost-remote-stopped"}}, ""},
		"serve ended": {func(w *world, tick int) {
			if tick == 1 {
				delete(w.procs, 12)
			}
		}, []alert{{"iroost remote", "m", "tailscale serve ended; turned off", "iroost-remote-stopped"}}, ""},
		"the kill switch": {func(w *world, tick int) {
			if tick == 1 {
				os.WriteFile(w.file("audit.log"), []byte("old login user=before@x.com\nT failure user=eve@x.com\nT shutdown reason=killswitch\n"), 0o600)
				delete(w.procs, 13)
			}
		}, []alert{{"iroost remote", "m", "turned off: 20 wrong passwords", "iroost-remote-killswitch"}, {"iroost remote", "m", "1 wrong password (eve@x.com)", "iroost-remote-failure"}}, ""},
		"Funnel appears": {func(w *world, tick int) {
			if tick == 9 {
				w.routes = `{"AllowFunnel":{"m.ts.net:443":true},` + route(u1)[1:]
			}
		}, []alert{{"iroost remote", "m", "Funnel appeared; turned off", "iroost-remote-funnel"}},
			"iroost: Funnel is on for m.ts.net:443 (or Tailscale cannot say): turning remote off\n"},
	} {
		got = nil
		w := newWorld(t)
		rs := w.running()
		rs["host"], rs["auditpos"] = "m.ts.net", "28"
		w.save(rs)
		w.me = 11
		w.children = func(int, syscall.Signal) { w.routes = "{}" }
		w.offWorks = true
		tick := 0
		w.sleep = func(d time.Duration) {
			w.clock = w.clock.Add(d)
			if d == time.Second {
				tick++
				c.set(w, tick)
			}
		}
		if code := run(w.system, []string{"watch", u1}); code != 0 {
			t.Fatalf("%s: code %d %s", name, code, w.errs.String())
		}
		if !reflect.DeepEqual(got, c.want) || w.out.String() != c.said {
			t.Errorf("%s: alerts %v, said %q", name, got, w.out.String())
		}
		if w.exists("session") || w.procs[12] != "" || w.procs[13] != "" || w.procs[14] != "" {
			t.Errorf("%s: left on: %v", name, w.procs)
		}
	}
}

func TestTheWatcherIsQuietWhenToldToAndLeavesAnotherRemoteAlone(t *testing.T) {
	n := 0
	defer func(old func(a, b, c, d string)) { Notify = old }(Notify)
	Notify = func(a, b, c, d string) { n++ }
	w := newWorld(t)
	w.running()
	w.env["IROOST_REMOTE_NOTIFY"] = "0"
	delete(w.procs, 13)
	w.children = func(int, syscall.Signal) { w.routes = "{}" }
	if run(w.system, []string{"watch", u1}); n != 0 || w.exists("session") {
		t.Fatalf("IROOST_REMOTE_NOTIFY=0: %d alerts", n)
	}
	w = newWorld(t)
	w.running()
	other := "11111111-2222-4333-8444-555555555555"
	if code := run(w.system, []string{"watch", other}); code != 0 || n != 0 || len(w.procs) != 4 || !w.exists("session") {
		t.Fatal("a watcher of another remote does nothing")
	}
}

func TestAfterARotateTheWatcherStartsPastWhatWasAlerted(t *testing.T) {
	var bodies []string
	defer func(old func(a, b, c, d string)) { Notify = old }(Notify)
	Notify = func(_, _, body, _ string) { bodies = append(bodies, body) }
	w := newWorld(t)
	rs := w.running()
	first := "T login user=old@x.com sid=aa\n"
	os.WriteFile(w.file("audit.log"), []byte(first+"T login user=new@x.com sid=bb\n"), 0o600)
	rs["watchpos"] = strconv.Itoa(len(first))
	w.save(rs)
	delete(w.procs, 13)
	w.children = func(int, syscall.Signal) { w.routes = "{}" }
	run(w.system, []string{"watch", u1})
	if !reflect.DeepEqual(bodies, []string{"new@x.com logged in", "the gateway stopped; turned off"}) {
		t.Fatalf("%v", bodies)
	}
}

func TestOnlyOneRemoteCommandAtATime(t *testing.T) {
	w := newWorld(t)
	if err := w.acquire(); err != nil || w.acquire() != nil {
		t.Fatal(err)
	}
	other := newWorld(t)
	other.rdir = w.rdir
	t0 := other.clock
	err := other.acquire()
	if err == nil || err.Error() != "another iroost remote command is still running after 30 s (or "+w.rdir+"/lock cannot be locked)" || other.clock.Sub(t0) != 30*time.Second {
		t.Fatalf("%v after %v", err, other.clock.Sub(t0))
	}
	if code := run(other.system, []string{"off"}); code != 1 {
		t.Fatal("off waits for the lock, then fails")
	}
	w.release()
	if err := other.acquire(); err != nil {
		t.Fatal(err)
	}
	other.release()
	other.release()
	if fi, _ := os.Stat(w.rdir); fi.Mode().Perm() != 0o700 {
		t.Fatalf("the remote's folder is %v", fi.Mode().Perm())
	}
}

func texts(rs []check.Result) []string {
	var out []string
	for _, r := range rs {
		mark := map[check.Status]string{check.OK: "✓", check.Info: "·", check.Problem: "✗", check.Missing: "?"}[r.Status]
		line := mark + " " + r.Text
		if r.Hint != "" {
			line += " → " + r.Hint
		}
		out = append(out, line)
	}
	return out
}

func TestDoctorsLinesBeforeTheRemoteWasEverSetUpAreInformational(t *testing.T) {
	w := newWorld(t)
	w.tsOK = func() bool { return false }
	w.has = func(string) bool { return false }
	w.goos = "darwin"
	want := []string{"· no Tailscale → tailscale.com/download", "· no ttyd → brew install ttyd",
		"· expires after 8h, idle logout after 30m, 16-character password", "· off"}
	if got := texts(checks(w.system, func(string) string { return "" })); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
}

func TestDoctorsLinesOnceTheRemoteIsSetUp(t *testing.T) {
	w := newWorld(t)
	os.MkdirAll(w.e.Paths.Config, 0o700)
	os.WriteFile(w.e.Paths.Config+"/remote.conf", []byte("allow=a@b\n"), 0o600)
	w.status = `{"BackendState":"NeedsLogin","Self":{"DNSName":"m.ts.net."}}`
	w.routes = `{"AllowFunnel":{"m.ts.net:443":true}}`
	w.has = func(string) bool { return false }
	w.env["IROOST_REMOTE_TTL"], w.env["IROOST_REMOTE_IDLE"], w.env["IROOST_REMOTE_PWLEN"] = "soon", "0s", "4"
	want := []string{"✓ tailscale 1.99.0",
		"✗ Tailscale is not connected (NeedsLogin) → open Tailscale, or run tailscale up",
		"✗ HTTPS certificates are off → admin console: DNS → HTTPS Certificates (login.tailscale.com/admin/dns)",
		"✗ Funnel is on for m.ts.net:443 → remote refuses to publish while Funnel is on: tailscale funnel reset",
		"✗ no ttyd → apt install ttyd (or your distribution's ttyd package)",
		"✗ ana is not Tailscale's operator: tailscale serve needs root → sudo tailscale set --operator=$USER",
		"✗ IROOST_REMOTE_TTL=soon: remote on refuses it → hours, minutes or seconds, like 8h, 90m or 1h30m",
		"✗ IROOST_REMOTE_IDLE=0s: remote on refuses it → hours, minutes or seconds, like 8h, 90m or 1h30m",
		"✗ IROOST_REMOTE_PWLEN=4: remote on refuses it → 12 or more",
		"· expires after soon, idle logout after 0s, 4-character password", "· off"}
	w.prefs = `{"OperatorUser":""}`
	if got := texts(checks(w.system, func(p string) string { return "ttyd version 1.7.7-unknown" })); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s", strings.Join(got, "\n"))
	}
}

func TestDoctorsLinesForAWorkingRemote(t *testing.T) {
	w := newWorld(t)
	rs := w.running()
	os.WriteFile(w.file("audit.log"), []byte("T login user=a sid=aa\nT failure user=b\nT login user=a sid=bb\n"), 0o600)
	w.prefs = `{"OperatorUser":"ana"}`
	want := []string{"✓ tailscale 1.99.0", "✓ Tailscale: Running", "✓ HTTPS certificates: m.ts.net", "✓ Funnel is off", "✓ ttyd 1.7.7",
		"✓ Tailscale operator: ana", "· expires after 8h, idle logout after 30m, 16-character password",
		"✓ on: " + rs["url"] + " (until 11:00, for ana@x.com; 2 login(s))"}
	got := texts(checks(w.system, func(p string) string { return "ttyd version 1.7.7-unknown" }))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s", strings.Join(got, "\n"))
	}
	if strings.Contains(strings.Join(got, ""), rs["password"]) || len(w.signals) != 0 || !w.exists("session") {
		t.Fatal("doctor reads only: never the password, never a signal, never a cleanup")
	}
	delete(w.procs, 13)
	got = texts(checks(w.system, func(p string) string { return "ttyd version 1.7.7" }))
	if got[len(got)-1] != "✗ a path may still be published: "+rs["url"]+" → iroost remote off" || !w.exists("session") {
		t.Fatalf("%s", got[len(got)-1])
	}
	os.WriteFile(w.file("session"), []byte("x=1\n"), 0o600)
	got = texts(checks(w.system, func(p string) string { return "" }))
	if got[len(got)-1] != "✗ a path may still be published: the session in "+w.rdir+"/session → iroost remote off" {
		t.Fatalf("%s", got[len(got)-1])
	}
}

func TestDoctorOnLinuxSaysWhoMayServe(t *testing.T) {
	w := newWorld(t)
	w.routes = "!"
	got := texts(checks(w.system, func(string) string { return "" }))
	if !contains(got, "· cannot tell whether Funnel is on (tailscale serve status --json failed)") ||
		!contains(got, "· cannot tell whether ana may run tailscale serve (tailscale debug prefs failed)") {
		t.Fatalf("%s", strings.Join(got, "\n"))
	}
	w.env["USER"] = "root"
	w.root = true
	if got = texts(checks(w.system, func(string) string { return "" })); !contains(got, "✓ root: tailscale serve is allowed") {
		t.Fatalf("%s", strings.Join(got, "\n"))
	}
	w.status = ""
	if got = texts(checks(w.system, func(string) string { return "" })); !contains(got, "· Tailscale is not running → open Tailscale, or run tailscale up") {
		t.Fatalf("%s", strings.Join(got, "\n"))
	}
}

func TestEveryCommandWaitsForTheLockAndSaysWhenItCannotHaveIt(t *testing.T) {
	w := newWorld(t)
	w.running()
	if err := w.acquire(); err != nil {
		t.Fatal(err)
	}
	other := newWorld(t)
	other.rdir = w.rdir
	for _, verb := range []string{"status", "url", "who", "rotate"} {
		other.errs.Reset()
		if code := run(other.system, []string{verb}); code != 1 || !strings.Contains(other.errs.String(), "another iroost remote command is still running after 30 s") {
			t.Errorf("%s: code %d, %q", verb, code, other.errs.String())
		}
	}
	if len(w.procs) != 4 || !w.exists("session") {
		t.Fatal("a command that could not take the lock changes nothing")
	}
}

func TestOnStopsWhenTheAuditTrailCannotBeWritten(t *testing.T) {
	w := newWorld(t)
	os.Mkdir(w.file("audit.log"), 0o700) // not a file
	if code := run(w.system, []string{"on", "--allow", "ana@x.com"}); code != 1 || w.started != nil || w.exists("session") ||
		w.errs.String() != "iroost: remote on: cannot write "+w.file("audit.log")+"\n" {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
}

func TestOnGivesServeFiveSecondsToPublish(t *testing.T) {
	w := newWorld(t)
	w.answering("ready", true)
	inner := w.start
	w.start = func(p process) (int, error) {
		pid, err := inner(p)
		w.routes = "{}" // serve runs, and never publishes
		return pid, err
	}
	t0 := w.clock
	code := run(w.system, []string{"on", "--allow", "ana@x.com"})
	if code != 1 || w.errs.String() != "iroost: tailscale serve failed: no route after 5 s\n" || w.exists("session") {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
	if waited := w.clock.Sub(t0); waited < 5*time.Second || waited > 12*time.Second {
		t.Fatalf("waited %v", waited)
	}
}
