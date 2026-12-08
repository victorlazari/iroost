// Package remote is `iroost remote`: the panel in a browser on your tailnet (docs/remote.md). ttyd runs a fresh
// `iroost open` per browser on a private Unix socket; the gateway (`iroost remote serve`, internal/gateway) checks
// the Tailscale login against the allowlist and the password, then proxies to it; `tailscale serve` (never funnel)
// publishes the gateway at https://<machine>.<tailnet>.ts.net/<uuid>/. The gateway listens on a 0600 Unix socket,
// except on macOS, where the app's serve cannot reach one: 127.0.0.1 there. The session file (0600) keeps the URL
// and the password so they can be copied again.
package remote

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var durationForm = regexp.MustCompile(`^([0-9]+[hms])+$`)
var durationPart = regexp.MustCompile(`([0-9]+)([hms])`)
var bareWord = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+,-]+$`)

// quoted is s as a person would type it in a shell: bare when it can be.
func quoted(s string) string {
	if bareWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// seconds reads a duration like 8h, 90m or 1h30m. name is the flag or variable it came from, for the error.
func seconds(v, name string) (int, error) {
	if !durationForm.MatchString(v) {
		return 0, fmt.Errorf("%s takes hours, minutes or seconds, like 8h, 90m or 1h30m (got %s)", name, quoted(v))
	}
	total := 0
	for _, m := range durationPart.FindAllStringSubmatch(v, -1) {
		n, _ := strconv.Atoi(m[1])
		total += n * map[string]int{"h": 3600, "m": 60, "s": 1}[m[2]]
	}
	if total <= 0 {
		return 0, fmt.Errorf("%s must be more than 0", name)
	}
	return total, nil
}

// alphabet has no look-alikes (0/O, 1/l/I): about 5.8 bits a character.
const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"

// password is a new password of n characters.
func password(n int) string {
	out := make([]byte, 0, n)
	buf := make([]byte, 64)
	for len(out) < n {
		_, _ = rand.Read(buf) // never fails (crypto/rand aborts the program when the system has no randomness)
		for _, b := range buf {
			// 224 is the largest multiple of the alphabet's 56 in a byte: no character is likelier than another.
			if b < 224 && len(out) < n {
				out = append(out, alphabet[int(b)%len(alphabet)])
			}
		}
	}
	return string(out)
}

var digits = regexp.MustCompile(`^[0-9]+$`)

// passwordLength reads IROOST_REMOTE_PWLEN: 16 when unset, never under 12.
func passwordLength(v string) (int, error) {
	if v == "" {
		return 16, nil
	}
	n, err := strconv.Atoi(v)
	if !digits.MatchString(v) || err != nil || n < 12 {
		return 0, fmt.Errorf("IROOST_REMOTE_PWLEN must be 12 or more (got %s)", v)
	}
	return n, nil
}

var uuidForm = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func isUUID(s string) bool { return uuidForm.MatchString(s) }

// newUUID is a random (version 4) UUID: the path the remote is published under.
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

var port = regexp.MustCompile(`^[0-9]+$`)

// ours reports whether a process's full command line (args) is this remote's what: watch, serve, gw or ttyd. It is
// told by the UUID in its command line, never by its name alone, so a PID reused by another process (after a
// reboot, a crash) never matches.
func ours(args, what, uuid string) bool {
	is, known := shapes[what]
	return known && uuid != "" && is(args, uuid)
}

// shapes are the command lines of a remote's processes.
var shapes = map[string]func(args, uuid string) bool{
	"watch": func(args, uuid string) bool { return strings.HasSuffix(args, " remote watch "+uuid) },
	"serve": servesUUID,
	"gw":    func(args, uuid string) bool { return after(args, " remote serve ", " --base /"+uuid+"/ ") },
	"ttyd":  func(args, uuid string) bool { return after(args, "ttyd ", " -b /"+uuid+" ") },
}

// after: args holds program, and option among the words after it.
func after(args, program, option string) bool {
	_, rest, ok := strings.Cut(args, program)
	return ok && strings.Contains(" "+rest, option)
}

// servesUUID: a `tailscale serve` that publishes /uuid to the gateway's port or socket, its last word.
func servesUUID(args, uuid string) bool {
	_, rest, _ := strings.Cut(args, " serve ")
	_, target, path := strings.Cut(" "+rest, " --set-path /"+uuid+" ")
	if tcp, ok := strings.CutPrefix(target, "http://127.0.0.1:"); ok {
		p, ok := strings.CutSuffix(tcp, "/"+uuid)
		return ok && port.MatchString(p)
	}
	return path && strings.HasPrefix(target, "unix:/")
}

// session is the session file: the remote that is on, key => value.
type session map[string]string

func parseSession(text string) session {
	rs := session{}
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && k != "" {
			rs[k] = v
		}
	}
	return rs
}

func (rs session) String() string {
	keys := make([]string, 0, len(rs))
	for k := range rs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k + "=" + rs[k] + "\n")
	}
	return b.String()
}

// num is a number kept in the session file; 0 when it is not one.
func (rs session) num(key string) int64 {
	n, _ := strconv.ParseInt(rs[key], 10, 64)
	return n
}

// auditAfter returns the complete lines of the audit trail after byte pos, and the position after them. A line
// still being written (no final newline yet) waits for the next call.
func auditAfter(data []byte, pos int64) ([]string, int64) {
	if pos < 0 || pos >= int64(len(data)) {
		return nil, pos
	}
	rest := string(data[pos:])
	end := strings.LastIndexByte(rest, '\n')
	if end < 0 {
		return nil, pos
	}
	var lines []string
	for _, l := range strings.Split(rest[:end], "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines, pos + int64(end) + 1
}

// event is one audit line: "TIME NAME key=value...". Only the fixed names and keys are read; control characters
// are dropped.
type event struct {
	time, name string
	kv         map[string]string
}

func parseEvent(line string) event {
	line = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, line)
	w := strings.Fields(line)
	ev := event{kv: map[string]string{}}
	if len(w) > 0 {
		ev.time = w[0]
	}
	if len(w) > 1 {
		ev.name = w[1]
		for _, f := range w[2:] {
			if k, v, ok := strings.Cut(f, "="); ok {
				if _, seen := ev.kv[k]; !seen {
					ev.kv[k] = v
				}
			}
		}
	}
	return ev
}

// clock is HH:MM of an audit time (2026-12-06T10:16:00Z); the text as it is when it is not one.
func clock(t string) string {
	if _, rest, ok := strings.Cut(t, "T"); ok && len(rest) >= 5 && rest[2] == ':' {
		return rest[:5]
	}
	return t
}

// cut is text in at most n characters, the last an ellipsis when it was longer.
func cut(text string, n int) string {
	r := []rune(text)
	if len(r) <= n {
		return text
	}
	return string(r[:n-1]) + "…"
}

// note is one alert: its kind (a notification group of its own, so a later alert never replaces one of another
// kind) and its text.
type note struct{ kind, text string }

// alerter turns the watcher's audit lines into alerts: a login, a lockout, the kill switch, the TTL; wrong
// passwords as one "N wrong passwords (LOGIN, ...)" at most every 30 s (later ones wait for the next, or for the
// last read, flush). logout and idle-out are recorded only.
type alerter struct {
	fails    int
	who      []string
	lastFail int64
	ended    string // the reason of the gateway's shutdown line
	flush    bool
}

func (a *alerter) feed(lines []string, now int64) []note {
	var out []note
	for _, l := range lines {
		out = append(out, a.one(parseEvent(l))...)
	}
	if a.fails > 0 && (a.flush || now-a.lastFail >= 30) {
		s := "s"
		if a.fails == 1 {
			s = ""
		}
		out = append(out, note{"failure", fmt.Sprintf("%d wrong password%s (%s)", a.fails, s, cut(strings.Join(a.who, ", "), 80))})
		a.fails, a.lastFail, a.who = 0, now, nil
	}
	return out
}

// shutdowns are the ends of a gateway worth an alert, by the reason in its shutdown line.
var shutdowns = map[string]string{"killswitch": "turned off: 20 wrong passwords", "ttl": "expired, turned off"}

// one takes one event in: its alert when it is worth one now.
func (a *alerter) one(ev event) []note {
	user := ev.kv["user"]
	switch ev.name {
	case "login":
		return []note{{"login", user + " logged in"}}
	case "failure":
		a.fails++
		if !contains(a.who, user) {
			a.who = append(a.who, user)
		}
	case "lockout":
		return []note{{"lockout", user + " locked out until " + clock(ev.kv["until"]) + " (5 wrong passwords)"}}
	case "shutdown":
		a.ended = ev.kv["reason"]
		if text, ok := shutdowns[a.ended]; ok {
			return []note{{a.ended, text}}
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// normalAllow is the allowlist as it is kept: lowercase, no spaces, no empty entries.
func normalAllow(s string) string {
	var out []string
	for _, a := range strings.Split(strings.Join(strings.Fields(s), ""), ",") {
		if a != "" {
			out = append(out, strings.ToLower(a))
		}
	}
	return strings.Join(out, ",")
}

var loginForm = regexp.MustCompile(`^[^@]+@[^@]+$`)

// checkAllow: Tailscale logins are an e-mail, or name@github, name@passkey (no dot after the @).
func checkAllow(allow string) error {
	if allow == "" {
		return errors.New("remote on: no login allowed in")
	}
	for _, a := range strings.Split(allow, ",") {
		if !loginForm.MatchString(a) {
			return fmt.Errorf("not a Tailscale login (like you@example.com): %s", a)
		}
	}
	return nil
}

// onOptions are `remote on`'s arguments and settings.
type onOptions struct {
	allow, ttl, idle string
	from             string // where ttl came from, for its error: --ttl or IROOST_REMOTE_TTL
	secs             int    // ttl in seconds, for the expiry shown
	pwLen            int
	serve            bool // IROOST_REMOTE_LISTENER=serve: the older way, `tailscale serve` in front of the gateway
}

const onUsage = "usage: iroost remote on [--allow EMAIL[,EMAIL...]] [--ttl 8h] (or IROOST_REMOTE_TTL=8h; IROOST_REMOTE_IDLE=30m)"

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func onArgs(args []string, getenv func(string) string) (onOptions, error) {
	o := onOptions{ttl: orDefault(getenv("IROOST_REMOTE_TTL"), "8h"), from: "IROOST_REMOTE_TTL", idle: orDefault(getenv("IROOST_REMOTE_IDLE"), "30m")}
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		if name != "--allow" && name != "--ttl" {
			return o, errors.New(onUsage)
		}
		if !inline {
			if i+1 >= len(args) {
				return o, fmt.Errorf("%s (%s needs a value)", onUsage, name)
			}
			i++
			value = args[i]
		}
		if name == "--allow" {
			o.allow = value
		} else {
			o.ttl, o.from = value, "--ttl"
		}
	}
	return o, nil
}
