package main

import (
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
