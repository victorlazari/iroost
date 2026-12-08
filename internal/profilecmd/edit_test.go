package profilecmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/profile"
)

func TestEditKeepsWhatEnterKeepsAndChangesTheRest(t *testing.T) {
	w := newWorld(t, "\n"+"u@new\n"+"-\n"+"\n"+"~/repos\n")
	must(t, profile.Save(w.e.Paths.Profiles, "srv", "# old\ntype=ssh\nhost=u@old\nkey=/gone/key\nport=2200\nrepos=~/old\nroot=~/old\nonly=~/old\n"+
		"claude="+w.home+"/bin/claude\ncolor=blue\n"))
	if code := w.run("edit", "srv"); code != 0 {
		t.Fatalf("code %d: %s%s", code, w.out, w.errs)
	}
	want := "# iroost profile: srv (edited 2026-12-06). Keep it out of git.\ntype=ssh\nhost=u@new\nport=2200\nrepos=~/repos\nroot=~/repos\n" +
		"only=~/repos\nclaude=" + w.home + "/bin/claude\ncolor=blue\n"
	if w.file("srv") != want {
		t.Fatalf("the file:\n%s\nwant\n%s", w.file("srv"), want)
	}
	if w.errs.String() != "  Profile name: [srv]   SSH user@host: [u@old]   SSH key file (empty: your SSH defaults): [/gone/key]   SSH port (empty: 22): [2200]   Folder with your repositories: [~/old] " {
		t.Fatalf("asked %q", w.errs)
	}
	said := w.out.String()
	if !strings.HasPrefix(said, "Edit profile srv (Enter keeps a value)\nsaved "+w.e.Paths.Profiles+"/srv.conf\n"+
		"  now lists and opens only sessions inside ~/repos (was: sessions inside ~/old)\nprofile srv (ssh u@new), only sessions in ~/repos\n  reach: ok\n") {
		t.Fatalf("said:\n%s", said)
	}
	if st, _ := os.Stat(filepath.Join(w.e.Paths.Profiles, "srv.conf")); st.Mode().Perm() != 0o600 || len(w.saved()) != 1 {
		t.Fatalf("mode %v, files %v", st.Mode().Perm(), w.saved())
	}
}

func TestEditALocalProfileAsksOnlyItsNameAndFolder(t *testing.T) {
	w := newWorld(t, "\n\n")
	must(t, os.MkdirAll(w.home+"/.opencode/bin", 0o755))
	must(t, os.WriteFile(w.home+"/.opencode/bin/opencode", []byte("#!/bin/sh\n"), 0o755))
	before := "type=local\nrepos=" + w.home + "/repos\nroot=" + w.home + "/repos\nonly=" + w.home + "/repos\nclaude=" + w.home + "/bin/claude\nagy=/my/agy\n"
	must(t, profile.Save(w.e.Paths.Profiles, "mac", before))
	if code := w.run("edit", "mac"); code != 0 {
		t.Fatalf("code %d: %s%s", code, w.out, w.errs)
	}
	if w.errs.String() != "  Profile name: [mac]   Folder with your repositories: ["+w.home+"/repos] " {
		t.Fatalf("asked %q", w.errs)
	}
	// Nothing changed but the first line; opencode, which the file did not name, was looked up; agy stays as written.
	if want := "# iroost profile: mac (edited 2026-12-06). Keep it out of git.\n" + before + "opencode=" + w.home + "/.opencode/bin/opencode\n"; w.file("mac") != want {
		t.Fatalf("the file:\n%s\nwant\n%s", w.file("mac"), want)
	}
	if strings.Contains(w.out.String(), "now lists") {
		t.Fatalf("nothing narrowed, yet: %s", w.out)
	}
}

func TestEditAsksAgainForWhatCannotStand(t *testing.T) {
	w := newWorld(t, "Bad Name\ntaken\n\n"+"-\nu@h\n"+"~/nokey\n-\n"+"\n"+"-\n~/repos\n")
	must(t, profile.Save(w.e.Paths.Profiles, "taken", "type=local\n"))
	must(t, profile.Save(w.e.Paths.Profiles, "srv", "type=ssh\nhost=u@old\nrepos=~/repos\nonly=~/repos\nroot=~/repos\nclaude=c\nagy=a\nopencode=o\n"))
	if code := w.run("edit", "srv"); code != 1 { // claude=c is not on that machine: the test says so
		t.Fatalf("code %d: %s%s", code, w.out, w.errs)
	}
	asked := w.errs.String()
	for prompt, times := range map[string]int{"  Profile name: [srv] ": 3, "  SSH user@host: [u@old] ": 1, "  SSH user@host: [] ": 1,
		"  SSH key file (empty: your SSH defaults): [] ": 1, "  SSH key file (empty: your SSH defaults): [" + w.home + "/nokey] ": 1,
		"  Folder with your repositories: [~/repos] ": 1, "  Folder with your repositories: [] ": 1} {
		if got := strings.Count(asked, prompt); got != times {
			t.Errorf("asked %q %d times, want %d", prompt, got, times)
		}
	}
	for _, want := range []string{"  profile name: lowercase letters, digits and dashes\n", "  profile 'taken' exists (iroost profile remove taken first)\n",
		"  SSH key not readable: " + w.home + "/nokey\n", "  claude: missing\n"} {
		if !strings.Contains(w.out.String(), want) {
			t.Errorf("did not say %q:\n%s", want, w.out)
		}
	}
	if !strings.Contains(w.file("srv"), "type=ssh\nhost=u@h\nrepos=~/repos\n") {
		t.Fatalf("the file:\n%s", w.file("srv"))
	}
	if log, _ := os.ReadFile(w.home + "/ssh.log"); strings.Count(string(log), "\n") != 1 {
		t.Fatalf("the file names agy and opencode: only the test goes to the machine, yet:\n%s", log)
	}
}

func TestEditANewNameMovesTheFileAndWhatThePanelKnew(t *testing.T) {
	w := newWorld(t, "my_mac\n\n")
	must(t, profile.Save(w.e.Paths.Profiles, "mac", "type=local\nrepos="+w.home+"/repos\nonly="+w.home+"/repos\nroot="+w.home+"/repos\nclaude="+w.home+"/bin/claude\n"))
	must(t, os.MkdirAll(w.e.Paths.State+"/unread/mac", 0o755))
	must(t, os.WriteFile(w.e.Paths.State+"/unread/mac/web", []byte("done\n"), 0o644))
	must(t, os.WriteFile(w.e.Paths.State+"/7.target", []byte("mac/web"), 0o644))
	if code := w.run("edit", "mac"); code != 0 {
		t.Fatalf("code %d: %s%s", code, w.out, w.errs)
	}
	if got := w.saved(); len(got) != 1 || got[0] != "my-mac.conf" {
		t.Fatalf("files: %v", got)
	}
	if b, _ := os.ReadFile(w.e.Paths.State + "/unread/my-mac/web"); string(b) != "done\n" {
		t.Fatal("the unread mark did not follow the profile")
	}
	if b, _ := os.ReadFile(w.e.Paths.State + "/7.target"); string(b) != "my-mac/web" {
		t.Fatalf("the viewer is on %q", b)
	}
	if !strings.Contains(w.out.String(), "  using my-mac\nsaved "+w.e.Paths.Profiles+"/my-mac.conf\n") {
		t.Fatalf("said:\n%s", w.out)
	}
}

func TestEditStopsWithoutAProfileOrAnAnswerAndChangesNothing(t *testing.T) {
	w := newWorld(t, "")
	if code := w.run("edit", "nope"); code != 1 || w.errs.String() != "iroost: no profile 'nope' (see: iroost profile list)\n" {
		t.Fatalf("code %d, %q", code, w.errs)
	}
	before := "type=local\nrepos=/r\n"
	must(t, profile.Save(w.e.Paths.Profiles, "mac", before))
	if code := w.run("edit", "mac"); code != 1 || !strings.HasSuffix(w.errs.String(), "\niroost: profile edit: no answer\n") || w.file("mac") != before {
		t.Fatalf("code %d, %q, file %q", code, w.errs, w.file("mac"))
	}
	w = newWorld(t, "\n\n")
	must(t, profile.Save(w.e.Paths.Profiles, "mac", before))
	must(t, os.Mkdir(w.e.Paths.Profiles+"/mac.conf.new", 0o700)) // the file cannot be written beside the old one
	if code := w.run("edit", "mac"); code != 1 || !strings.Contains(w.errs.String(), "iroost: profile edit: cannot write "+w.e.Paths.Profiles+"/mac.conf") {
		t.Fatalf("a folder that cannot be written: code %d, %q", code, w.errs)
	}
}

func TestEditSaysWhatAProfileUsedToList(t *testing.T) {
	for _, c := range []struct{ only, root, want string }{
		{"/r", "/r", ""}, {"/r", "", ""},
		{"", "", "every session on the machine"}, {"", "/r", "every session on the machine"},
		{"/old", "/old", "sessions inside /old"}, {"/old", "/r", "sessions inside /old"},
		{"/old", "/else", "sessions inside /old, new ones opening in /else"},
		{"/r", "/else", "new ones opening in /else"},
		{"", "/else", "every session on the machine, new ones opening in /else"},
	} {
		if got := was(profile.Profile{Only: c.only, Root: c.root}, "/r"); got != c.want {
			t.Errorf("only=%q root=%q: %q, want %q", c.only, c.root, got, c.want)
		}
	}
}
