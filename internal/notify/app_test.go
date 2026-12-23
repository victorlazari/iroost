package notify

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
)

// made puts an app's applet under e's config, and returns a Mac that can read it.
func made(t *testing.T, f *fake, e *cli.Env, have ...string) Host {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(appletPath(e)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appletPath(e), []byte("applet"), 0o700); err != nil {
		t.Fatal(err)
	}
	return f.host("darwin", have, appletPath(e))
}

func mark(t *testing.T, e *cli.Env, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(appDir(e), name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func posted(t *testing.T, e *cli.Env, c call) request {
	t.Helper()
	if !reflect.DeepEqual(c.Argv, []string{appletPath(e), "post"}) || !c.Wait {
		t.Fatalf("not a post through the app: %v %q", c.Wait, c.Argv)
	}
	var r request
	if err := json.Unmarshal([]byte(c.Stdin), &r); err != nil {
		t.Fatalf("%v in %s", err, c.Stdin)
	}
	return r
}

func TestBuildMakesTheAppInOrderAndSealsItLast(t *testing.T) {
	f := &fake{}
	e := env(t)
	h := f.host("darwin", nil)
	record := h.Do
	sealedIcon, sealedPlutils := false, 0
	h.Do = func(stdin string, argv ...string) error {
		if argv[0] == "codesign" {
			b, _ := os.ReadFile(filepath.Join(argv[len(argv)-1], "Contents", "Resources", "iroost.icns"))
			sealedIcon = bytes.Equal(b, icon)
			for _, c := range f.calls {
				if c.Argv[0] == "plutil" {
					sealedPlutils++
				}
			}
		}
		return record(stdin, argv...)
	}
	use(t, h)
	if err := os.MkdirAll(appDir(e), 0o700); err != nil {
		t.Fatal(err)
	}
	mark(t, e, "clicked", "")
	if err := build(e); err != nil {
		t.Fatal(err)
	}
	var programs []string
	for _, c := range f.calls {
		programs = append(programs, c.Argv[0])
	}
	want := []string{"osacompile", "plutil", "plutil", "plutil", "plutil", "plutil", "codesign"}
	if !reflect.DeepEqual(programs, want) {
		t.Fatalf("ran %v, want %v", programs, want)
	}
	app := filepath.Join(appDir(e), "new", "iroost.app")
	if got := f.calls[0]; got.Stdin != appletSource || !reflect.DeepEqual(got.Argv, []string{"osacompile", "-s", "-o", app}) {
		t.Fatalf("osacompile: %q", got.Argv)
	}
	plist := filepath.Join(app, "Contents", "Info.plist")
	if got := f.calls[1].Argv; !reflect.DeepEqual(got, []string{"plutil", "-replace", "CFBundleIdentifier", "-string", bundleID, plist}) {
		t.Fatalf("the identifier: %q", got)
	}
	if got := f.calls[5].Argv; !reflect.DeepEqual(got, []string{"plutil", "-remove", "CFBundleIconName", plist}) {
		t.Fatalf("the icon name: %q", got)
	}
	if !sealedIcon || sealedPlutils != 5 {
		t.Fatalf("sealed with the icon in place %v, after %d plist changes", sealedIcon, sealedPlutils)
	}
	if b, _ := os.ReadFile(filepath.Join(appPath(e), "Contents", "Resources", "iroost.icns")); !bytes.Equal(b, icon) {
		t.Fatal("the app in place has not the embedded icon")
	}
	if b, _ := os.ReadFile(filepath.Join(appDir(e), "built")); string(b) != stamp() {
		t.Fatalf("built holds %q", b)
	}
	if there(filepath.Join(appDir(e), "new")) || !there(clickedMark(e)) {
		t.Fatal("the work folder goes and the clicked mark stays")
	}
}

func TestAFailedStepLeavesTheOldAppInPlace(t *testing.T) {
	for _, failing := range []string{"osacompile", "plutil", "codesign"} {
		f := &fake{}
		e := env(t)
		h := made(t, f, e)
		h.Do = func(_ string, argv ...string) error {
			if argv[0] == failing {
				return errors.New(failing + " said no")
			}
			return nil
		}
		use(t, h)
		if err := build(e); err == nil || !strings.Contains(err.Error(), "said no") {
			t.Errorf("%s: %v", failing, err)
		}
		if b, _ := os.ReadFile(appletPath(e)); string(b) != "applet" || there(filepath.Join(appDir(e), "built")) {
			t.Errorf("%s: the old app was touched", failing)
		}
	}
}

func TestTheIconIsAnIcnsFileOfAModestSize(t *testing.T) {
	if len(icon) < 8 || string(icon[:4]) != "icns" {
		t.Fatal("not an icns file")
	}
	if n := binary.BigEndian.Uint32(icon[4:8]); int(n) != len(icon) || len(icon) >= 1_500_000 {
		t.Fatalf("length field %d, size %d", n, len(icon))
	}
}

func TestAlertsUseTheAppOnlyOnceAClickWasSeen(t *testing.T) {
	record := []string{rec("question", "mac", "api", "opus", "", "", "go?")}
	through := func(c call) string { return filepath.Base(c.Argv[0]) }
	f := &fake{}
	e := env(t)
	use(t, f.host("darwin", nil))
	post(e, note{title: "t"}, true)
	Alerts(e, record)
	if len(f.calls) != 2 || through(f.calls[0]) != "osascript" || through(f.calls[1]) != "osascript" {
		t.Fatalf("no app: %#v", f.calls)
	}
	f.calls = nil
	use(t, made(t, f, e))
	Alerts(e, record)
	post(e, note{title: "t"}, true)
	if len(f.calls) != 2 || through(f.calls[0]) != "osascript" || through(f.calls[1]) != "applet" {
		t.Fatalf("made, not clicked: %#v", f.calls)
	}
	f.calls = nil
	mark(t, e, "clicked", "")
	Alerts(e, record)
	if len(f.calls) != 1 {
		t.Fatalf("clicked: %#v", f.calls)
	}
	r := posted(t, e, f.calls[0])
	want := request{Title: "tmux: api (opus) — needs input", Subtitle: "profile: mac", Body: "go?", ID: "iroost/mac/api",
		Click: &click{Argv: []string{"/opt/bin/iroost", "_clicked", "mac", "api"},
			Env: map[string]string{"IROOST_CONFIG": e.Paths.Config, "XDG_CACHE_HOME": filepath.Dir(e.Paths.State)}}}
	if !reflect.DeepEqual(r, want) {
		t.Fatalf("%#v\nwant\n%#v", r, want)
	}
}

func TestAClickCarriesTheTmuxSocketWhenThereIsOne(t *testing.T) {
	e := env(t, "IROOST_TMUX_SOCKET", "other")
	in, err := payload(e, note{click: []string{}})
	if err != nil || !strings.Contains(in, `"IROOST_TMUX_SOCKET":"other"`) {
		t.Fatalf("%v: %s", err, in)
	}
}

func ready(t *testing.T, f *fake) *cli.Env {
	t.Helper()
	e := env(t)
	use(t, made(t, f, e))
	mark(t, e, "clicked", "")
	mark(t, e, "built", stamp())
	return e
}

func TestHostileTextReachesTheAppAsJSONOnly(t *testing.T) {
	f := &fake{}
	e := ready(t, f)
	title, sub, body := `"; do shell script "x`, "a\\b\n$(id)", "-rf `ls` ação"
	post(e, note{title: title, subtitle: sub, body: body, group: "g", click: []string{sub, body}}, false)
	r := posted(t, e, f.calls[0])
	if r.Title != title || r.Subtitle != sub || r.Body != body || r.Click.Argv[2] != sub || r.Click.Argv[3] != body {
		t.Fatalf("%#v", r)
	}
}

func TestAProfileAndASessionNeverShareAnID(t *testing.T) {
	f := &fake{}
	e := ready(t, f)
	Alerts(e, []string{rec("question", "mac", "mini-api", "", "", "", "x"), rec("question", "mac-mini", "api", "", "", "", "x")})
	a, b := posted(t, e, f.calls[0]).ID, posted(t, e, f.calls[1]).ID
	if a == b {
		t.Fatalf("both are %s: one alert would take the other's place", a)
	}
	for _, fixed := range []string{"iroost-more", "iroost-test", "iroost-closed"} {
		if strings.Contains(fixed, "/") || !strings.Contains(a, "/") {
			t.Fatalf("%s could be a session's id, as %s is", fixed, a)
		}
	}
}

func TestAnAppThatFailsLeavesTheAlertToTheOldRoute(t *testing.T) {
	for _, c := range []struct {
		have []string
		want string
	}{{nil, "osascript"}, {[]string{"terminal-notifier"}, "terminal-notifier"}} {
		f := &fake{}
		e := ready(t, f)
		h := made(t, f, e, c.have...)
		h.Do = func(string, ...string) error { return errors.New("exit status 1") }
		use(t, h)
		Alerts(e, []string{rec("question", "mac", "api", "", "", "", "go?")})
		if len(f.calls) != 1 || f.calls[0].Argv[0] != c.want {
			t.Errorf("want %s: %#v", c.want, f.calls)
		}
	}
}

func TestTheDoctorNoticesABrokenApp(t *testing.T) {
	want := "· notifications: iroost.app is damaged → iroost doctor --fix makes it again"
	for name, breaks := range map[string]func(*cli.Env, *Host){
		"not executable": func(e *cli.Env, _ *Host) { os.Chmod(appletPath(e), 0o600) },
		"no applet":      func(e *cli.Env, _ *Host) { os.Remove(appletPath(e)) },
		"a broken seal": func(e *cli.Env, h *Host) {
			h.Do = func(_ string, argv ...string) error {
				if reflect.DeepEqual(argv, []string{"codesign", "--verify", "--strict", appPath(e)}) {
					return errors.New("a sealed resource is missing or invalid")
				}
				return nil
			}
		},
	} {
		f := &fake{}
		e := env(t)
		h := made(t, f, e)
		mark(t, e, "clicked", "")
		mark(t, e, "built", stamp())
		breaks(e, &h)
		use(t, h)
		got := notifierLine(e, h, false)
		if line := lines([]check.Result{got})[0]; line != want || got.Fix == nil || got.Fix.What != "rebuild the notification app" {
			t.Errorf("%s: %s", name, line)
		}
		// Posting never pays for the check.
		f.calls = nil
		Alerts(e, []string{rec("question", "mac", "api", "", "", "", "go?")})
		for _, c := range f.calls {
			if c.Argv[0] == "codesign" {
				t.Errorf("%s: an alert ran codesign", name)
			}
		}
	}
}

func TestAFixWhoseTestCannotBePostedFails(t *testing.T) {
	f := &fake{}
	e := env(t)
	h := f.host("darwin", nil, appletPath(e))
	h.Do = func(_ string, argv ...string) error {
		if argv[0] == appletPath(e) {
			return errors.New("applet: killed")
		}
		return nil
	}
	use(t, h)
	var out bytes.Buffer
	err := fix(e, "make it").Do(context.Background(), &out)
	if err == nil || !strings.Contains(err.Error(), "applet: killed") || out.Len() != 0 || len(f.calls) != 0 {
		t.Fatalf("%v, printed %q, ran %#v", err, out.String(), f.calls)
	}
}

func TestAnOverLongNameKeepsAClickThatBringsThePanelForward(t *testing.T) {
	f := &fake{}
	e := ready(t, f)
	long := strings.Repeat("s", 900)
	Alerts(e, []string{rec("question", "mac", long, "", "", "", "go?")})
	r := posted(t, e, f.calls[0])
	if r.Click == nil || !reflect.DeepEqual(r.Click.Argv, []string{"/opt/bin/iroost", "_clicked"}) || r.Body != "go?" ||
		r.ID != "iroost/mac/"+long {
		t.Fatalf("%#v", r)
	}
	// Even a bare click too big to carry never costs the notification.
	e.Self = "/" + long
	f.calls = nil
	Alerts(e, []string{rec("question", "mac", "api", "", "", "", "go?")})
	if r := posted(t, e, f.calls[0]); r.Click != nil || r.Body != "go?" {
		t.Fatalf("%#v", r)
	}
}

func TestTheRestOfManyAlertsOnlyBringsThePanelForwardAndOneHasNoClick(t *testing.T) {
	f := &fake{}
	e := ready(t, f)
	var recs []string
	for _, s := range []string{"a", "b", "c", "d"} {
		recs = append(recs, rec("question", "mac", s, "", "", "", "x"))
	}
	Alerts(e, recs)
	more := posted(t, e, f.calls[len(f.calls)-1])
	if more.ID != "iroost-more" || !reflect.DeepEqual(more.Click.Argv, []string{"/opt/bin/iroost", "_clicked"}) {
		t.Fatalf("%#v", more)
	}
	f.calls = nil
	One(e, "t", "s", "b", "g")
	if posted(t, e, f.calls[0]); strings.Contains(f.calls[0].Stdin, `"click"`) {
		t.Fatalf("One: %s", f.calls[0].Stdin)
	}
}

func TestAClickIsRecordedAndAsksThePanelForTheSession(t *testing.T) {
	var asked [][]string
	answer := func(code int) cli.Verb {
		return func(_ *cli.Env, args []string) int { asked = append(asked, args); return code }
	}
	f := &fake{}
	e := env(t)
	use(t, f.host("darwin", nil))
	Verbs(answer(0))["_clicked"](e, []string{"mac", "api"})
	if there(clickedMark(e)) || len(f.calls) != 0 {
		t.Fatalf("no app: no mark and nothing posted: %#v", f.calls)
	}
	if !reflect.DeepEqual(asked, [][]string{{"mac", "api"}}) {
		t.Fatalf("goTo got %q", asked)
	}

	use(t, made(t, f, e))
	asked = nil
	if code := clicked(e, answer(0), []string{"--test", "s"}); code != 0 || !there(clickedMark(e)) || len(f.calls) != 0 {
		t.Fatalf("code %d, calls %#v", code, f.calls)
	}
	if !reflect.DeepEqual(asked, [][]string{{"--test", "s"}}) {
		t.Fatalf("a profile named --test is a profile: %q", asked)
	}

	asked = nil
	clicked(e, answer(0), []string{"--test"})
	if r := posted(t, e, f.calls[0]); len(asked) != 0 || r.Title != "Clickable notifications are on" || r.Click != nil {
		t.Fatalf("asked %q, posted %#v", asked, r)
	}

	for _, c := range []struct {
		args []string
		body string
	}{{[]string{"mac", "api"}, "Run iroost open to see api (mac)"}, {nil, "Run iroost open"}} {
		f.calls = nil
		if code := clicked(e, answer(noPanel), c.args); code != noPanel || len(f.calls) != 1 {
			t.Fatalf("code %d, calls %#v", code, f.calls)
		}
		if r := posted(t, e, f.calls[0]); r.Title != "iroost is not open" || r.Body != c.body || r.ID != "iroost-closed" {
			t.Fatalf("%#v", r)
		}
	}
}

func TestNotifySendsItsSampleThroughTheAppBeforeAnyClick(t *testing.T) {
	f := &fake{}
	e := env(t)
	use(t, made(t, f, e))
	Verbs(nil)["notify"](e, nil)
	if r := posted(t, e, f.calls[0]); !reflect.DeepEqual(r.Click.Argv, []string{"/opt/bin/iroost", "_clicked", "--test"}) {
		t.Fatalf("%#v", r)
	}
}

func TestTheDoctorsLinesAboutTheApp(t *testing.T) {
	for _, c := range []struct {
		name           string
		have           []string
		app            bool
		clicked, built string // the files' text; "-": no file
		line, fix      string
	}{
		{"no app", nil, false, "-", "-",
			"· notifications: osascript (a click opens Script Editor) → iroost doctor --fix makes a click open the session",
			"make a click on a notification open its session"},
		{"no app, terminal-notifier", []string{"terminal-notifier"}, false, "-", "-",
			"· notifications: terminal-notifier (a click does nothing) → iroost doctor --fix makes a click open the session",
			"make a click on a notification open its session"},
		{"not clicked", nil, true, "-", stamp(),
			"· notifications: iroost.app is made, not clicked yet → iroost notify sends a test: allow it when macOS asks, then click it", ""},
		{"another iroost's, never clicked", nil, true, "-", "old",
			"· notifications: iroost.app is from another iroost → iroost doctor --fix updates it", "update the notification app"},
		{"another iroost's", nil, true, "", "old",
			"· notifications: iroost.app is from another iroost → iroost doctor --fix updates it", "update the notification app"},
		{"ready", nil, true, "", stamp(), "✓ notifications: iroost.app (a click opens the session)", ""},
	} {
		f := &fake{}
		e := env(t)
		h := f.host("darwin", c.have)
		if c.app {
			h = made(t, f, e, c.have...)
		}
		for name, text := range map[string]string{"clicked": c.clicked, "built": c.built} {
			if text != "-" {
				mark(t, e, name, text)
			}
		}
		use(t, h)
		got := notifierLine(e, h, false)
		if line := lines([]check.Result{got})[0]; line != c.line {
			t.Errorf("%s: %s\nwant %s", c.name, line, c.line)
		}
		what := ""
		if got.Fix != nil {
			what = got.Fix.What
			if got.Fix.Changes {
				t.Errorf("%s: the fix changes no file of the person's", c.name)
			}
		}
		if what != c.fix {
			t.Errorf("%s: fix %q, want %q", c.name, what, c.fix)
		}
	}
}

func TestTheFixShowsEveryProgramItRuns(t *testing.T) {
	f := &fake{}
	e := env(t)
	// The applet is there to be read once build has run.
	h := f.host("darwin", nil, appletPath(e))
	use(t, h)
	x := fix(e, "make it")
	if len(f.calls) != 0 {
		t.Fatalf("nothing runs before the yes: %#v", f.calls)
	}
	var out bytes.Buffer
	if err := x.Do(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	shown := strings.Join(x.Shows, "\n")
	for _, want := range []string{filepath.Join(appDir(e), "new"), "iroost.icns", "Assets.car", "applet.icns",
		"replace " + appPath(e), filepath.Join(appDir(e), "built")} {
		if !strings.Contains(shown, want) {
			t.Errorf("the fix does not say it touches %s:\n%s", want, shown)
		}
	}
	for _, c := range f.calls {
		word := filepath.Base(c.Argv[0])
		if word == "applet" {
			word = "test notification"
		}
		if !strings.Contains(shown, word) {
			t.Errorf("%s runs and is not shown:\n%s", c.Argv[0], shown)
		}
	}
	last := f.calls[len(f.calls)-1]
	if r := posted(t, e, last); r.Title != "iroost: click me" || r.Click.Argv[2] != "--test" {
		t.Fatalf("%#v", r)
	}
	if got := f.calls[len(f.calls)-2].Argv; !reflect.DeepEqual(got, []string{lsregister, "-f", appPath(e)}) {
		t.Fatalf("lsregister: %q", got)
	}
	for _, want := range []string{"Allow", `"iroost: click me"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the words after the fix lack %s:\n%s", want, out.String())
		}
	}
}

func TestDoSaysWhatTheProgramSaid(t *testing.T) {
	if err := do("typed", "sh", "-c", "cat; echo ' broke' >&2; exit 1"); err == nil || err.Error() != "sh: typed broke" {
		t.Fatalf("%v", err)
	}
	if err := do("", "sh", "-c", "exit 3"); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("%v", err)
	}
	if err := do("", "true"); err != nil {
		t.Fatal(err)
	}
}

// The real tools on a Mac. The app is never started and lsregister is never called.
func TestARealBuildIsSealedWithItsIcon(t *testing.T) {
	if runtime.GOOS != "darwin" || !cli.OnPath("osacompile") {
		t.Skip("needs macOS's osacompile")
	}
	old := bundleID
	bundleID = "io.github.victorlazari.iroost.test"
	t.Cleanup(func() { bundleID = old })
	use(t, Host{GOOS: "darwin", Has: cli.OnPath, Readable: readable, Do: do,
		Run: func(bool, string, ...string) { t.Error("a build posts nothing") }})
	e := env(t)
	if err := build(e); err != nil {
		t.Fatal(err)
	}
	app := appPath(e)
	if b, _ := os.ReadFile(filepath.Join(app, "Contents", "Resources", "iroost.icns")); !bytes.Equal(b, icon) {
		t.Fatal("the icon in the bundle is not the embedded one")
	}
	for key, want := range map[string]string{"CFBundleIconFile": "iroost", "LSUIElement": "true",
		"CFBundleIdentifier": bundleID, "CFBundleName": "iroost"} {
		out, err := exec.Command("plutil", "-extract", key, "raw", filepath.Join(app, "Contents", "Info.plist")).Output()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("%s: %q (%v), want %q", key, got, err, want)
		}
	}
	if out, err := exec.Command("codesign", "--verify", "--strict", app).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !readable(appletPath(e)) {
		t.Fatal("no applet")
	}
}
