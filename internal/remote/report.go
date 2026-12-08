package remote

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// statusText is `iroost remote status` for a remote that is on: its session file, its part of the audit trail
// (logins, failures and lockouts), the browsers open now and whether ttyd still runs. Never the password.
func statusText(rs session, lines []string, now time.Time, browsers int, ttyd bool, rdir string) string {
	t := count(lines)
	lk := t.lockedAt(now)
	left := rs.num("expires") - now.Unix()
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	p("remote: on")
	p("  url:      %s", rs["url"])
	p("  allowed:  %s", strings.ReplaceAll(rs["allow"], ",", ", "))
	p("  expires:  %s (in %dh%dm)", time.Unix(rs.num("expires"), 0).In(now.Location()).Format("15:04"), left/3600, left%3600/60)
	p("  idle:     a browser is logged out after %s without input", orDefault(rs["idle"], "30m"))
	if t.logins > 0 {
		p("  logins:   %d (last %s at %s)", t.logins, t.last, clock(t.lastAt))
	} else {
		p("  logins:   none yet")
	}
	if t.fails > 0 {
		tail := ""
		if len(lk) > 0 {
			tail = "; locked: " + strings.Join(lk, ", ")
		}
		p("  failures: %d%s", t.fails, tail)
	}
	where := rdir + "/gw.sock"
	if rs["port"] != "" {
		where = "127.0.0.1:" + rs["port"]
	}
	if rs["listener"] == "tsnet" {
		p("  gateway:  pid %s, its own tailnet node %s (who signs in comes from the connection)", rs["gwpid"], rs["host"])
	} else {
		p("  gateway:  pid %s, %s", rs["gwpid"], where)
		p("  serve:    pid %s (the path ends with it; it ends with the gateway)", rs["servepid"])
	}
	if ttyd {
		p("  ttyd:     pid %s, %d browser(s) connected", rs["ttydpid"], browsers)
	} else {
		p("  ttyd:     stopped (iroost remote off, then on)")
	}
	return b.String()
}

// tally is what a remote's part of the audit trail adds up to.
type tally struct {
	logins, fails int
	last, lastAt  string            // the last login: who and when
	locked        map[string]string // a login => until when it is locked out
}

func count(lines []string) tally {
	t := tally{locked: map[string]string{}}
	for _, l := range lines {
		ev := parseEvent(l)
		switch ev.name {
		case "login":
			t.logins++
			t.last, t.lastAt = ev.kv["user"], ev.time
		case "failure":
			t.fails++
		case "lockout":
			t.locked[ev.kv["user"]] = ev.kv["until"]
		}
	}
	return t
}

// lockedAt lists the logins still locked out at now, "LOGIN until HH:MM".
func (t tally) lockedAt(now time.Time) []string {
	var out []string
	stamp := now.Format("2006-01-02T15:04:05")
	for _, u := range sortedKeys(t.locked) {
		if until := t.locked[u]; len(until) >= 19 && until[:19] > stamp {
			out = append(out, u+" until "+clock(until))
		}
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// offText is the status of a remote that is off: why, when the kill switch did it (the last shutdown in the whole
// audit trail).
func offText(audit []byte, rdir string) string {
	last := event{}
	for _, l := range strings.Split(string(audit), "\n") {
		if ev := parseEvent(l); ev.name == "shutdown" {
			last = ev
		}
	}
	if last.kv["reason"] == "killswitch" {
		return fmt.Sprintf("remote: off: the kill switch turned it off at %s (20 wrong passwords; %s/audit.log)\n", clock(last.time), rdir)
	}
	return "remote: off\n"
}

// signsOut are the events that end a browser's session.
var signsOut = map[string]bool{"logout": true, "idle-out": true}

// signedIn lists the sessions with a login and no logout or idle-out since the gateway's last start, "LOGIN since
// HH:MM", in the order they first signed in.
func signedIn(lines []string) []string {
	signed, since := map[string]string{}, map[string]string{}
	var order []string
	for _, l := range lines {
		ev := parseEvent(l)
		id := ev.kv["sid"]
		switch {
		case ev.name == "start":
			signed, since, order = map[string]string{}, map[string]string{}, nil
		case !sidForm.MatchString(id):
		case ev.name == "login":
			if !contains(order, id) {
				order = append(order, id)
			}
			signed[id], since[id] = ev.kv["user"], clock(ev.time)
		case signsOut[ev.name]:
			delete(signed, id)
		}
	}
	var out []string
	for _, id := range order {
		if user, in := signed[id]; in {
			out = append(out, user+" since "+since[id])
		}
	}
	return out
}

var sidForm = regexp.MustCompile(`^[0-9a-f]+$`)

// whoText is `iroost remote who`: the logins signed in now, from the audit trail since the gateway's last start (a
// login whose session has no logout or idle-out yet), and the browsers' layouts open now.
func whoText(lines []string, browsers int, idle string) string {
	signed := signedIn(lines)
	var b strings.Builder
	if len(signed) > 0 {
		fmt.Fprintf(&b, "signed in: %d\n", len(signed))
	} else {
		b.WriteString("signed in: none\n")
	}
	for _, line := range signed {
		b.WriteString("  " + line + "\n")
	}
	fmt.Fprintf(&b, "browsers open now: %d\n", browsers)
	if len(signed) > browsers {
		fmt.Fprintf(&b, "(a browser closed without logging out stays signed in until its idle logout, after %s)\n", orDefault(idle, "30m"))
	}
	return b.String()
}
