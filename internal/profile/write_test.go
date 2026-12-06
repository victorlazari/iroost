package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAProfileFindsItsAgentsOnThePathUnlessItNamesThem(t *testing.T) {
	p, err := Parse("m", strings.NewReader("type=local\n"), "/h")
	if err != nil || p.Claude != "claude" || p.Agy != "agy" || p.Opencode != "opencode" {
		t.Fatalf("%+v %v", p, err)
	}
	p, _ = Parse("m", strings.NewReader("type=local\nclaude=/a/claude\nagy=/a/agy\nopencode=/a/oc\n"), "/h")
	if p.Claude != "/a/claude" || p.Agy != "/a/agy" || p.Opencode != "/a/oc" {
		t.Fatalf("%+v", p)
	}
}

func TestANameIsSmallLettersDigitsAndDashes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "taken.conf"), []byte("type=local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"macbook-pro-lazari": "", "a": "", "9lives": "", "a-": "",
		"":       "profile name: lowercase letters, digits and dashes",
		"-a":     "profile name: lowercase letters, digits and dashes",
		"Mac":    "profile name: lowercase letters, digits and dashes",
		"a_b":    "profile name: lowercase letters, digits and dashes",
		"a b":    "profile name: lowercase letters, digits and dashes",
		"a/b":    "profile name: lowercase letters, digits and dashes",
		"../etc": "profile name: lowercase letters, digits and dashes",
		"taken":  "profile 'taken' exists (iroost profile remove taken first)",
	} {
		if got := NameProblem(dir, name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestAnUnderscoreInANameBecomesADash(t *testing.T) {
	if got := CleanName("oracle_server_2"); got != "oracle-server-2" {
		t.Fatal(got)
	}
}

func TestTheReposGuessIsTheFirstUsualFolderThatExists(t *testing.T) {
	home := t.TempDir()
	if got := GuessRepos(home); got != "" {
		t.Fatalf("nothing there, yet it guessed %q", got)
	}
	for _, d := range []string{"work", "code"} {
		if err := os.Mkdir(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "github"), nil, 0o644); err != nil { // a file is not a folder
		t.Fatal(err)
	}
	if got := GuessRepos(home); got != filepath.Join(home, "code") {
		t.Fatalf("guessed %q, want code (before work)", got)
	}
}

func TestANewProfilesFileIsWhatProfileAddAlwaysWrote(t *testing.T) {
	p := Profile{Name: "srv", Type: SSH, Host: "u@h", Key: "/h/.ssh/k", Port: "2200", Repos: "~/r", Claude: "/b/claude",
		Agy: "/b/agy", Opencode: "/b/oc"}
	want := "# iroost profile: srv (written 2026-12-06). Keep it out of git.\ntype=ssh\nhost=u@h\nkey=/h/.ssh/k\nport=2200\n" +
		"repos=~/r\nroot=~/r\nonly=~/r\nclaude=/b/claude\nagy=/b/agy\nopencode=/b/oc\n"
	if got := p.Text("2026-12-06"); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	local := Profile{Name: "mac", Type: Local, Repos: "/r", Claude: "claude"}
	want = "# iroost profile: mac (written 2026-12-06). Keep it out of git.\ntype=local\nrepos=/r\nroot=/r\nonly=/r\nclaude=claude\n"
	if got := local.Text("2026-12-06"); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestAnEditedFileKeepsTheLinesEditDoesNotAsk(t *testing.T) {
	old := "# iroost profile: srv (written 2025-01-01). Keep it out of git.\ntype=ssh\nhost=u@old\nkey=/old\nport=1\nrepos=/a\nroot=/b\n" +
		"only=/c\nclaude=/b/claude\n\nagy=/b/agy\ncolor=blue\n"
	p := Profile{Name: "srv2", Type: SSH, Host: "u@new", Repos: "/r"}
	want := "# iroost profile: srv2 (edited 2026-12-06). Keep it out of git.\ntype=ssh\nhost=u@new\nrepos=/r\nroot=/r\nonly=/r\n" +
		"claude=/b/claude\nagy=/b/agy\ncolor=blue\nopencode=/found/oc\n"
	if got := p.Edited(old, "2026-12-06", "/found/agy", "/found/oc"); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	local := Profile{Name: "mac", Type: Local, Host: "ignored", Key: "/ignored", Port: "9", Repos: "/r"}
	want = "# iroost profile: mac (edited 2026-12-06). Keep it out of git.\ntype=local\nrepos=/r\nroot=/r\nonly=/r\nclaude=c\n"
	if got := local.Edited("type=local\nrepos=/x\nclaude=c\n", "2026-12-06", "", ""); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSaveWritesAPrivateFileInAPrivateFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "iroost", "profiles")
	if err := Save(dir, "mac", "type=local\n"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "mac.conf"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", st, err)
	}
	if d, _ := os.Stat(dir); d.Mode().Perm() != 0o700 {
		t.Fatalf("the folder is %v", d.Mode().Perm())
	}
	if err := Save(dir, "mac", "type=ssh\nhost=a@b\n"); err != nil { // replaced whole, never half-written
		t.Fatal(err)
	}
	if p, err := Load(dir, "mac", "/h"); err != nil || p.Host != "a@b" {
		t.Fatalf("%+v %v", p, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.new")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	// A file that cannot be put in place (a folder has its name) is an error, and nothing is left beside it.
	if err := os.MkdirAll(filepath.Join(dir, "odd.conf", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, "odd", "type=local\n"); err == nil {
		t.Fatal("a profile that could not be put in place is an error")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.new")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	if err := Save(filepath.Join(dir, "mac.conf"), "x", "type=local\n"); err == nil {
		t.Fatal("a folder that cannot be made is an error")
	}
}
