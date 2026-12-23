package notify

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

// call is one program a test's computer was asked to run.
type call struct {
	Wait  bool
	Stdin string
	Argv  []string
}

// fake is a computer that makes no sound and shows nothing: it records.
type fake struct {
	calls []call
	bells int
}

func (f *fake) host(goos string, have []string, readable ...string) Host {
	in := func(list []string, x string) bool {
		for _, v := range list {
			if v == x {
				return true
			}
		}
		return false
	}
	return Host{GOOS: goos, Has: func(p string) bool { return in(have, p) }, Readable: func(p string) bool { return in(readable, p) },
		Run: func(wait bool, stdin string, argv ...string) { f.calls = append(f.calls, call{wait, stdin, argv}) },
		Do: func(stdin string, argv ...string) error {
			f.calls = append(f.calls, call{true, stdin, argv})
			return nil
		},
		Bell: func(string) { f.bells++ }}
}

func env(t *testing.T, kv ...string) *cli.Env {
	t.Helper()
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return &cli.Env{Getenv: func(k string) string { return m[k] }, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
		Self:  "/opt/bin/iroost",
		Paths: profile.Paths{Config: t.TempDir(), State: filepath.Join(t.TempDir(), "iroost")}}
}

func use(t *testing.T, h Host) {
	t.Helper()
	old := host
	host = h
	t.Cleanup(func() { host = old })
}

const (
	glass    = "/System/Library/Sounds/Glass.aiff"
	complete = "/usr/share/sounds/freedesktop/stereo/complete.oga"
)

func TestTheToneFollowsTheSoundSettingAndWhatTheComputerHas(t *testing.T) {
	f := &fake{}
	for _, c := range []struct {
		name, goos, sound string
		have, readable    []string
		want              []string
	}{
		{"mac default", "darwin", "1", nil, []string{glass}, []string{"afplay", glass}},
		{"mac off", "darwin", "0", nil, []string{glass}, nil},
		{"mac own file", "darwin", "/s/own.aiff", nil, []string{"/s/own.aiff"}, []string{"afplay", "/s/own.aiff"}},
		{"mac file missing", "darwin", "/s/own.aiff", nil, []string{glass}, nil},
		{"mac default missing", "darwin", "1", nil, nil, nil},
		{"linux paplay", "linux", "1", []string{"paplay", "canberra-gtk-play"}, []string{complete}, []string{"paplay", complete}},
		{"linux canberra by name", "linux", "1", []string{"canberra-gtk-play"}, []string{complete}, []string{"canberra-gtk-play", "-i", "complete"}},
		{"linux canberra, no default file", "linux", "1", []string{"paplay", "canberra-gtk-play"}, nil, []string{"canberra-gtk-play", "-i", "complete"}},
		{"linux canberra own file", "linux", "/s/x.oga", []string{"canberra-gtk-play"}, []string{"/s/x.oga"}, []string{"canberra-gtk-play", "-f", "/s/x.oga"}},
		{"linux bell", "linux", "1", nil, []string{complete}, []string{"bell"}},
		{"linux own file, nothing plays it", "linux", "/s/x.oga", nil, []string{"/s/x.oga"}, nil},
		{"linux own file missing", "linux", "/s/x.oga", []string{"paplay", "canberra-gtk-play"}, nil, nil},
		{"linux off", "linux", "0", []string{"paplay"}, []string{complete}, nil},
	} {
		if got := f.host(c.goos, c.have, c.readable...).tone(c.sound); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTheSetupsSettingTurnsTheToneOffUnlessTheVariableSpeaks(t *testing.T) {
	e := env(t)
	if got := sound(e); got != "1" {
		t.Fatalf("nothing set: %q, want 1", got)
	}
	os.WriteFile(filepath.Join(e.Paths.Config, "settings.conf"), []byte("# iroost\nstart=1\nsound=0\n"), 0o600)
	if got := sound(e); got != "0" {
		t.Fatalf("sound=0 in settings.conf: %q, want 0", got)
	}
	e2 := env(t, "IROOST_SOUND", "1")
	os.WriteFile(filepath.Join(e2.Paths.Config, "settings.conf"), []byte("sound=0\n"), 0o600)
	if got := sound(e2); got != "1" {
		t.Fatalf("the variable wins: %q, want 1", got)
	}
	e3 := env(t)
	os.WriteFile(filepath.Join(e3.Paths.Config, "settings.conf"), []byte("sound=1\nsoundtrack=0\n"), 0o600)
	if got := sound(e3); got != "1" {
		t.Fatalf("sound=1: %q", got)
	}
}

func TestCutKeepsWidthCharactersWithAnEllipsis(t *testing.T) {
	for _, c := range []struct {
		in   string
		w    int
		want string
	}{{"abc", 3, "abc"}, {"abcd", 3, "ab…"}, {"ação!", 4, "açã…"}, {"", 3, ""}} {
		if got := cut(c.in, c.w); got != c.want {
			t.Errorf("cut(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
	}
}

func rec(f ...string) string { return strings.Join(f, "\x1f") }

func TestAnAlertNamesTheSessionItsAgentItsFolderAndWhatItAsks(t *testing.T) {
	f := &fake{}
	use(t, f.host("darwin", []string{"terminal-notifier"}, glass))
	Alerts(env(t), []string{rec("question", "mac", "api", "opus", "iroost", "main", "Do you\x07 want\n to proceed?")})
	want := []call{
		{false, "", []string{"afplay", glass}},
		{true, "", []string{"terminal-notifier", "-title", "tmux: api (opus) — needs input", "-subtitle", "profile: mac · iroost (main)",
			"-message", "Do you want to proceed?", "-group", "iroost/mac/api"}},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls:\n%#v\nwant:\n%#v", f.calls, want)
	}
}

func TestAFinishedSessionAndAShortRecord(t *testing.T) {
	f := &fake{}
	use(t, f.host("darwin", []string{"terminal-notifier"}))
	Alerts(env(t), []string{rec("done", "mac", "api", "", "", "", ""), rec("question", "srv", "web", "-rf is fine?"),
		rec("done", "srv", "old", "all green")})
	if got := f.calls[2].Argv; got[2] != "tmux: old — finished" || got[6] != "all green" {
		t.Errorf("a four-field record that finished: %q", got)
	}
	if f.calls = f.calls[:2]; len(f.calls) != 2 {
		t.Fatalf("%d calls, want 2 (no tone: no sound file): %#v", len(f.calls), f.calls)
	}
	a, b := f.calls[0].Argv, f.calls[1].Argv
	if a[2] != "tmux: api — finished" || a[4] != "profile: mac" || a[6] != "waiting for your input in tmux session api (mac)" {
		t.Errorf("a finished session with no text: %q", a)
	}
	// A leading dash would read as one of terminal-notifier's options.
	if b[2] != "tmux: web — needs input" || b[6] != " -rf is fine?" || b[8] != "iroost/srv/web" {
		t.Errorf("a four-field record: %q", b)
	}
}

func TestTheBodyIsCutTo240Characters(t *testing.T) {
	f := &fake{}
	use(t, f.host("darwin", []string{"terminal-notifier"}))
	Alerts(env(t), []string{rec("question", "p", "s", strings.Repeat("é", 300))})
	body := []rune(f.calls[0].Argv[6])
	if len(body) != 240 || body[239] != '…' {
		t.Fatalf("%d characters ending in %q", len(body), body[len(body)-1])
	}
}

func TestOneToneHoweverManyAndAtMostThreeNotifications(t *testing.T) {
	var recs []string
	for _, s := range []string{"a", "b", "c", "d"} {
		recs = append(recs, rec("question", "mac", s, "opus", "", "", "x"))
	}
	f := &fake{}
	use(t, f.host("darwin", []string{"terminal-notifier"}, glass))
	Alerts(env(t), recs[:3])
	if len(f.calls) != 4 || f.calls[0].Argv[0] != "afplay" || f.calls[3].Argv[8] != "iroost/mac/c" {
		t.Fatalf("three alerts: want the tone and three notifications, each its own: %#v", f.calls)
	}
	f.calls = nil
	Alerts(env(t), recs)
	if len(f.calls) != 4 {
		t.Fatalf("four alerts: %d calls, want the tone, two notifications and one for the rest", len(f.calls))
	}
	more := f.calls[3].Argv
	if more[2] != "2 more tmux sessions need you" || more[4] != "iroost" || more[6] != "mac/c (opus), mac/d (opus)" || more[8] != "iroost-more" {
		t.Fatalf("the rest: %q", more)
	}
	if f.calls[1].Argv[8] != "iroost/mac/a" || f.calls[2].Argv[8] != "iroost/mac/b" {
		t.Fatalf("the first two are shown one by one: %q %q", f.calls[1].Argv, f.calls[2].Argv)
	}
}

func TestSoundAndNotificationsCanEachBeTurnedOff(t *testing.T) {
	f := &fake{}
	use(t, f.host("darwin", []string{"terminal-notifier"}, glass))
	Alerts(env(t, "IROOST_NOTIFY", "0"), []string{rec("question", "p", "s", "x")})
	if len(f.calls) != 1 || f.calls[0].Argv[0] != "afplay" {
		t.Fatalf("IROOST_NOTIFY=0 keeps the tone only: %#v", f.calls)
	}
	f.calls = nil
	Alerts(env(t, "IROOST_SOUND", "0"), []string{rec("question", "p", "s", "x")})
	if len(f.calls) != 1 || f.calls[0].Argv[0] != "terminal-notifier" {
		t.Fatalf("IROOST_SOUND=0 keeps the notification only: %#v", f.calls)
	}
}

func TestTheBellRingsOnTheTerminal(t *testing.T) {
	f := &fake{}
	use(t, f.host("linux", nil, complete))
	Alerts(env(t), []string{rec("question", "p", "s", "x")})
	if f.bells != 1 || len(f.calls) != 0 {
		t.Fatalf("%d bells, %d programs; want one bell and, with no display, nothing else", f.bells, len(f.calls))
	}
}

func TestWithoutTerminalNotifierTheTextReachesOsascriptAsArgumentsOnly(t *testing.T) {
	f := &fake{}
	use(t, f.host("darwin", nil))
	One(env(t), `a "title"`, "sub", "body\" & do shell script \"x", "g")
	c := f.calls[0]
	if !reflect.DeepEqual(c.Argv, []string{"osascript", "-", `a "title"`, "sub", "body\" & do shell script \"x"}) || !c.Wait {
		t.Fatalf("argv %q", c.Argv)
	}
	if strings.Contains(c.Stdin, "body") || !strings.Contains(c.Stdin, "display notification (item 3 of argv) with title (item 1 of argv) subtitle (item 2 of argv)") {
		t.Fatalf("the script: %q", c.Stdin)
	}
}

func TestLinuxNotifiesOnlyWithADisplayAndEscapesMarkup(t *testing.T) {
	f := &fake{}
	use(t, f.host("linux", []string{"notify-send"}))
	One(env(t), "t", "s", "b", "g")
	if len(f.calls) != 0 {
		t.Fatalf("no display: %#v", f.calls)
	}
	e := env(t, "WAYLAND_DISPLAY", "wayland-0")
	One(e, "a<b", "x&y", "1>0", "g")
	png := filepath.Join(e.Paths.State, "notify-icon.png")
	want := []string{"notify-send", "-a", "iroost", "-i", png, "--", "a&lt;b", "x&amp;y — 1&gt;0"}
	if len(f.calls) != 1 || !reflect.DeepEqual(f.calls[0].Argv, want) || !f.calls[0].Wait {
		t.Fatalf("%#v, want %q", f.calls, want)
	}
	if b, _ := os.ReadFile(png); !bytes.Equal(b, picture) {
		t.Fatalf("the icon at %s is not the embedded one", png)
	}
	// A short file is written again.
	os.WriteFile(png, []byte("half"), 0o600)
	One(e, "t", "s", "b", "g")
	if b, _ := os.ReadFile(png); !bytes.Equal(b, picture) {
		t.Fatal("a short icon stayed")
	}
	// A state folder that cannot be written: no icon.
	f.calls = nil
	blocked := env(t, "DISPLAY", ":0")
	os.WriteFile(blocked.Paths.State, nil, 0o600)
	One(blocked, "t", "s", "b", "g")
	if got := f.calls[0].Argv; !reflect.DeepEqual(got, []string{"notify-send", "-a", "iroost", "--", "t", "s — b"}) {
		t.Fatalf("no state folder: %q", got)
	}
	f.calls = nil
	One(env(t, "DISPLAY", ":0"), "t", "", "b", "g")
	if got := f.calls[0].Argv; got[len(got)-1] != "b" {
		t.Fatalf("no subtitle: %q", got)
	}
	f.calls = nil
	use(t, f.host("linux", nil))
	One(env(t, "DISPLAY", ":0"), "t", "s", "b", "g")
	if len(f.calls) != 0 {
		t.Fatalf("no notify-send: %#v", f.calls)
	}
}

func TestTheVerbs(t *testing.T) {
	f := &fake{}
	use(t, f.host("darwin", []string{"terminal-notifier"}))
	v := Verbs(nil)
	if code := v["_notify"](env(t), []string{rec("done", "p", "s", "m", "r", "b", "t")}); code != 0 || len(f.calls) != 1 {
		t.Fatalf("_notify: code %d, calls %#v", code, f.calls)
	}
	f.calls = nil
	if code := v["notify"](env(t), nil); code != 0 || len(f.calls) != 1 {
		t.Fatalf("notify: code %d, calls %#v", code, f.calls)
	}
	a := f.calls[0].Argv
	if a[2] != "tmux: iroost (opus) — needs input" || a[4] != "profile: macbook · iroost (main)" ||
		a[6] != "Do you want to proceed with applying the sidebar menu and notification changes?" {
		t.Fatalf("the sample: %q", a)
	}
}

func lines(rs []check.Result) []string {
	var out []string
	for _, r := range rs {
		mark := map[check.Status]string{check.OK: "✓", check.Info: "·", check.Missing: "?", check.Problem: "✗"}[r.Status]
		s := mark + " " + r.Text
		if r.Hint != "" {
			s += " → " + r.Hint
		}
		out = append(out, s)
	}
	return out
}

func TestTheDoctorsAlertLines(t *testing.T) {
	f := &fake{}
	test := "· iroost notify sends a test"
	for _, c := range []struct {
		name string
		h    Host
		e    *cli.Env
		want []string
	}{
		{"a mac with terminal-notifier", f.host("darwin", []string{"terminal-notifier"}, glass), env(t),
			[]string{"✓ tone: afplay",
				"· notifications: terminal-notifier (a click does nothing) → iroost doctor --fix makes a click open the session", test}},
		{"a mac without terminal-notifier", f.host("darwin", nil, glass), env(t),
			[]string{"✓ tone: afplay",
				"· notifications: osascript (a click opens Script Editor) → iroost doctor --fix makes a click open the session", test}},
		{"both off", f.host("darwin", nil, glass), env(t, "IROOST_SOUND", "0", "IROOST_NOTIFY", "0"),
			[]string{"· tone off (IROOST_SOUND=0)", "· notifications off (IROOST_NOTIFY=0)", test}},
		{"a sound file that is not there", f.host("darwin", nil), env(t, "IROOST_SOUND", "/x.aiff", "IROOST_NOTIFY", "0"),
			[]string{"· notifications off (IROOST_NOTIFY=0)", "· tone: cannot read /x.aiff", test}},
		{"no default sound", f.host("darwin", nil), env(t, "IROOST_NOTIFY", "0"),
			[]string{"· notifications off (IROOST_NOTIFY=0)", "· no tone: the default sound is missing", test}},
		{"linux, the bell, no notifier", f.host("linux", nil), env(t),
			[]string{"· tone: terminal bell (no default sound for paplay, no canberra-gtk-play)",
				"· no notify-send → install libnotify (libnotify-bin on Debian/Ubuntu)", test}},
		{"linux, nothing plays the file, no display", f.host("linux", []string{"notify-send"}, "/s.oga"), env(t, "IROOST_SOUND", "/s.oga"),
			[]string{"· no tone: no paplay or canberra-gtk-play for /s.oga",
				"· notify-send, but no $DISPLAY or $WAYLAND_DISPLAY here: no notifications", test}},
		{"linux with everything", f.host("linux", []string{"notify-send", "paplay"}, complete), env(t, "DISPLAY", ":0"),
			[]string{"✓ tone: paplay", "✓ notifications: notify-send", test}},
	} {
		use(t, c.h)
		if got := lines(Checks(c.e)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n  %s\nwant:\n  %s", c.name, strings.Join(got, "\n  "), strings.Join(c.want, "\n  "))
		}
	}
}

func TestTheDoctorSaysWhenTheSetupTurnedTheToneOff(t *testing.T) {
	f := &fake{}
	use(t, f.host("darwin", []string{"terminal-notifier"}, glass))
	e := env(t)
	os.WriteFile(filepath.Join(e.Paths.Config, "settings.conf"), []byte("sound=0\n"), 0o600)
	if got := lines(Checks(e)); got[0] != "· tone off (sound=0 in settings.conf: iroost setup turns it on)" {
		t.Fatalf("%q", got)
	}
}

func TestTheRealComputerRunsAProgramReadsAFileAndRingsABell(t *testing.T) {
	dir := t.TempDir()
	got := filepath.Join(dir, "got")
	run(true, "typed", "sh", "-c", `cat >"$0"`, got)
	if b, _ := os.ReadFile(got); string(b) != "typed" {
		t.Fatalf("a program waited for got %q on its input", b)
	}
	// Not waited for: this returns while it still runs, and it goes on.
	began, later := time.Now(), filepath.Join(dir, "later")
	run(false, "", "sh", "-c", `sleep 0.3; : >"$0"`, later)
	if time.Since(began) > 250*time.Millisecond || readable(later) {
		t.Fatal("the tone was waited for")
	}
	for i := 0; i < 100 && !readable(later); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !readable(later) || readable(filepath.Join(dir, "nothing")) {
		t.Fatal("readable says what is there")
	}
	run(true, "", "no-such-program-anywhere") // nothing to run: nothing happens
	tty := filepath.Join(dir, "tty")
	os.WriteFile(tty, nil, 0o600)
	bell(tty)
	bell(filepath.Join(dir, "no", "terminal")) // no terminal: no bell, no failure
	if b, _ := os.ReadFile(tty); string(b) != "\a" {
		t.Fatalf("the bell wrote %q", b)
	}
}
