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
	logins, fails := 0, 0
	last, lastAt := "", ""
	locked := map[string]string{}
	for _, l := range lines {
		ev := parseEvent(l)
		switch ev.name {
		case "login":
			logins++
			last, lastAt = ev.kv["user"], ev.time
		case "failure":
			fails++
		case "lockout":
			locked[ev.kv["user"]] = ev.kv["until"]
		}
	}
	var lk []string
	stamp := now.Format("2006-01-02T15:04:05")
	for _, u := range sortedKeys(locked) {
		if until := locked[u]; len(until) >= 19 && until[:19] > stamp {
			lk = append(lk, u+" until "+clock(until))
		}
	}
	left := rs.num("expires") - now.Unix()
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	p("remote: on")
	p("  url:      %s", rs["url"])
	p("  allowed:  %s", strings.ReplaceAll(rs["allow"], ",", ", "))
	p("  expires:  %s (in %dh%dm)", time.Unix(rs.num("expires"), 0).In(now.Location()).Format("15:04"), left/3600, left%3600/60)
	p("  idle:     a browser is logged out after %s without input", orDefault(rs["idle"], "30m"))
	if logins > 0 {
		p("  logins:   %d (last %s at %s)", logins, last, clock(lastAt))
	} else {
		p("  logins:   none yet")
	}
	if fails > 0 {
		tail := ""
		if len(lk) > 0 {
			tail = "; locked: " + strings.Join(lk, ", ")
		}
		p("  failures: %d%s", fails, tail)
	}
	where := rdir + "/gw.sock"
	if rs["port"] != "" {
		where = "127.0.0.1:" + rs["port"]
	}
	p("  gateway:  pid %s, %s", rs["gwpid"], where)
	p("  serve:    pid %s (the path ends with it; it ends with the gateway)", rs["servepid"])
	if ttyd {
		p("  ttyd:     pid %s, %d browser(s) connected", rs["ttydpid"], browsers)
	} else {
		p("  ttyd:     stopped (iroost remote off, then on)")
	}
	return b.String()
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

var sidForm = regexp.MustCompile(`^[0-9a-f]+$`)

// whoText is `iroost remote who`: the logins signed in now, from the audit trail since the gateway's last start (a
// login whose session has no logout or idle-out yet), and the browsers' layouts open now.
func whoText(lines []string, browsers int, idle string) string {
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
		case ev.name == "logout" || ev.name == "idle-out":
			delete(signed, id)
		}
	}
	var b strings.Builder
	if len(signed) > 0 {
		fmt.Fprintf(&b, "signed in: %d\n", len(signed))
	} else {
		b.WriteString("signed in: none\n")
	}
	for _, id := range order {
		if user, in := signed[id]; in {
			fmt.Fprintf(&b, "  %s since %s\n", user, since[id])
		}
	}
	fmt.Fprintf(&b, "browsers open now: %d\n", browsers)
	if len(signed) > browsers {
		fmt.Fprintf(&b, "(a browser closed without logging out stays signed in until its idle logout, after %s)\n", orDefault(idle, "30m"))
	}
	return b.String()
}
