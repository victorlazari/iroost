package panelcmd

import (
	"bytes"
	"errors"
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

func TestSettingsDefaults(t *testing.T) {
	s, err := settings([]string{"--id", "7"}, env("HOME", "/h", "IROOST_SELF", "/x/bin/iroost"))
	if err != nil {
		t.Fatal(err)
	}
	o := s.options
	if o.ID != "7" || !o.Motion || !o.PRs || o.MenuLeft || o.WheelLines != 1 {
		t.Fatalf("options = %+v", o)
	}
	if s.self != "/x/bin/iroost" || s.home != "/h" || s.paths.State != "/h/.cache/iroost" {
		t.Fatalf("settings = %+v", s)
	}
}

func TestSettingsFollowTheZshToolsVariables(t *testing.T) {
	s, err := settings([]string{"--id", "7"}, env("HOME", "/h", "IROOST_SELF", "/x/iroost",
		"IROOST_MOTION", "off", "IROOST_PRS", "0", "IROOST_MENU_BUTTON", "left", "IROOST_WHEEL_LINES", "3"))
	if err != nil {
		t.Fatal(err)
	}
	o := s.options
	if o.Motion || o.PRs || !o.MenuLeft || o.WheelLines != 3 {
		t.Fatalf("options = %+v", o)
	}
}

func TestThePointerIsTrackedOnlyWhenAskedFor(t *testing.T) {
	for v, want := range map[string]bool{"": false, "off": false, "on": true} {
		s, err := settings([]string{"--id", "7"}, env("HOME", "/h", "IROOST_SELF", "/x/iroost", "IROOST_POINTER", v))
		if err != nil || s.options.Pointer != want {
			t.Errorf("IROOST_POINTER=%q: %v, %+v", v, err, s.options)
		}
	}
}

func TestSettingsIgnoreABadWheelValue(t *testing.T) {
	for _, v := range []string{"0", "-2", "many"} {
		s, err := settings([]string{"--id", "7"}, env("HOME", "/h", "IROOST_SELF", "/x/iroost", "IROOST_WHEEL_LINES", v))
		if err != nil || s.options.WheelLines != 1 {
			t.Fatalf("%q: lines = %d, err %v", v, s.options.WheelLines, err)
		}
	}
}

func TestSettingsNeedAnIDAndTheZshTool(t *testing.T) {
	cases := map[string]struct {
		args []string
		env  func(string) string
		want string
	}{
		"no id":      {nil, env("HOME", "/h", "IROOST_SELF", "/x/iroost"), "--id"},
		"path as id": {[]string{"--id", "../x"}, env("HOME", "/h", "IROOST_SELF", "/x/iroost"), "--id"},
		"no self":    {[]string{"--id", "7"}, env("HOME", "/h"), "IROOST_SELF"},
		"no home":    {[]string{"--id", "7"}, env("IROOST_SELF", "/x/iroost"), "HOME"},
		"bad flag":   {[]string{"--nope"}, env("HOME", "/h", "IROOST_SELF", "/x/iroost"), "nope"},
	}
	for name, c := range cases {
		if _, err := settings(c.args, c.env); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want one naming %s", name, err, c.want)
		}
	}
}

func TestRunStartsThePanelWithItsSettings(t *testing.T) {
	var got config
	var errs bytes.Buffer
	code := run([]string{"--id", "7"}, env("HOME", "/h", "IROOST_SELF", "/x/iroost"), &errs, func(c config) error { got = c; return nil })
	if code != 0 || errs.Len() != 0 || got.options.ID != "7" || got.self != "/x/iroost" {
		t.Fatalf("code %d, stderr %q, config %+v", code, errs.String(), got)
	}
}

func TestRunSaysWhatIsWrongAndExitsNonZero(t *testing.T) {
	var errs bytes.Buffer
	started := false
	code := run(nil, env("HOME", "/h", "IROOST_SELF", "/x/iroost"), &errs, func(config) error { started = true; return nil })
	if code != 2 || started || !strings.Contains(errs.String(), "iroost: --id") {
		t.Fatalf("bad arguments: code %d, started %v, stderr %q", code, started, errs.String())
	}
	errs.Reset()
	code = run([]string{"--id", "7"}, env("HOME", "/h", "IROOST_SELF", "/x/iroost"), &errs, func(config) error { return errors.New("no terminal") })
	if code != 1 || !strings.Contains(errs.String(), "iroost: no terminal") {
		t.Fatalf("a panel that fails: code %d, stderr %q", code, errs.String())
	}
}

func TestListAndPrsNeedNoPanel(t *testing.T) {
	s, err := settings([]string{"--list", "--width", "80"}, env("HOME", "/h"))
	if err != nil || s.list == nil || s.list.Width != 80 || !s.list.PRs || s.list.Fresh || s.prsOnly {
		t.Fatalf("%+v %v", s.list, err)
	}
	s, err = settings([]string{"--prs"}, env("HOME", "/h"))
	if err != nil || s.list == nil || s.list.Width != 56 || !s.list.Fresh || !s.prsOnly {
		t.Fatalf("%+v %v", s.list, err)
	}
	s, _ = settings([]string{"--list"}, env("HOME", "/h", "IROOST_PRS", "0"))
	if s.list.PRs {
		t.Fatal("IROOST_PRS=0 lists no pull requests")
	}
	if _, err := settings([]string{"--list"}, env()); err == nil {
		t.Fatal("HOME is needed to find the profiles")
	}
	if s, _ := settings([]string{"--id", "7"}, env("HOME", "/h", "IROOST_SELF", "/x")); s.list != nil {
		t.Fatal("a panel prints no list")
	}
}

func TestOnlyATerminalThatDrawsPicturesIsGivenEveryColor(t *testing.T) {
	if got := programOptions(false); got != nil {
		t.Errorf("no pictures: %d options, want none", len(got))
	}
	if got := programOptions(true); len(got) != 1 {
		t.Errorf("pictures: %d options, want the color profile", len(got))
	}
}

func TestTheMusicBlockIsForAMacThatDidNotTurnItOff(t *testing.T) {
	for _, c := range []struct {
		goos, setting string
		want          bool
	}{{"darwin", "", true}, {"darwin", "off", false}, {"linux", "", false}, {"linux", "off", false}} {
		if got := music(c.goos, c.setting); got != c.want {
			t.Errorf("music(%q, %q) = %v", c.goos, c.setting, got)
		}
	}
}
