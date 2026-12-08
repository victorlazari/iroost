package remote

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// tsnetWorld is a computer whose remote is the default one: the gateway is a node of its own on the tailnet. Its
// gateway answers "ready tsnet NAME" once it has joined (join false: it dies first, as one that cannot sign in).
func tsnetWorld(t *testing.T, join bool) *world {
	t.Helper()
	w := newWorld(t)
	delete(w.env, "IROOST_REMOTE_LISTENER")
	w.start = func(p process) (int, error) {
		w.started = append(w.started, p)
		pid := 900 + len(w.started)
		w.procs[pid] = strings.Join(p.argv, " ")
		if len(p.argv) > 2 && p.argv[2] == "serve" {
			if join {
				os.WriteFile(w.file("gw.out"), []byte("ready tsnet iroost-remote.tail1.ts.net\n"), 0o600)
			} else {
				delete(w.procs, pid)
			}
		}
		return pid, nil
	}
	return w
}

func TestOnAsANodeOfItsOwnNeedsNoServeNoKeeperAndNoFunnelCheck(t *testing.T) {
	w := tsnetWorld(t, true)
	w.tsOK = func() bool { return false } // this machine's own Tailscale is not needed
	defer func(old func(string)) { Clip = old }(Clip)
	Clip = func(string) {}
	if code := run(w.system, []string{"on", "--allow", "Ana@X.com"}); code != 0 {
		t.Fatalf("code %d: %s", code, w.errs.String())
	}
	rs, _ := w.load()
	u := rs["uuid"]
	if rs["listener"] != "tsnet" || rs["host"] != "iroost-remote.tail1.ts.net" || rs["url"] != "https://iroost-remote.tail1.ts.net/"+u+"/" ||
		rs["servepid"] != "" || rs["gwpid"] != "902" || rs["watchpid"] != "903" {
		t.Fatalf("session %v", rs)
	}
	if len(w.started) != 4-1 {
		t.Fatalf("started %d processes, want ttyd, gateway and watcher: %v", len(w.started), w.started)
	}
	gw := strings.Join(w.started[1].argv, " ")
	wantGW := "/x/iroost remote serve --tsnet " + w.rdir + "/node --upstream " + w.rdir + "/ttyd.sock --base /" + u +
		"/ --allow ana@x.com --ttl 8h --log " + w.rdir + "/remote.log --audit " + w.rdir + "/audit.log --idle 30m --state " + w.e.Paths.State
	if gw != wantGW || strings.Contains(gw, rs["password"]) || w.started[1].stdin == nil || !ours(gw, "gw", u) {
		t.Fatalf("gateway: %s", gw)
	}
	if got := strings.Join(w.started[2].argv, " "); got != "/x/iroost remote watch "+u {
		t.Fatalf("watcher: %s", got)
	}
	for _, c := range w.tsCalls {
		if strings.HasPrefix(c, "serve") {
			t.Errorf("a tailscale serve call: %q", c)
		}
	}
	// What a person is told: the URL, the password, and the warning about the shell, kept.
	if !strings.Contains(w.out.String(), "url:      https://iroost-remote.tail1.ts.net/"+u+"/\n") ||
		!strings.HasSuffix(w.out.String(), "Anyone who signs in can open a full shell as your user and run commands with your permissions.\n") {
		t.Errorf("said %q", w.out.String())
	}
}

func TestStatusAndOffOfARemoteThatIsANodeOfItsOwn(t *testing.T) {
	w := tsnetWorld(t, true)
	defer func(old func(string)) { Clip = old }(Clip)
	Clip = func(string) {}
	if code := run(w.system, []string{"on", "--allow", "ana@x.com"}); code != 0 {
		t.Fatalf("on: %s", w.errs.String())
	}
	w.out.Reset()
	if code := run(w.system, []string{"status"}); code != 0 ||
		!strings.Contains(w.out.String(), "its own tailnet node iroost-remote.tail1.ts.net") || strings.Contains(w.out.String(), "serve:") {
		t.Fatalf("status %d: %q", code, w.out.String())
	}
	w.tsCalls = nil
	w.out.Reset()
	if code := run(w.system, []string{"off"}); code != 0 || w.out.String() != "remote: off (unpublished, stopped)\n" {
		t.Fatalf("off %d: %q %q", code, w.out.String(), w.errs.String())
	}
	if len(w.procs) != 0 || w.exists("session") {
		t.Fatalf("still on: %v", w.procs)
	}
	for _, c := range w.tsCalls {
		t.Errorf("off asked Tailscale something (%q): the node leaves with its gateway, nothing is published", c)
	}
	w.out.Reset()
	if code := run(w.system, []string{"off"}); code != 0 || w.out.String() != "remote: off\n" {
		t.Fatalf("again: %d %q", code, w.out.String())
	}
}

func TestOnTurnsOffWhenTheNodeCannotJoinAndSaysWhereTheLoginLinkIs(t *testing.T) {
	w := tsnetWorld(t, false)
	os.WriteFile(w.file("remote.log"), []byte("a\nb\nTo start this tsnet server, go to: https://login.example/a/1\n"), 0o600)
	t0 := w.clock
	code := run(w.system, []string{"on", "--allow", "ana@x.com"})
	if code != 1 || !strings.Contains(w.errs.String(), "the gateway did not start:") || !strings.Contains(w.errs.String(), "go to: https://login.example/a/1") ||
		w.exists("session") || len(w.procs) != 0 {
		t.Fatalf("code %d, %q, left %v", code, w.errs.String(), w.procs)
	}
	if w.clock.Sub(t0) > 5*time.Second {
		t.Errorf("waited %v for a gateway that was already gone", w.clock.Sub(t0))
	}
}

func TestOnGivesANodeAMinuteToJoin(t *testing.T) {
	w := tsnetWorld(t, true)
	inner := w.start
	w.start = func(p process) (int, error) {
		pid, err := inner(p)
		if len(p.argv) > 2 && p.argv[2] == "serve" {
			os.Remove(w.file("gw.out")) // alive, and not ready: waiting for the node to be signed in
		}
		return pid, err
	}
	t0 := w.clock
	code := run(w.system, []string{"on", "--allow", "ana@x.com"})
	if code != 1 || w.exists("session") {
		t.Fatalf("code %d, %q", code, w.errs.String())
	}
	if waited := w.clock.Sub(t0); waited < 60*time.Second || waited > 70*time.Second {
		t.Fatalf("waited %v", waited)
	}
}

func TestOnRefusesWhatANodeCannotDo(t *testing.T) {
	w := tsnetWorld(t, true)
	w.has = func(string) bool { return false }
	if code := run(w.system, []string{"on", "--allow", "ana@x.com"}); code != 1 || w.started != nil ||
		w.errs.String() != "iroost: remote needs ttyd: brew install ttyd (Linux: apt install ttyd, or github.com/tsl0922/ttyd)\n" {
		t.Fatalf("no ttyd: %d %q", code, w.errs.String())
	}
	w = tsnetWorld(t, true)
	w.env["IROOST_REMOTE_LISTENER"] = "carrier-pigeon"
	if code := run(w.system, []string{"on", "--allow", "ana@x.com"}); code != 1 || w.started != nil ||
		w.errs.String() != "iroost: IROOST_REMOTE_LISTENER must be tsnet or serve (got carrier-pigeon)\n" {
		t.Fatalf("a bad listener: %d %q", code, w.errs.String())
	}
}

func TestTheWatcherOfANodeEndsWithItsGateway(t *testing.T) {
	w := tsnetWorld(t, true)
	defer func(old func(string)) { Clip = old }(Clip)
	Clip = func(string) {}
	if code := run(w.system, []string{"on", "--allow", "ana@x.com"}); code != 0 {
		t.Fatal(w.errs.String())
	}
	rs, _ := w.load()
	var told []string
	defer func(old func(a, b, c, d string)) { Notify = old }(Notify)
	Notify = func(_, _, body, _ string) { told = append(told, body) }
	w.me = 903
	tick := 0
	w.sleep = func(d time.Duration) {
		w.clock = w.clock.Add(d)
		if d == time.Second {
			if tick++; tick == 3 {
				delete(w.procs, atoi(rs["gwpid"])) // the gateway ended: --ttl, a crash
			}
		}
	}
	w.tsCalls = nil
	if code := run(w.system, []string{"watch", rs["uuid"]}); code != 0 {
		t.Fatalf("code %d %s", code, w.errs.String())
	}
	if !reflect.DeepEqual(told, []string{"the gateway stopped; turned off"}) || w.exists("session") || len(w.procs) != 1 { // only the watcher itself is left, ending
		t.Fatalf("told %v, left %v", told, w.procs)
	}
	for _, c := range w.tsCalls {
		if strings.HasPrefix(c, "serve") {
			t.Errorf("a node has no Funnel or serve to check: %q", c)
		}
	}
}

func TestRotateOfANodeKeepsItsNameAndNeedsNoRoute(t *testing.T) {
	w := tsnetWorld(t, true)
	defer func(old func(string)) { Clip = old }(Clip)
	Clip = func(string) {}
	if code := run(w.system, []string{"on", "--allow", "ana@x.com"}); code != 0 {
		t.Fatal(w.errs.String())
	}
	before, _ := w.load()
	w.tsCalls = nil
	if code := run(w.system, []string{"rotate"}); code != 0 {
		t.Fatalf("rotate: %s", w.errs.String())
	}
	after, _ := w.load()
	if after["url"] != before["url"] || after["password"] == before["password"] || after["listener"] != "tsnet" {
		t.Fatalf("before %v after %v", before, after)
	}
	for _, c := range w.tsCalls {
		t.Errorf("rotate asked Tailscale: %q", c)
	}
}

func TestDoctorOfANodeChecksItsStateFolderNotThisMachinesTailscale(t *testing.T) {
	w := tsnetWorld(t, true)
	w.tsOK = func() bool { return false }
	want := []string{"✓ listener: its own tailnet node (who signs in comes from the connection, WhoIs)",
		"· the node is not signed in yet: the first iroost remote on needs TS_AUTHKEY (a Tailscale auth key) in its environment, or the login link it prints from " + w.file("remote.log"),
		"✓ ttyd 1.7.7", "· expires after 8h, idle logout after 30m, 16-character password", "· off"}
	if got := texts(checks(w.system, func(string) string { return "ttyd version 1.7.7-unknown" })); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s", strings.Join(got, "\n"))
	}
	os.MkdirAll(w.file("node"), 0o755)
	os.Chmod(w.file("node"), 0o755)
	os.WriteFile(w.e.Paths.Config+"/remote.conf", nil, 0o600) // set up here: a piece that cannot work is a problem
	os.MkdirAll(w.e.Paths.Config, 0o700)
	os.WriteFile(w.e.Paths.Config+"/remote.conf", []byte("allow=a@b\n"), 0o600)
	if got := texts(checks(w.system, func(string) string { return "ttyd version 1.7.7" })); !strings.HasPrefix(got[1], "✗ the node's folder "+w.file("node")+" is 0755") {
		t.Fatalf("%s", strings.Join(got, "\n"))
	}
	os.Chmod(w.file("node"), 0o700)
	if got := texts(checks(w.system, func(string) string { return "ttyd version 1.7.7" })); got[1] != "✓ the node's key is kept in "+w.file("node") {
		t.Fatalf("%s", strings.Join(got, "\n"))
	}
}
