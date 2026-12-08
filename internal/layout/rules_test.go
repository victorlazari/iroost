package layout

import (
	"os"
	"strings"
	"testing"
)

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func all(...string) bool  { return true }
func none(...string) bool { return false }

func TestThePanelIs56ColumnsAndNarrowIs30More(t *testing.T) {
	s := settings(env("IROOST_POKEMON", "off"), "", all)
	if s.panelW != 56 || s.narrow != 86 {
		t.Fatalf("%+v", s)
	}
}

func TestThePanelIsWiderWhenSpritesCanBeDrawn(t *testing.T) {
	cases := []struct {
		name  string
		env   func(string) string
		saved string
		has   func(...string) bool
		want  int
	}{
		{"ghostty, sprites by default", env("TERM_PROGRAM", "ghostty"), "", all, 66},
		{"kitty", env("KITTY_WINDOW_ID", "3"), "", all, 66},
		{"ghostty by its resources", env("GHOSTTY_RESOURCES_DIR", "/x"), "", all, 66},
		{"ghostty inside tmux draws none", env("TERM_PROGRAM", "ghostty", "TMUX", "/s,1,1"), "", all, 56},
		{"half blocks anywhere", env("IROOST_POKEMON_IMAGES", "halfblocks", "TMUX", "/s"), "", all, 66},
		{"forced on", env("IROOST_POKEMON_IMAGES", "1"), "", all, 66},
		{"forced off still half blocks", env("IROOST_POKEMON_IMAGES", "0"), "", all, 66},
		{"another terminal", env("TERM_PROGRAM", "Apple_Terminal"), "", all, 56},
		{"text tags saved in the menu", env("TERM_PROGRAM", "ghostty"), "text\n", all, 56},
		{"the shell wins over the menu", env("TERM_PROGRAM", "ghostty", "IROOST_POKEMON", "sprite"), "off", all, 66},
		{"nothing to cut with", env("TERM_PROGRAM", "ghostty"), "", none, 56},
		{"a width asked for", env("TERM_PROGRAM", "ghostty", "IROOST_PANEL_WIDTH", "40"), "", all, 40},
		{"a width that is no number", env("IROOST_PANEL_WIDTH", "wide", "IROOST_POKEMON", "off"), "", all, 56},
	}
	for _, c := range cases {
		if got := settings(c.env, c.saved, c.has).panelW; got != c.want {
			t.Errorf("%s: %d columns, want %d", c.name, got, c.want)
		}
	}
}

func TestNarrowFollowsThePanelUnlessSetAndZeroIsNever(t *testing.T) {
	for _, c := range []struct {
		narrow string
		want   int
	}{{"", 70}, {"0", 0}, {"120", 120}, {"soon", 70}, {"-3", 70}} {
		if got := settings(env("IROOST_PANEL_WIDTH", "40", "IROOST_NARROW", c.narrow), "", none).narrow; got != c.want {
			t.Errorf("IROOST_NARROW=%q: %d, want %d", c.narrow, got, c.want)
		}
	}
}

func TestGhosttyIsToldThroughATellBlock(t *testing.T) {
	if got := tell("focus x"); got != "tell application \"Ghostty\"\nfocus x\nend tell\n" {
		t.Fatalf("%q", got)
	}
}

func TestANewGhosttySurfaceGetsTheVariablesABareShellLacks(t *testing.T) {
	if got := genv(env()); got != "" {
		t.Fatalf("nothing set: %q", got)
	}
	got := genv(env("GH_TOKEN", `a"b\c`, "IROOST_PRS", "0", "HOME", "/h", "IROOST_SPOTIFY", "off", "IROOST_COLORS", "nord"))
	want := `set environment variables of cfg to {"GH_TOKEN=a\"b\\c", "IROOST_PRS=0", "IROOST_SPOTIFY=off", "IROOST_COLORS=nord"}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestTheGhosttySplitsNameTheirCommandAndSide(t *testing.T) {
	got := split("T1", "left", `/a "b"/iroost _panel 7`, env("GH_HOST", "x"))
	for _, want := range []string{"set cfg to new surface configuration", `set command of cfg to "/a \"b\"/iroost _panel 7"`,
		`set environment variables of cfg to {"GH_HOST=x"}`, `set p to split (terminal id "T1") direction left with configuration cfg`, "return id of p"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if tab := newTab("/x/iroost _attach mac/s", env()); !strings.Contains(tab, "new tab in front window with configuration cfg") ||
		!strings.Contains(tab, `set command of cfg to "/x/iroost _attach mac/s"`) {
		t.Errorf("tab:\n%s", tab)
	}
}

func TestTheBrowserTitlesAreTheOnesTheClientParses(t *testing.T) {
	if got := narrowTitle("42"); got != "iroost|#{?#{==:#{pane_id},#{@iroost_me}},list,view|#{@iroost_view}}|id=42" {
		t.Fatalf("narrow: %s", got)
	}
	if got := wideTitle("42"); got != "iroost|wide|#{@iroost_view}|id=42" {
		t.Fatalf("wide: %s", got)
	}
}

func TestOnlyThisInstallsPanelsViewersAndQuitsAreOurs(t *testing.T) {
	self := "/opt/my app/iroost"
	cases := []struct {
		cmd  string
		verb string
		id   string
		ok   bool
	}{
		{"/opt/my app/iroost _panel 123", "_panel", "123", true},
		{"/opt/my app/iroost _viewer 9", "_viewer", "9", true},
		{"/opt/my app/iroost _quit 9", "_quit", "9", true},
		{"sh -c /opt/my app/iroost _panel 5", "_panel", "5", true},
		{"/opt/my app/iroost _panel 123 extra", "_panel", "123", true},
		{"/elsewhere/opt/my app/iroost _panel 123", "", "", false},
		{"/other/iroost _panel 123", "", "", false},
		{"/opt/my app/iroost _panel x", "", "", false},
		{"/opt/my app/iroost close", "", "", false},
		{"/opt/my app/iroost _fit 3", "", "", false},
		{"vim /opt/my app/iroost.go _panel 3", "", "", false},
	}
	for _, c := range cases {
		verb, id, ok := ours(c.cmd, self)
		if verb != c.verb || id != c.id || ok != c.ok {
			t.Errorf("%q: %q %q %v", c.cmd, verb, id, ok)
		}
	}
	if !endsOurs("/opt/my app/iroost _panel 123", self) || endsOurs("/opt/my app/iroost _panel 123 extra", self) {
		t.Error("an orphan is told by its whole command line")
	}
}

func TestPsLinesAreAPidItsParentAndTheCommandLine(t *testing.T) {
	got := parsePs("    1     0 /sbin/launchd\n  812   1 /x/iroost _panel 77\nbad line\n\n 9 8\n")
	if len(got) != 3 || got[1] != (proc{812, 1, "/x/iroost _panel 77"}) || got[2] != (proc{9, 8, ""}) {
		t.Fatalf("%+v", got)
	}
}

func TestAWordForTheShell(t *testing.T) {
	for in, want := range map[string]string{"/a/b-c_1.x": "/a/b-c_1.x", "/a b": `'/a b'`, "it's": `'it'\''s'`, "": "''"} {
		if got := sh(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

func TestTheFirstSessionLeftSkipsHeadingsSectionsAndTheEnded(t *testing.T) {
	cache := "\x00mac/\t\x00mac/a\t\x00+prs/x\t\x00mac/b\ttext\x00srv/c\t\x00"
	if got := firstKey(cache, nil); got != "mac/a" {
		t.Fatalf("first: %q", got)
	}
	if got := firstKey(cache, []string{"mac/a", "mac/b"}); got != "srv/c" {
		t.Fatalf("after two ended: %q", got)
	}
	if got := firstKey(cache, []string{"mac/a", "mac/b", "srv/c"}); got != "" {
		t.Fatalf("none left: %q", got)
	}
	if got := firstKey("", nil); got != "" {
		t.Fatalf("no list: %q", got)
	}
}

func TestASessionsStateComesFromItsMachinesLastRows(t *testing.T) {
	raw := "one\x1fwork\x1fx\ntwo\x1fwait\x1fy\nlone\n"
	for name, want := range map[string]string{"one": "work", "two": "wait", "three": "", "lone": ""} {
		if got := stateOf(raw, name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestSweepTakesOnlyAPanelsOwnOldFiles(t *testing.T) {
	for name, want := range map[string]string{"123.cache": "123", "7.target.on": "7", "pokemon": "", "remote": "", "seen.lock": "",
		"raw-mac": "", "keylock": "", "12a.x": "", ".x": "", "44": ""} {
		if got := panelFile(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestTheTerminalsSizeIsTheFirstStreamThatIsOne(t *testing.T) {
	asked := 0
	sizeOf := func(fd uintptr) (int, int, error) {
		asked++
		switch fd {
		case os.Stdin.Fd():
			return 120, 40, nil
		case os.Stderr.Fd():
			return 80, 0, nil // a terminal that does not say its height
		}
		return 0, 24, os.ErrInvalid
	}
	if w, h := terminalSize(sizeOf, os.Stdout, os.Stdin, os.Stderr); w != 120 || h != 40 || asked != 2 {
		t.Fatalf("%dx%d after %d asks", w, h, asked)
	}
	if w, h := terminalSize(sizeOf, os.Stdout, os.Stderr); w != 0 || h != 0 {
		t.Fatalf("no terminal: %dx%d", w, h)
	}
}

func TestACountIsDigitsElseZero(t *testing.T) {
	for in, want := range map[string]int{"56": 56, "": 0, "x": 0, "-4": 0, "12a": 0} {
		if got := number(in); got != want {
			t.Errorf("%q: %d", in, got)
		}
	}
}

func TestAProcessRunsOrDoesNot(t *testing.T) {
	if !running(os.Getpid()) || !running(1) || running(0) || running(-1) {
		t.Fatal("this test and process 1 run; process 0 and -1 are nobody's")
	}
}
