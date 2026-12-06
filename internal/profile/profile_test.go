package profile

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestPathsFollowTheSameVariablesAsZsh(t *testing.T) {
	p := PathsFromEnv(env(map[string]string{"HOME": "/h"}))
	if p.Config != "/h/.config/iroost" || p.Profiles != "/h/.config/iroost/profiles" || p.State != "/h/.cache/iroost" {
		t.Fatalf("defaults: %+v", p)
	}
	p = PathsFromEnv(env(map[string]string{"HOME": "/h", "XDG_CONFIG_HOME": "/x", "XDG_CACHE_HOME": "/c"}))
	if p.Config != "/x/iroost" || p.State != "/c/iroost" {
		t.Fatalf("xdg: %+v", p)
	}
	p = PathsFromEnv(env(map[string]string{"HOME": "/h", "XDG_CONFIG_HOME": "/x", "IROOST_CONFIG": "/mine"}))
	if p.Config != "/mine" || p.Profiles != "/mine/profiles" || p.Layout() != "/mine/layout.conf" {
		t.Fatalf("IROOST_CONFIG wins: %+v", p)
	}
}

func TestParseReadsKeyValueLinesAsData(t *testing.T) {
	src := "# a comment\ntype=ssh\nhost=ubuntu@203.0.113.10\nkey=~/.ssh/k\nport=2222\nrepos=~/r\nroot=~/r\nonly=~/r=x\nclaude=/bin/claude\nunknown=1\n"
	p, err := Parse("srv", strings.NewReader(src), "/h")
	if err != nil {
		t.Fatal(err)
	}
	want := Profile{Name: "srv", Type: SSH, Host: "ubuntu@203.0.113.10", Key: "/h/.ssh/k", Port: "2222", Repos: "~/r", Root: "~/r", Only: "~/r=x",
		Claude: "/bin/claude", Agy: "agy", Opencode: "opencode"}
	if p != want {
		t.Fatalf("got %+v\nwant %+v", p, want)
	}
}

func TestParseRefusesAProfileItCannotReach(t *testing.T) {
	for name, src := range map[string]string{"no type": "repos=/r\n", "bad type": "type=docker\n", "ssh without host": "type=ssh\n"} {
		if _, err := Parse("p", strings.NewReader(src), "/h"); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := Parse("p", strings.NewReader("type=local\n"), "/h"); err != nil {
		t.Errorf("local needs no host: %v", err)
	}
}

func TestLoadReadsTheProfileFile(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "fx.conf"), []byte("type=local\nonly=/w\n"), 0o600)
	p, err := Load(d, "fx", "/h")
	if err != nil || p.Only != "/w" || p.Type != Local {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := Load(d, "nope", "/h"); err == nil {
		t.Fatal("a missing profile is an error")
	}
}

func TestNamesPutTheLayoutOrderFirstThenTheRest(t *testing.T) {
	d := t.TempDir()
	for _, n := range []string{"b", "a", "c"} {
		os.WriteFile(filepath.Join(d, n+".conf"), nil, 0o600)
	}
	os.WriteFile(filepath.Join(d, "notes.txt"), nil, 0o600)
	got := Names(d, Layout{Order: []string{"c", "gone", "c", "a"}})
	if !reflect.DeepEqual(got, []string{"c", "a", "b"}) {
		t.Fatalf("got %v", got)
	}
	if got := Names(filepath.Join(d, "missing"), Layout{}); len(got) != 0 {
		t.Fatalf("no folder, no profiles: %v", got)
	}
}
