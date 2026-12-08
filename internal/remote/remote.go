package remote

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/gateway"
)

const usage = "usage: iroost remote on [--allow EMAIL[,EMAIL...]] [--ttl 8h] | off | status | url | password | rotate | who (IROOST_REMOTE_TTL, IROOST_REMOTE_IDLE, IROOST_REMOTE_NOTIFY: docs/remote.md)"

// Verbs is `iroost remote`.
func Verbs() map[string]cli.Verb {
	return map[string]cli.Verb{"remote": func(e *cli.Env, args []string) int { return run(newSystem(e), args) }}
}

// errSaid: the command failed and already said why.
var errSaid = errors.New("said")

func run(s *system, args []string) int {
	sub, rest := "status", args
	if len(args) > 0 {
		sub, rest = args[0], args[1:]
	}
	if sub == "serve" {
		// The gateway outlives the terminal or panel that turned the remote on: it ignores HUP, and a later Ctrl-C
		// there never reaches it (it runs in a session of its own).
		deaf(syscall.SIGHUP)
		return gateway.Main(rest, s.e.Stdin, s.e.Stdout, s.e.Stderr)
	}
	do, ok := map[string]func(*system, []string) error{"on": (*system).on, "off": (*system).turnOff, "status": (*system).status,
		"": (*system).status, "url": (*system).url, "password": (*system).password, "rotate": (*system).rotate, "who": (*system).who,
		"keep": (*system).keep, "watch": (*system).watch}[sub]
	if !ok {
		return s.e.Die("%s", usage)
	}
	err := do(s, rest)
	if err != nil && err != errSaid {
		return s.e.Die("%s", err)
	}
	if err != nil {
		return 1
	}
	return 0
}

// deaf makes this process take no notice of sigs. They are caught and dropped, not ignored: an ignored signal stays
// ignored in every program this one starts, and the serve the keeper starts must still end on SIGINT.
func deaf(sigs ...os.Signal) { signal.Notify(make(chan os.Signal, 1), sigs...) }

func (s *system) say(format string, a ...any) { fmt.Fprintf(s.e.Stdout, format+"\n", a...) }

// load reads the session file; false without one (or one without a UUID).
func (s *system) load() (session, bool) {
	data, err := os.ReadFile(s.file("session"))
	rs := parseSession(string(data))
	return rs, err == nil && rs["uuid"] != ""
}

func (s *system) save(rs session) { _ = os.WriteFile(s.file("session"), []byte(rs.String()), 0o600) }

var leftovers = []string{"gw.out", "serve.out", "serve.pid"}

func (s *system) clean() {
	for _, pattern := range []string{"*.sock", "*.last"} {
		files, _ := globIn(s.rdir, pattern)
		s.remove(files...)
	}
	s.remove(leftovers...)
}

// off ends the watcher and the foreground serve, stops the gateway, ttyd and the browsers' panels (each process only
// when its command line holds this UUID), then makes sure the path is unpublished (serve ... off if it is still
// there) and removes the sockets and the session file. Safe to repeat. When Tailscale cannot confirm the path is
// gone, it keeps the session file, says how to remove the path and fails.
func (s *system) off(rs session) error {
	u := rs["uuid"]
	gone := no
	if u != "" {
		for _, p := range [][2]string{{"watchpid", "watch"}, {"servepid", "serve"}, {"gwpid", "gw"}, {"ttydpid", "ttyd"}} {
			if rs[p[0]] != strconv.Itoa(s.me) {
				s.stop(rs[p[0]], p[1], u)
			}
		}
		s.browsers(u, true)
		if rs["listener"] != "tsnet" { // a node of its own leaves the tailnet with its gateway: nothing is published
			gone = s.unpublish(u)
		}
	}
	s.clean()
	if gone != no {
		fmt.Fprintf(s.e.Stderr, "iroost: could not unpublish https://%s/%s/ (is Tailscale running?); everything else is stopped; kept %s. Run iroost remote off again, or: tailscale serve --https=443 --set-path /%s off\n",
			orDefault(rs["host"], "<this machine>"), u, s.file("session"), u)
		return errSaid
	}
	s.remove("session")
	return nil
}

// unpublish makes sure the tailnet no longer routes /u; what published says at the end.
func (s *system) unpublish(u string) tri {
	r := s.published(u)
	if r == yes {
		// Give tailscaled a moment to drop the foreground path of the serve just stopped, then try the background one.
		for i := 0; i < 20 && s.published(u) == yes; i++ {
			s.sleep(250 * time.Millisecond)
		}
		if s.published(u) == yes {
			_, _ = s.ts("serve", "--https=443", "--set-path", "/"+u, "off")
		}
		r = s.published(u)
	}
	// A foreground route whose client is gone (killed, or a version that left one behind) cannot be removed by
	// `serve ... off`, which only knows the background config; only `serve reset` drops it. Safe only when the route
	// is the sole thing served, so nobody else's serve is touched.
	if r == yes && soleRoute(s.serveStatus(), u) {
		_, _ = s.ts("serve", "reset")
		r = s.published(u)
	}
	return r
}

// live: a session is on (its gateway runs); a stale one (expired, or a reboot) is cleaned up. Under the lock, kept
// when the caller holds it already, released otherwise (so a menu or a remote on is never kept waiting).
func (s *system) live() (session, bool, error) {
	held := s.lock != nil
	if err := s.acquire(); err != nil {
		return nil, false, err
	}
	if !held {
		defer s.release()
	}
	rs, ok := s.load()
	if !ok {
		s.remove("session")
		return nil, false, nil
	}
	if !s.ours(rs["gwpid"], "gw", rs["uuid"]) {
		_ = s.off(rs)
		return nil, false, nil
	}
	return rs, true, nil
}

// on needs the remote on.
func (s *system) needOn() (session, error) {
	rs, on, err := s.live()
	if err == nil && !on {
		err = errors.New("remote is off")
	}
	return rs, err
}

func (s *system) exists(name string) bool {
	_, err := os.Stat(s.file(name))
	return err == nil
}

func (s *system) status([]string) error {
	rs, on, err := s.live()
	if err != nil {
		return err
	}
	if !on {
		if s.exists("session") {
			s.say("remote: off, but its path may still be published (above)")
			return errSaid
		}
		audit, _ := os.ReadFile(s.file("audit.log"))
		io.WriteString(s.e.Stdout, offText(audit, s.rdir))
		return nil
	}
	lines, _ := s.audit(rs.num("auditpos"))
	io.WriteString(s.e.Stdout, statusText(rs, lines, s.now(), s.browsers(rs["uuid"], false), s.ours(rs["ttydpid"], "ttyd", rs["uuid"]), s.rdir))
	return nil
}

func (s *system) url([]string) error {
	rs, err := s.needOn()
	if err == nil {
		Clip(rs["url"])
		s.say("copied the URL: %s", rs["url"])
	}
	return err
}

func (s *system) password([]string) error {
	rs, err := s.needOn()
	if err == nil {
		Clip(rs["password"])
		s.say("copied the password")
	}
	return err
}

func (s *system) who([]string) error {
	rs, err := s.needOn()
	if err == nil {
		lines, _ := s.audit(rs.num("auditpos"))
		io.WriteString(s.e.Stdout, whoText(lines, s.browsers(rs["uuid"], false), rs["idle"]))
	}
	return err
}

func (s *system) turnOff([]string) error {
	if err := s.acquire(); err != nil {
		return err
	}
	rs, ok := s.load()
	if !ok {
		_ = s.off(nil)
		s.say("remote: off")
		return nil
	}
	if err := s.off(rs); err != nil {
		return err
	}
	s.say("remote: off (unpublished, stopped)")
	return nil
}

// alreadyOn refuses a second remote: one that is on, or one whose path may still be published.
func (s *system) alreadyOn() error {
	_, on, err := s.live()
	if err != nil {
		return err
	}
	if on {
		_ = s.status(nil)
		return errors.New("remote is already on (iroost remote off turns it off)")
	}
	if s.exists("session") {
		return errors.New("remote on: the last remote is still published (above)")
	}
	return nil
}

// tailnet asks Tailscale who this machine is; it fails unless the remote could be published now. With the gateway as
// a node of its own (the default) nothing of this machine's Tailscale is needed: its login only suggests who to allow.
func (s *system) tailnet(serve bool) (tailnet, error) {
	if !serve {
		if !s.has("ttyd") {
			return tailnet{}, errors.New("remote needs ttyd: brew install ttyd (Linux: apt install ttyd, or github.com/tsl0922/ttyd)")
		}
		if !s.tsOK() {
			return tailnet{}, nil
		}
		out, _ := s.ts("status", "--json")
		return tsInfo(out), nil
	}
	if !s.tsOK() {
		return tailnet{}, errors.New("remote needs Tailscale (tailscale.com/download)")
	}
	out, _ := s.ts("status", "--json")
	t := tsInfo(out)
	switch {
	case t.state != "Running":
		return t, fmt.Errorf("Tailscale is not connected (%s): open Tailscale, or run tailscale up", t.state)
	case t.certs == 0 || t.host == "":
		return t, errors.New("turn on HTTPS in the Tailscale admin console: DNS → HTTPS Certificates (login.tailscale.com/admin/dns)")
	case !s.has("ttyd"):
		return t, errors.New("remote needs ttyd: brew install ttyd (Linux: apt install ttyd, or github.com/tsl0922/ttyd)")
	}
	// Never public: refuse when Funnel is on for this address, or when Tailscale cannot say.
	switch s.funnel(t.host) {
	case yes:
		return t, fmt.Errorf("Funnel is on for %s:443, which would put the panel on the internet: turn it off (tailscale funnel reset)", t.host)
	case unknown:
		return t, errors.New("could not read tailscale serve status --json, so cannot check Funnel is off: not publishing")
	}
	return t, nil
}

// askAllow: who may open it, Tailscale logins, suggesting the last answer (the first time: this machine's login).
// Enter takes the suggestion.
func (s *system) askAllow(login string) string {
	conf, _ := os.ReadFile(s.e.Paths.Config + "/remote.conf")
	allow := orDefault(parseSession(string(conf))["allow"], login)
	fmt.Fprintf(s.e.Stderr, "Tailscale logins allowed in (comma-separated) [%s] ", allow)
	if line, _ := bufio.NewReader(s.e.Stdin).ReadString('\n'); strings.TrimSpace(line) != "" {
		allow = line
	}
	return allow
}

// maxTTL is the longest a remote may stay open: a day, in seconds.
const maxTTL = 24 * 3600

// onSettings reads `remote on`'s arguments and variables: nothing is asked or started when one is wrong.
func onSettings(args []string, getenv func(string) string) (o onOptions, err error) {
	if o, err = onArgs(args, getenv); err != nil {
		return o, err
	}
	if o.pwLen, err = passwordLength(getenv("IROOST_REMOTE_PWLEN")); err != nil {
		return o, err
	}
	if o.secs, err = seconds(o.ttl, o.from); err != nil {
		return o, err
	}
	if o.secs > maxTTL {
		return o, fmt.Errorf("%s is at most 24h: a shell open to the browser for longer is a shell left behind", o.from)
	}
	if _, err = seconds(o.idle, "IROOST_REMOTE_IDLE"); err != nil {
		return o, err
	}
	switch v := getenv("IROOST_REMOTE_LISTENER"); v {
	case "", "tsnet":
	case "serve":
		o.serve = true
	default:
		err = fmt.Errorf("IROOST_REMOTE_LISTENER must be tsnet or serve (got %s)", v)
	}
	return o, err
}

// allowed settles who may open the remote, asking when --allow did not say, and takes the lock: from there one
// remote command at a time, checked again, since another could have turned it on during the prompt.
func (s *system) allowed(allow, login string) (string, error) {
	if allow == "" {
		allow = s.askAllow(login)
	}
	allow = normalAllow(allow)
	if allow == "" {
		return "", checkAllow(allow)
	}
	if err := s.acquire(); err != nil {
		return "", err
	}
	if err := s.alreadyOn(); err != nil {
		return "", err
	}
	return allow, checkAllow(allow)
}

func (s *system) on(args []string) error {
	o, err := onSettings(args, s.e.Getenv)
	if err != nil {
		return err
	}
	if err = s.alreadyOn(); err != nil {
		return err
	}
	// Tailscale first: nothing starts unless it can publish.
	t, err := s.tailnet(o.serve)
	if err != nil {
		return err
	}
	if o.allow, err = s.allowed(o.allow, t.login); err != nil {
		return err
	}
	_ = os.MkdirAll(s.e.Paths.Config, 0o700)
	_ = os.WriteFile(s.e.Paths.Config+"/remote.conf", []byte("allow="+o.allow+"\n"), 0o600)
	s.clean()
	pos, err := s.trimAudit()
	if err != nil {
		return err
	}
	u, pw, now := newUUID(), password(o.pwLen), s.now().Unix()
	rs := session{"uuid": u, "url": "https://" + t.host + "/" + u + "/", "password": pw, "allow": o.allow, "started": itoa(now),
		"expires": itoa(now + int64(o.secs)), "host": t.host, "idle": o.idle, "auditpos": itoa(pos)}
	if !o.serve { // the gateway is a node of its own: its name, and so the URL, are known once it has joined
		rs["listener"], rs["url"], rs["host"] = "tsnet", "", ""
	}
	s.save(rs)
	if rs["ttydpid"], err = s.startTtyd(u); err == nil {
		s.save(rs)
		err = s.startAll(rs, o.ttl)
	}
	if err != nil {
		_ = s.off(rs)
		return err
	}
	s.say("remote: on, for %s until %s; idle browsers log out after %s", o.allow, time.Unix(rs.num("expires"), 0).In(s.now().Location()).Format("15:04"), o.idle)
	s.say("  url:      %s", rs["url"])
	s.say("  password: %s", pw)
	Clip(rs["url"])
	s.say("copied the URL; iroost remote password copies the password, iroost remote off ends it")
	s.say("Anyone who signs in can open a full shell as your user and run commands with your permissions.")
	return nil
}

// trimAudit keeps the last 2000 lines of the audit trail the gateway appends to (0600) and returns its size: this
// remote's events start there, where the watcher and status read from. Trimmed only here, while no remote runs.
func (s *system) trimAudit() (int64, error) {
	data, _ := os.ReadFile(s.file("audit.log"))
	lines := strings.SplitAfter(string(data), "\n")
	if len(lines) > 2001 {
		lines = lines[len(lines)-2001:]
	}
	kept := strings.Join(lines, "")
	if os.WriteFile(s.file("audit.tmp"), []byte(kept), 0o600) != nil || os.Rename(s.file("audit.tmp"), s.file("audit.log")) != nil {
		return 0, fmt.Errorf("remote on: cannot write %s", s.file("audit.log"))
	}
	return int64(len(kept)), nil
}

// startTtyd: a browser gets its own panel in the tmux layout (a Ghostty split cannot be shown in a browser), splash
// off; IROOST_REMOTE marks its tmux session so it ends with the browser and with remote off.
func (s *system) startTtyd(u string) (string, error) {
	pid, err := s.start(process{argv: ttydArgv(s.rdir, u, s.e.Self), log: s.file("ttyd.log"), fresh: true})
	if err != nil {
		return "", fmt.Errorf("ttyd did not start: %v", err)
	}
	return strconv.Itoa(pid), nil
}

func ttydArgv(rdir, u, self string) []string {
	return []string{"ttyd", "-i", rdir + "/ttyd.sock", "-b", "/" + u, "-W", "-m", "4", "-t", "titleFixed=iroost",
		"env", "-u", "GHOSTTY_RESOURCES_DIR", "-u", "TERM_PROGRAM", "-u", "TMUX", "-u", "TMUX_PANE", "-u", "COLUMNS", "-u", "LINES",
		"IROOST_SPLASH=0", "IROOST_REMOTE=" + u, self, "open"}
}

// gatewayArgv is the gateway's command line. On macOS the app's serve cannot reach a Unix socket, so the gateway
// listens on 127.0.0.1 there: any local user or process can reach that port and claim any login, so only the
// password protects it there (docs/remote.md).
func gatewayArgv(self, goos, rdir, state string, rs session, ttl string) []string {
	listen := []string{"--listen", rdir + "/gw.sock", "--stripped", "--host", rs["host"]}
	if goos == "darwin" {
		listen = []string{"--listen", "127.0.0.1:0", "--host", rs["host"]}
	}
	if rs["listener"] == "tsnet" { // its own node on the tailnet: WhoIs says who calls, and the node knows its name
		listen = []string{"--tsnet", rdir + "/node"}
	}
	argv := append([]string{self, "remote", "serve"}, listen...)
	return append(argv, "--upstream", rdir+"/ttyd.sock", "--base", "/"+rs["uuid"]+"/", "--allow", rs["allow"],
		"--ttl", ttl, "--log", rdir+"/remote.log", "--audit", rdir+"/audit.log", "--idle", rs["idle"], "--state", state)
}

// wait asks done up to 50 times, 0.1 s apart.
func (s *system) wait(done func() bool) bool { return s.waitN(50, done) }

// waitN asks done up to n times, 0.1 s apart.
func (s *system) waitN(n int, done func() bool) bool {
	for i := 0; i < n; i++ {
		if done() {
			return true
		}
		s.sleep(100 * time.Millisecond)
	}
	return done()
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

var readyTCP = regexp.MustCompile(`^ready 127\.0\.0\.1:([0-9]+)$`)

// readyTsnet is the ready line of a gateway that joined the tailnet: the node's name.
var readyTsnet = regexp.MustCompile(`^ready tsnet ([A-Za-z0-9.-]+)$`)

// joinSeconds is how long the gateway gets to join the tailnet (a first start waits for the node to be signed in).
const joinSeconds = 60

// startAll starts the gateway, its keeper (which publishes it with serve) and the watcher for rs (ttyd already
// runs), and fills in gwpid, port, servepid and watchpid. It fails with the reason, leaving what it started for the
// caller's off. Shared by on and rotate.
func (s *system) startAll(rs session, ttl string) error {
	u := rs["uuid"]
	s.remove(leftovers...) // a stale ready would pass the wait
	rs["gwpid"], rs["port"], rs["servepid"], rs["watchpid"] = "", "", "", ""
	gw, err := s.startGateway(rs, ttl)
	if err != nil {
		return err
	}
	rs["gwpid"] = strconv.Itoa(gw)
	out := ""
	tsnet := rs["listener"] == "tsnet"
	patience := 50
	if tsnet {
		patience = joinSeconds * 10
	}
	s.waitN(patience, func() bool { out = s.read("gw.out"); return strings.HasPrefix(out, "ready") || !s.alive(gw) })
	if m := readyTCP.FindStringSubmatch(out); m != nil {
		rs["port"] = m[1]
	}
	if m := readyTsnet.FindStringSubmatch(out); m != nil {
		rs["host"], rs["url"] = m[1], "https://"+m[1]+"/"+u+"/"
	}
	s.save(rs)
	if !strings.HasPrefix(out, "ready") {
		return fmt.Errorf("the gateway did not start: %s", strings.Join(append(tail(s.file("remote.log"), 3), tail(s.file("ttyd.log"), 3)...), " "))
	}
	if tsnet {
		return s.startWatcher(rs)
	}
	if err = s.awaitRoute(rs); err != nil {
		return err
	}
	return s.startWatcher(rs)
}

// startWatcher starts the watcher, a process of its own whose command line holds the UUID.
func (s *system) startWatcher(rs session) error {
	u := rs["uuid"]
	watch, err := s.start(process{argv: []string{s.e.Self, "remote", "watch", u}, log: s.file("remote.log")})
	if err != nil {
		return fmt.Errorf("the watcher did not start: %v", err)
	}
	rs["watchpid"] = strconv.Itoa(watch)
	s.save(rs)
	return nil
}

var denied = regexp.MustCompile(`(?i)access denied|permission|operator`)

// awaitRoute waits for the keeper's serve to publish the path, and checks Funnel again now that it is published (it
// could have been turned on meanwhile; the watcher checks it from then on).
func (s *system) awaitRoute(rs session) error {
	u := rs["uuid"]
	s.wait(func() bool { return s.read("serve.pid") != "" })
	rs["servepid"] = s.read("serve.pid")
	s.save(rs)
	s.wait(func() bool { return s.published(u) == yes || !s.alive(atoi(rs["servepid"])) })
	if s.published(u) != yes {
		out := s.read("serve.out")
		if denied.MatchString(out) {
			fmt.Fprintln(s.e.Stderr, "iroost: serve needs root on Linux, or once: sudo tailscale set --operator=$USER")
		}
		return fmt.Errorf("tailscale serve failed: %s", strings.ReplaceAll(orDefault(out, "no route after 5 s"), "\n", " "))
	}
	switch s.funnel(rs["host"]) {
	case yes:
		return fmt.Errorf("Funnel is on for %s:443, which would put the panel on the internet: turned remote off", rs["host"])
	case unknown:
		return errors.New("could not read tailscale serve status --json to check Funnel: turned remote off")
	}
	return nil
}

// startGateway starts the gateway and its keeper. The password reaches the gateway on its stdin, never in a command
// line or the environment. Its stdout goes to the keeper, which publishes it and ends serve when the gateway exits.
func (s *system) startGateway(rs session, ttl string) (int, error) {
	pwR, pwW, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer pwR.Close()
	outR, outW, err := os.Pipe()
	if err != nil {
		pwW.Close()
		return 0, err
	}
	defer outR.Close()
	defer outW.Close()
	fmt.Fprintln(pwW, rs["password"]) // a pipe holds a line: nothing waits for the gateway to read it
	pwW.Close()
	if rs["listener"] == "tsnet" { // nothing to publish: no keeper, and the gateway's ready line goes to a file
		f, err := os.OpenFile(s.file("gw.out"), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return 0, err
		}
		defer f.Close()
		gw, err := s.start(process{argv: gatewayArgv(s.e.Self, s.goos, s.rdir, s.e.Paths.State, rs, ttl), stdin: pwR, stdout: f, log: s.file("remote.log")})
		if err != nil {
			return 0, fmt.Errorf("the gateway did not start: %v", err)
		}
		return gw, nil
	}
	gw, err := s.start(process{argv: gatewayArgv(s.e.Self, s.goos, s.rdir, s.e.Paths.State, rs, ttl), stdin: pwR, stdout: outW, log: s.file("remote.log")})
	if err != nil {
		return 0, fmt.Errorf("the gateway did not start: %v", err)
	}
	if _, err = s.start(process{argv: []string{s.e.Self, "remote", "keep", rs["uuid"]}, stdin: outR, log: s.file("remote.log")}); err != nil {
		return gw, fmt.Errorf("the gateway's keeper did not start: %v", err)
	}
	return gw, nil
}

// tail is the last n lines of a file.
func tail(path string, n int) []string {
	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// keep runs on the gateway's stdout (`iroost remote keep UUID`, internal). It publishes the address the gateway
// prints once ready with a foreground serve (Tailscale drops the path when that process ends), then waits for the
// gateway to exit however it ends (--ttl, a crash, a kill: its stdout closes) and ends serve, so the path never
// outlives the gateway even without the watcher.
func (s *system) keep(args []string) error {
	if len(args) != 1 || !isUUID(args[0]) {
		return errors.New("usage: iroost remote keep UUID (internal)")
	}
	u := args[0]
	deaf(syscall.SIGHUP, syscall.SIGINT)
	in := bufio.NewReader(s.e.Stdin)
	line, _ := in.ReadString('\n')
	line = strings.TrimRight(line, "\n")
	_ = os.WriteFile(s.file("gw.out"), []byte(line+"\n"), 0o600)
	target := keepTarget(line, s.rdir, u)
	if target == "" {
		return nil
	}
	pid, err := s.start(process{argv: []string{s.tsBin, "serve", "--yes", "--https=443", "--set-path", "/" + u, target}, log: s.file("serve.out"), fresh: true})
	if err != nil {
		return err
	}
	_ = os.WriteFile(s.file("serve.pid"), []byte(strconv.Itoa(pid)+"\n"), 0o600)
	_, _ = io.Copy(io.Discard, in)
	s.stop(strconv.Itoa(pid), "serve", u)
	return nil
}

// keepTarget is what serve proxies to, from the gateway's ready line; empty when it is not one.
func keepTarget(ready, rdir, u string) string {
	if m := readyTCP.FindStringSubmatch(ready); m != nil {
		return "http://127.0.0.1:" + m[1] + "/" + u // serve strips /UUID: put it back
	}
	if ready == "ready" {
		return "unix:" + rdir + "/gw.sock"
	}
	return ""
}

// watch is the watcher, a process of its own (`iroost remote watch UUID`, internal). Every second it turns the
// gateway's new audit lines into alerts; it turns everything off when the gateway ends (--ttl, the kill switch, a
// crash) or serve does (Tailscale quit), or when Funnel is on for this address (checked every 10 s; a status
// Tailscale cannot give counts as on), and says why. A remote off you type stops it first, so that is never alerted.
func (s *system) watch(args []string) error {
	if len(args) != 1 || !isUUID(args[0]) {
		return errors.New("usage: iroost remote watch UUID (internal)")
	}
	u := args[0]
	deaf(syscall.SIGHUP, syscall.SIGINT)
	rs, ok := s.load()
	if !ok || rs["uuid"] != u {
		return nil
	}
	w := &watcher{s: s, rs: rs, pos: rs.num("auditpos")}
	w.host, _, _ = strings.Cut(rs["host"], ".")
	if rs["watchpos"] != "" {
		w.pos = rs.num("watchpos") // after a rotate, past what the last watcher already alerted
	}
	funnel := w.until()
	// One last read, so a lockout or shutdown written just before the gateway exited is not lost.
	w.a.flush = true
	w.alert()
	if why := w.why(funnel); why.text != "" {
		s.note(w.host, why)
	}
	if rs, ok = s.load(); ok && rs["uuid"] == u {
		return s.off(rs)
	}
	return nil
}

type watcher struct {
	s    *system
	rs   session
	a    alerter
	pos  int64  // how far into the audit trail it has read
	host string // the machine's short name, the alerts' subtitle
}

// alert turns the audit trail's new lines into alerts.
func (w *watcher) alert() {
	var lines []string
	lines, w.pos = w.s.audit(w.pos)
	for _, n := range w.a.feed(lines, w.s.now().Unix()) {
		w.s.note(w.host, n)
	}
}

// until watches while the gateway and serve run; true when it stopped because Funnel came on.
func (w *watcher) until() (funnel bool) {
	s, u := w.s, w.rs["uuid"]
	tsnet := w.rs["listener"] == "tsnet" // no serve to watch, and nothing a Funnel could publish
	for n := 1; s.ours(w.rs["gwpid"], "gw", u) && (tsnet || s.ours(w.rs["servepid"], "serve", u)); n++ {
		s.sleep(time.Second)
		w.alert()
		if n%10 == 0 && !tsnet && s.funnel(w.rs["host"]) != no {
			s.say("iroost: Funnel is on for %s:443 (or Tailscale cannot say): turning remote off", w.rs["host"])
			return true
		}
	}
	return false
}

// why is the alert that says why the remote is being turned off; none when the gateway's own shutdown line was
// alerted already (the kill switch, the TTL).
func (w *watcher) why(funnel bool) note {
	switch {
	case funnel:
		return note{"funnel", "Funnel appeared; turned off"}
	case w.a.ended == "killswitch" || w.a.ended == "ttl":
		return note{}
	case w.s.ours(w.rs["gwpid"], "gw", w.rs["uuid"]):
		return note{"stopped", "tailscale serve ended; turned off"}
	}
	return note{"stopped", "the gateway stopped; turned off"}
}

// note shows one remote alert (IROOST_REMOTE_NOTIFY=0: none; IROOST_NOTIFY does not silence these).
func (s *system) note(host string, n note) {
	if s.e.Getenv("IROOST_REMOTE_NOTIFY") != "0" {
		Notify("iroost remote", host, n.text, "iroost-remote-"+n.kind)
	}
}

// rotate gives a new password and a new gateway on the same UUID, URL, ttyd, expiry and idle limit. The sessions
// lived in the old gateway's memory, so every browser is logged out; their layouts are ended, their .last picks
// kept. It turns the remote off rather than leave it half on when the new gateway cannot start.
func (s *system) rotate([]string) error {
	if err := s.acquire(); err != nil {
		return err
	}
	rs, err := s.needOn()
	if err != nil {
		return err
	}
	u, left := rs["uuid"], rs.num("expires")-s.now().Unix()
	if left < 60 {
		return errors.New("it expires in under a minute: iroost remote on after it ends")
	}
	n, err := passwordLength(s.e.Getenv("IROOST_REMOTE_PWLEN"))
	if err != nil {
		return err
	}
	// The watcher first, so it neither alerts nor turns everything off; then the gateway, and serve (the keeper ends
	// it with the gateway; stop makes sure), waiting until Tailscale has dropped the path before publishing it again.
	s.stop(rs["watchpid"], "watch", u)
	s.stop(rs["gwpid"], "gw", u)
	s.stop(rs["servepid"], "serve", u)
	if rs["listener"] != "tsnet" {
		s.wait(func() bool { return s.published(u) == no })
	}
	s.browsers(u, true)
	rs["password"] = password(n)
	var size int64
	if fi, err := os.Stat(s.file("audit.log")); err == nil {
		size = fi.Size() // the old gateway's lines were alerted already
	}
	rs["watchpos"], rs["rotated"] = itoa(size), itoa(s.now().Unix())
	s.save(rs)
	if err := s.startAll(rs, itoa(rs.num("expires")-s.now().Unix())+"s"); err != nil {
		_ = s.off(rs)
		return fmt.Errorf("rotate failed: %v; remote is off", err)
	}
	s.say("rotated: every browser was logged out; the URL is the same")
	s.say("  password: %s", rs["password"])
	Clip(rs["password"])
	s.say("copied the password")
	return nil
}
