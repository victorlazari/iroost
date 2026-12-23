// Package notify is the alert a person gets when a session needs them: one tone, and a notification that names
// the tmux session, its agent, its folder and what it asks. `iroost _notify RECORD...` is the panel's, in a process
// of its own; `iroost notify` sends a sample. On a Mac, iroost's own app (app.go) makes a click open the session.
// The text comes from a session's screen: it reaches a notifier as an argument or as JSON on its input, never
// inside a script or a command line.
package notify

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
)

// Host is the computer the alerts sound and show on.
type Host struct {
	GOOS     string
	Has      func(program string) bool // it is on PATH
	Readable func(path string) bool
	// Run runs a program with stdin as its input and nothing shown; wait: until it ends.
	Run func(wait bool, stdin string, argv ...string)
	// Do runs a program to its end; its error says what the program said.
	Do   func(stdin string, argv ...string) error
	Bell func(tty string) // the bell of the terminal at this path
}

// host is this computer; a test puts a silent one in its place.
var host = Host{GOOS: runtime.GOOS, Has: cli.OnPath, Readable: readable, Run: run, Do: do, Bell: bell}

func readable(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

func run(wait bool, stdin string, argv ...string) {
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin = strings.NewReader(stdin)
	if wait {
		_ = c.Run()
		return
	}
	_ = c.Start() // the tone plays on after this process ends
}

func do(stdin string, argv ...string) error {
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin = strings.NewReader(stdin)
	out, err := c.CombinedOutput()
	if err == nil {
		return nil
	}
	if said := strings.TrimSpace(string(out)); said != "" {
		return fmt.Errorf("%s: %s", filepath.Base(argv[0]), said)
	}
	return fmt.Errorf("%s: %w", filepath.Base(argv[0]), err)
}

func bell(path string) {
	if tty, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		tty.WriteString("\a")
		tty.Close()
	}
}

// setting reads KEY from CONFIG/settings.conf, the answers `iroost setup` keeps; empty when it is not there.
func setting(e *cli.Env, key string) string {
	b, _ := os.ReadFile(filepath.Join(e.Paths.Config, "settings.conf"))
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && k == key {
			return v
		}
	}
	return ""
}

// sound is the tone's setting: 0 none, 1 the default sound, or a sound file. IROOST_SOUND wins; without it, the
// setup's sound=0 turns the tone off.
func sound(e *cli.Env) string {
	if v := e.Getenv("IROOST_SOUND"); v != "" {
		return v
	}
	if setting(e, "sound") == "0" {
		return "0"
	}
	return "1"
}

const (
	macSound   = "/System/Library/Sounds/Glass.aiff"
	linuxSound = "/usr/share/sounds/freedesktop/stereo/complete.oga"
)

// tone is the command that plays the alert tone for a sound setting: {"bell"} for the terminal's bell, nil for none.
func (h Host) tone(sound string) []string {
	switch {
	case sound == "0":
		return nil
	case h.GOOS == "darwin":
		return h.macTone(sound)
	}
	return h.linuxTone(sound)
}

// file is the sound file a setting names: the computer's standard one for 1.
func file(sound, standard string) string {
	if sound == "1" {
		return standard
	}
	return sound
}

func (h Host) macTone(sound string) []string {
	if f := file(sound, macSound); h.Readable(f) {
		return []string{"afplay", f}
	}
	return nil
}

func (h Host) linuxTone(sound string) []string {
	f, standard := file(sound, linuxSound), sound == "1"
	there, canberra := h.Readable(f), h.Has("canberra-gtk-play")
	switch {
	case there && h.Has("paplay"):
		return []string{"paplay", f}
	case standard && canberra:
		return []string{"canberra-gtk-play", "-i", "complete"}
	case there && canberra:
		return []string{"canberra-gtk-play", "-f", f}
	case standard:
		return []string{"bell"}
	}
	return nil
}

// cut is text in at most width characters, the last an ellipsis when some were dropped.
func cut(text string, width int) string {
	r := []rune(text)
	if len(r) <= width {
		return text
	}
	return string(r[:width-1]) + "…"
}

func plain(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

// alert is one record: kind<US>profile<US>session<US>model<US>repo<US>branch<US>text, or the older
// kind<US>profile<US>session<US>text.
type alert struct{ kind, profile, session, model, repo, branch, text string }

func parse(record string) alert {
	f := append(strings.Split(record, "\x1f"), "", "", "", "")
	if len(f) >= 7+4 {
		return alert{f[0], f[1], f[2], f[3], f[4], f[5], f[6]}
	}
	return alert{kind: f[0], profile: f[1], session: f[2], text: f[3]}
}

// with is " (TEXT)" style decoration: before+text+after, or nothing when text is empty.
func with(before, text, after string) string {
	if text == "" {
		return ""
	}
	return before + text + after
}

// shown is how many alerts get a notification of their own; more than that, and all but two share one.
const shown = 3

// ring plays the tone, once.
func ring(e *cli.Env) {
	switch tone := host.tone(sound(e)); {
	case len(tone) == 1:
		host.Bell("/dev/tty")
	case tone != nil:
		host.Run(false, "", tone...)
	}
}

// name is how a session is called among several: PROFILE/SESSION (MODEL).
func (a alert) name() string { return a.profile + "/" + a.session + with(" (", a.model, ")") }

// note is the alert's own notification; a click on it opens its session. A profile cannot hold a /, so no two
// sessions, and no fixed group, share an id.
func (a alert) note() note {
	verb := "needs input"
	if a.kind == "done" {
		verb = "finished"
	}
	text := plain(a.text)
	if text == "" {
		text = "waiting for your input in tmux session " + a.session + " (" + a.profile + ")"
	}
	return note{title: "tmux: " + a.session + with(" (", a.model, ")") + " — " + verb,
		subtitle: "profile: " + a.profile + with(" · ", a.repo, "") + with(" (", a.branch, ")"), body: cut(text, 240),
		group: "iroost/" + a.profile + "/" + a.session, click: []string{a.profile, a.session}}
}

// Alerts sounds and shows the panel's alerts: one tone however many there are, a notification each, up to three.
func Alerts(e *cli.Env, records []string) {
	ring(e)
	if e.Getenv("IROOST_NOTIFY") == "0" {
		return
	}
	each := len(records)
	if each > shown {
		each = shown - 1
	}
	var more []string
	for i, r := range records {
		if a := parse(r); i < each {
			post(e, a.note(), false)
		} else {
			more = append(more, a.name())
		}
	}
	if more != nil {
		// No session is named: a click only brings the panel forward.
		post(e, note{title: strconv.Itoa(len(more)) + " more tmux sessions need you", subtitle: "iroost",
			body: cut(strings.Join(more, ", "), 240), group: "iroost-more", click: []string{}}, false)
	}
}

const appleScript = "on run argv\ndisplay notification (item 3 of argv) with title (item 1 of argv) subtitle (item 2 of argv)\nend run\n"

var markup = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// note is one notification.
type note struct {
	title, subtitle, body, group string
	click                        []string // the words after `iroost _clicked`; nil: a click only dismisses
}

// One shows one notification, and silently none where there is no notifier. group: a later one of the same group
// takes the place of the earlier (iroost's app and terminal-notifier).
func One(e *cli.Env, title, subtitle, body, group string) {
	post(e, note{title: title, subtitle: subtitle, body: body, group: group}, false)
}

// post shows one notification. On a Mac it goes through iroost's app once a click on it has been seen; trial: as
// soon as the app exists (iroost notify, the doctor's test).
func post(e *cli.Env, n note, trial bool) {
	text := []string{n.title, n.subtitle, n.body}
	if host.GOOS == "darwin" {
		// An app that fails leaves the alert to the routes below.
		if host.Readable(appletPath(e)) && (trial || there(clickedMark(e))) && viaApp(e, n) == nil {
			return
		}
		if !host.Has("terminal-notifier") {
			host.Run(true, appleScript, "osascript", "-", n.title, n.subtitle, n.body)
			return
		}
		for i, t := range text { // a leading - would read as one of its options
			if strings.HasPrefix(t, "-") {
				text[i] = " " + t
			}
		}
		host.Run(true, "", "terminal-notifier", "-title", text[0], "-subtitle", text[1], "-message", text[2], "-group", n.group)
		return
	}
	if e.Getenv("DISPLAY")+e.Getenv("WAYLAND_DISPLAY") == "" || !host.Has("notify-send") {
		return
	}
	for i, t := range text { // most daemons read markup
		text[i] = markup.Replace(t)
	}
	argv := []string{"notify-send", "-a", "iroost"}
	if path := linuxIcon(e); path != "" {
		argv = append(argv, "-i", path)
	}
	host.Run(true, "", append(argv, "--", text[0], with("", text[1], " — ")+text[2])...)
}

// sample is what `iroost notify` sends, to check the tone and the notifications on this computer.
var sample = strings.Join([]string{"question", "macbook", "iroost", "opus", "iroost", "main",
	"Do you want to proceed with applying the sidebar menu and notification changes?"}, "\x1f")

// Verbs are `iroost notify`, the panel's `iroost _notify RECORD...` and the app's `iroost _clicked [PROFILE SESSION]`.
// goTo is the layout's `_goto`.
func Verbs(goTo cli.Verb) map[string]cli.Verb {
	return map[string]cli.Verb{
		"_notify": func(e *cli.Env, args []string) int { Alerts(e, args); return 0 },
		"notify":  func(e *cli.Env, _ []string) int { try(e); return 0 },
		"_clicked": func(e *cli.Env, args []string) int {
			return clicked(e, goTo, args)
		},
	}
}

// try is `iroost notify`: the tone and the sample. Its session is made up, so a click on it only confirms that
// clicks work.
func try(e *cli.Env) {
	ring(e)
	if e.Getenv("IROOST_NOTIFY") == "0" {
		return
	}
	n := parse(sample).note()
	n.click = []string{"--test"}
	post(e, n, true)
}

// viaApp posts one notification through iroost's app.
func viaApp(e *cli.Env, n note) error {
	in, err := payload(e, n)
	if err != nil {
		return err
	}
	return host.Do(in, appletPath(e), "post")
}

// noPanel is `_goto`'s exit code when no panel is open here.
const noPanel = 2

// clicked is a click on a notification: it proves clicks work here, then asks the open panel for the session.
func clicked(e *cli.Env, goTo cli.Verb, args []string) int {
	if host.Readable(appletPath(e)) {
		_ = os.WriteFile(clickedMark(e), nil, 0o600) // without it, alerts keep today's route
	}
	if len(args) == 1 && args[0] == "--test" {
		post(e, note{title: "Clickable notifications are on", body: "A click on an alert now opens its session.",
			group: "iroost-test"}, false)
		return 0
	}
	code := goTo(e, args)
	if code == noPanel {
		body := "Run iroost open"
		if len(args) == 2 {
			body += " to see " + plain(args[1]) + " (" + plain(args[0]) + ")"
		}
		post(e, note{title: "iroost is not open", body: cut(body, 240), group: "iroost-closed"}, false)
	}
	return code
}

func info(text, hint string) check.Result {
	return check.Result{Status: check.Info, Text: text, Hint: hint}
}
func ok(text string) check.Result { return check.Result{Status: check.OK, Text: text} }

// toneLine is the doctor's line about the tone; false when it has nothing to say (the tone is off).
func toneLine(h Host, sound string) (check.Result, bool) {
	tone := h.tone(sound)
	switch {
	case len(tone) == 1:
		return info("tone: terminal bell (no default sound for paplay, no canberra-gtk-play)", ""), true
	case tone != nil:
		return ok("tone: " + tone[0]), true
	case sound == "0":
		return check.Result{}, false
	case sound == "1":
		return info("no tone: the default sound is missing", ""), true
	case !h.Readable(sound):
		return info("tone: cannot read "+sound, ""), true
	}
	return info("no tone: no paplay or canberra-gtk-play for "+sound, ""), true
}

// notifierLine is the doctor's line about what shows notifications here.
func notifierLine(e *cli.Env, h Host, display bool) check.Result {
	if h.GOOS == "darwin" {
		return macLine(e, h)
	}
	switch {
	case !h.Has("notify-send"):
		return info("no notify-send", "install libnotify (libnotify-bin on Debian/Ubuntu)")
	case !display:
		return info("notify-send, but no $DISPLAY or $WAYLAND_DISPLAY here: no notifications", "")
	}
	return ok("notifications: notify-send")
}

// macLine says how far the clickable notifications are, with the fix that takes the next step.
func macLine(e *cli.Env, h Host) check.Result {
	switch state(e) {
	case appBroken:
		r := info("notifications: iroost.app is damaged", "iroost doctor --fix makes it again")
		r.Fix = fix(e, "rebuild the notification app")
		return r
	case appMade:
		return info("notifications: iroost.app is made, not clicked yet",
			"iroost notify sends a test: allow it when macOS asks, then click it")
	case appStale:
		r := info("notifications: iroost.app is from another iroost", "iroost doctor --fix updates it")
		r.Fix = fix(e, "update the notification app")
		return r
	case appReady:
		return ok("notifications: iroost.app (a click opens the session)")
	}
	text := "notifications: osascript (a click opens Script Editor)"
	if h.Has("terminal-notifier") {
		text = "notifications: terminal-notifier (a click does nothing)"
	}
	r := info(text, "iroost doctor --fix makes a click open the session")
	r.Fix = fix(e, "make a click on a notification open its session")
	return r
}

// Checks are the doctor's lines about alerts. Informational only: a computer without a notifier still runs the panel.
func Checks(e *cli.Env) []check.Result {
	var out []check.Result
	snd, notifications := sound(e), e.Getenv("IROOST_NOTIFY") != "0"
	switch {
	case snd == "0" && e.Getenv("IROOST_SOUND") == "":
		out = append(out, info("tone off (sound=0 in settings.conf: iroost setup turns it on)", ""))
	case snd == "0":
		out = append(out, info("tone off (IROOST_SOUND=0)", ""))
	}
	if !notifications {
		out = append(out, info("notifications off (IROOST_NOTIFY=0)", ""))
	}
	if line, any := toneLine(host, snd); any {
		out = append(out, line)
	}
	if notifications {
		out = append(out, notifierLine(e, host, e.Getenv("DISPLAY")+e.Getenv("WAYLAND_DISPLAY") != ""))
	}
	return append(out, info("iroost notify sends a test", ""))
}
