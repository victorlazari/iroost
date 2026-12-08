package remote

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
)

// Checks are `iroost doctor`'s lines about the remote. They are informational until the remote is set up here (an
// allowlist was saved, or a session file is there): then a piece `remote on` cannot work without is a problem.
// Funnel on is a problem always. Read-only: it starts, stops and cleans nothing, and never shows the password.
func Checks(e *cli.Env) []check.Result {
	return checks(newSystem(e), func(program string) string {
		out, _ := exec.Command(program, "--version").Output()
		return string(out)
	})
}

type report struct {
	lines []check.Result
	setUp bool
}

func (r *report) add(st check.Status, hint, format string, a ...any) {
	r.lines = append(r.lines, check.Result{Status: st, Text: fmt.Sprintf(format, a...), Hint: hint})
}
func (r *report) ok(format string, a ...any)   { r.add(check.OK, "", format, a...) }
func (r *report) info(format string, a ...any) { r.add(check.Info, "", format, a...) }

// missing is a piece remote on needs: a problem once the remote is set up here.
func (r *report) missing(hint, format string, a ...any) {
	st := check.Info
	if r.setUp {
		st = check.Problem
	}
	r.add(st, hint, format, a...)
}

func checks(s *system, version func(program string) string) []check.Result {
	_, conf := os.Stat(s.e.Paths.Config + "/remote.conf")
	r := &report{setUp: conf == nil || s.exists("session")}
	serve := s.e.Getenv("IROOST_REMOTE_LISTENER") == "serve"
	if rs, ok := s.load(); ok && rs["listener"] != "tsnet" {
		serve = true // a remote that is on was started the older way
	}
	if serve {
		s.checkTailscale(r)
	} else {
		s.checkNode(r)
	}
	if s.has("ttyd") {
		words := append(strings.Fields(version("ttyd")), "", "", "")
		r.ok("%s", strings.TrimSpace("ttyd "+strings.TrimSuffix(words[2], "-unknown")))
	} else if s.goos == "darwin" {
		r.missing("brew install ttyd", "no ttyd")
	} else {
		r.missing("apt install ttyd (or your distribution's ttyd package)", "no ttyd")
	}
	if serve && s.goos != "darwin" && s.tsOK() {
		s.checkOperator(r)
	}
	s.checkSettings(r)
	s.checkState(r)
	return r.lines
}

// checkNode: the gateway is a node of its own on the tailnet (the default): its state folder holds the node's key, so
// it must be private, and a first start needs the node signed in. Nothing of this machine's own Tailscale is needed,
// and no Funnel can publish it.
func (s *system) checkNode(r *report) {
	r.ok("listener: its own tailnet node (who signs in comes from the connection, WhoIs)")
	dir := s.file("node")
	fi, err := os.Stat(dir)
	switch {
	case err != nil:
		r.info("the node is not signed in yet: the first iroost remote on needs TS_AUTHKEY (a Tailscale auth key) in its environment, or the login link it prints from %s", s.file("remote.log"))
	case fi.Mode().Perm()&0o077 != 0:
		r.add(check.Problem, "chmod 700 "+dir, "the node's folder %s is %04o: it holds the node's key", dir, fi.Mode().Perm())
	default:
		r.ok("the node's key is kept in %s", dir)
	}
}

func (s *system) checkTailscale(r *report) {
	if !s.tsOK() {
		r.missing("tailscale.com/download", "no Tailscale")
		return
	}
	v, _ := s.ts("version")
	first, _, _ := strings.Cut(string(v), "\n")
	r.ok("tailscale %s", first)
	out, err := s.ts("status", "--json")
	if err != nil || len(out) == 0 {
		r.missing("open Tailscale, or run tailscale up", "Tailscale is not running")
		return
	}
	s.checkTailnet(r, tsInfo(out))
}

// checkTailnet: connected, with HTTPS certificates, and Funnel off.
func (s *system) checkTailnet(r *report, t tailnet) {
	if t.state == "Running" {
		r.ok("Tailscale: Running")
	} else {
		r.missing("open Tailscale, or run tailscale up", "Tailscale is not connected (%s)", t.state)
	}
	if t.certs > 0 && t.host != "" {
		r.ok("HTTPS certificates: %s", t.host)
	} else {
		r.missing("admin console: DNS → HTTPS Certificates (login.tailscale.com/admin/dns)", "HTTPS certificates are off")
	}
	if t.host == "" {
		return
	}
	switch s.funnel(t.host) {
	case yes:
		r.add(check.Problem, "remote refuses to publish while Funnel is on: tailscale funnel reset", "Funnel is on for %s:443", t.host)
	case no:
		r.ok("Funnel is off")
	default:
		r.info("cannot tell whether Funnel is on (tailscale serve status --json failed)")
	}
}

// checkOperator: on Linux serve needs root, or this user as Tailscale's operator.
func (s *system) checkOperator(r *report) {
	user := s.e.Getenv("USER")
	if s.root {
		r.ok("root: tailscale serve is allowed")
		return
	}
	var prefs struct{ OperatorUser string }
	out, err := s.ts("debug", "prefs")
	if err != nil || json.Unmarshal(out, &prefs) != nil {
		r.info("cannot tell whether %s may run tailscale serve (tailscale debug prefs failed)", user)
	} else if prefs.OperatorUser == user {
		r.ok("Tailscale operator: %s", user)
	} else {
		r.missing("sudo tailscale set --operator=$USER", "%s is not Tailscale's operator: tailscale serve needs root", user)
	}
}

// checkSettings: the settings remote on checks.
func (s *system) checkSettings(r *report) {
	for _, name := range []string{"IROOST_REMOTE_TTL", "IROOST_REMOTE_IDLE"} {
		if v := s.e.Getenv(name); v != "" {
			if _, err := seconds(v, name); err != nil {
				r.missing("hours, minutes or seconds, like 8h, 90m or 1h30m", "%s=%s: remote on refuses it", name, v)
			}
		}
	}
	pw := orDefault(s.e.Getenv("IROOST_REMOTE_PWLEN"), "16")
	if _, err := passwordLength(pw); err != nil {
		r.missing("12 or more", "IROOST_REMOTE_PWLEN=%s: remote on refuses it", pw)
	}
	r.info("expires after %s, idle logout after %s, %s-character password", orDefault(s.e.Getenv("IROOST_REMOTE_TTL"), "8h"),
		orDefault(s.e.Getenv("IROOST_REMOTE_IDLE"), "30m"), pw)
}

// checkState: the state, from the session file only.
func (s *system) checkState(r *report) {
	if !s.exists("session") {
		r.info("off")
		return
	}
	rs, ok := s.load()
	if !ok || !s.ours(rs["gwpid"], "gw", rs["uuid"]) {
		r.add(check.Problem, "iroost remote off", "a path may still be published: %s", orDefault(rs["url"], "the session in "+s.file("session")))
		return
	}
	logins := 0
	lines, _ := s.audit(rs.num("auditpos"))
	for _, l := range lines {
		if parseEvent(l).name == "login" {
			logins++
		}
	}
	r.ok("on: %s (until %s, for %s; %d login(s))", rs["url"], time.Unix(rs.num("expires"), 0).In(s.now().Location()).Format("15:04"),
		strings.ReplaceAll(rs["allow"], ",", ", "), logins)
}
