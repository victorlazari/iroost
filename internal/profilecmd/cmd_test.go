package profilecmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/profile"
)

func TestListShowsEveryProfileInTheSidebarsOrder(t *testing.T) {
	w := newWorld(t, "")
	for _, sub := range [][]string{nil, {"list"}, {"ls"}} {
		if code := w.run(sub...); code != 0 || w.out.String() != "no profiles yet: iroost profile add\n" {
			t.Fatalf("%v with none: code %d, %q", sub, code, w.out)
		}
	}
	must(t, profile.Save(w.e.Paths.Profiles, "mac", "type=local\nrepos=/r\n"))
	must(t, profile.Save(w.e.Paths.Profiles, "srv", "type=ssh\nhost=u@h\nrepos=~/r\nonly=~/r\n"))
	must(t, os.WriteFile(w.e.Paths.Layout(), []byte("order=srv,mac\n"), 0o644))
	if w.run("list"); w.out.String() != "srv  ssh  u@h  repos=~/r  only=~/r\nmac  local  repos=/r\n" {
		t.Fatalf("%q", w.out)
	}
	must(t, profile.Save(w.e.Paths.Profiles, "bad", "type=docker\n"))
	if code := w.run("list"); code != 0 || !strings.Contains(w.out.String(), "mac  local") ||
		w.errs.String() != "iroost: profile 'bad' needs type=local or type=ssh\n" {
		t.Fatalf("a broken profile is said and the rest still listed: %q %q", w.out, w.errs)
	}
}

func TestShowPrintsTheFileWithoutItsComments(t *testing.T) {
	w := newWorld(t, "")
	must(t, profile.Save(w.e.Paths.Profiles, "mac", "# iroost profile: mac\ntype=local\nrepos=/r\n"))
	if code := w.run("show", "mac"); code != 0 || w.out.String() != "# "+w.e.Paths.Profiles+"/mac.conf\ntype=local\nrepos=/r\n" {
		t.Fatalf("code %d, %q", code, w.out)
	}
	if code := w.run("show", "nope"); code != 1 || w.errs.String() != "iroost: no profile 'nope' (see: iroost profile list)\n" {
		t.Fatalf("code %d, %q", code, w.errs)
	}
	if code := w.run("show"); code != 1 {
		t.Fatalf("no name: code %d", code)
	}
}

func TestRemoveTakesTheFileAway(t *testing.T) {
	w := newWorld(t, "")
	must(t, profile.Save(w.e.Paths.Profiles, "mac", "type=local\n"))
	must(t, profile.Save(w.e.Paths.Profiles, "srv", "type=local\n"))
	if code := w.run("remove", "mac"); code != 0 || w.out.String() != "removed mac\n" {
		t.Fatalf("code %d, %q", code, w.out)
	}
	if code := w.run("rm", "srv"); code != 0 || len(w.saved()) != 0 {
		t.Fatalf("rm: code %d, left %v", code, w.saved())
	}
	if code := w.run("remove", "mac"); code != 1 || w.errs.String() != "iroost: no profile 'mac'\n" {
		t.Fatalf("again: code %d, %q", code, w.errs)
	}
	if code := w.run("remove"); code != 1 {
		t.Fatalf("no name: code %d", code)
	}
}

func TestHelpIsWhatAnUnknownWordGets(t *testing.T) {
	w := newWorld(t, "")
	if code := w.run("help"); code != 0 {
		t.Fatalf("help: code %d", code)
	}
	help := w.out.String()
	for _, want := range []string{"iroost profile add NAME --local --repos PATH", "iroost profile test NAME", "--force", "iroost profile remove NAME"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not say %q", want)
		}
	}
	if w.run("frobnicate"); w.out.String() != help {
		t.Error("an unknown word does not print the help")
	}
}

func TestTestPrintsTheReportAndFailsWhenSomethingIsMissing(t *testing.T) {
	w := newWorld(t, "")
	must(t, profile.Save(w.e.Paths.Profiles, "mac", "type=local\nrepos="+w.home+"/repos\nclaude="+w.home+"/bin/claude\n"))
	must(t, profile.Save(w.e.Paths.Profiles, "old", "type=local\nrepos="+w.home+"/gone\n"))
	if code := w.run("test", "mac"); code != 0 || !strings.HasPrefix(w.out.String(), "profile mac (local)\n  reach: ok\n") {
		t.Fatalf("code %d, %q", code, w.out)
	}
	if code := w.run("test", "old"); code != 1 || !strings.Contains(w.out.String(), "/gone missing\n") {
		t.Fatalf("code %d, %q", code, w.out)
	}
	if code := w.run("test", "nope"); code != 1 || !strings.Contains(w.errs.String(), "no profile 'nope'") {
		t.Fatalf("code %d, %q", code, w.errs)
	}
}

func TestAddWithFlagsWritesTheProfileAfterItsTestPasses(t *testing.T) {
	w := newWorld(t, "")
	if code := w.run("add", "t_1", "--local", "--repos", w.home+"/repos", "--claude", w.home+"/bin/claude"); code != 0 {
		t.Fatalf("code %d: %s%s", code, w.out, w.errs)
	}
	want := "# iroost profile: t-1 (written 2026-12-06). Keep it out of git.\ntype=local\nrepos=" + w.home + "/repos\nroot=" + w.home +
		"/repos\nonly=" + w.home + "/repos\nclaude=" + w.home + "/bin/claude\n"
	if w.file("t-1") != want {
		t.Fatalf("the file:\n%s\nwant\n%s", w.file("t-1"), want)
	}
	said := w.out.String()
	if !strings.HasPrefix(said, "  using t-1\nprofile t-1 (local), only sessions in ") || !strings.HasSuffix(said, "saved "+w.e.Paths.Profiles+"/t-1.conf\n") {
		t.Fatalf("said:\n%s", said)
	}
	if st, _ := os.Stat(filepath.Join(w.e.Paths.Profiles, "t-1.conf")); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
}

func TestAddFindsTheAgentsOnTheMachineInOneRoundTrip(t *testing.T) {
	w := newWorld(t, "")
	must(t, os.MkdirAll(w.home+"/.local/bin", 0o755))
	must(t, os.WriteFile(w.home+"/.local/bin/agy", []byte("#!/bin/sh\n"), 0o755))
	must(t, os.WriteFile(w.home+"/key", []byte("not a key"), 0o600))
	if code := w.run("add", "srv", "--ssh", "u@h", "--repos", "~/repos", "--key", "~/key", "--port", "2200"); code != 0 {
		t.Fatalf("code %d: %s%s", code, w.out, w.errs)
	}
	want := "# iroost profile: srv (written 2026-12-06). Keep it out of git.\ntype=ssh\nhost=u@h\nkey=" + w.home + "/key\nport=2200\n" +
		"repos=~/repos\nroot=~/repos\nonly=~/repos\nclaude=" + w.home + "/bin/claude\nagy=" + w.home + "/.local/bin/agy\n"
	if w.file("srv") != want {
		t.Fatalf("the file:\n%s\nwant\n%s", w.file("srv"), want)
	}
	log, _ := os.ReadFile(w.home + "/ssh.log")
	if n := strings.Count(string(log), "\n"); n != 2 {
		t.Fatalf("%d ssh calls, want 2 (the lookup, then the test):\n%s", n, log)
	}
	if !strings.Contains(string(log), "-i "+w.home+"/key -p 2200 -- u@h ") {
		t.Fatalf("ssh was not given the key and the port:\n%s", log)
	}
}

// Review 2.8: add wrote the file and then tested it, so a typo left a broken profile and the retry said "exists".
func TestAddSavesNothingWhenItsTestFails(t *testing.T) {
	w := newWorld(t, "")
	args := []string{"add", "mac", "--local", "--repos", w.home + "/repso", "--claude", w.home + "/bin/claude"}
	if code := w.run(args...); code != 1 || len(w.saved()) != 0 {
		t.Fatalf("code %d, saved %v", code, w.saved())
	}
	if !strings.Contains(w.out.String(), "/repso missing\n") ||
		w.errs.String() != "iroost: profile mac was not saved: fix what is missing above and run it again (--force saves it anyway)\n" {
		t.Fatalf("said %q then %q", w.out, w.errs)
	}
	args[4] = w.home + "/repos" // the typo fixed: the same command works, nothing "exists"
	if code := w.run(args...); code != 0 || w.file("mac") == "" {
		t.Fatalf("the retry: code %d: %s%s", code, w.out, w.errs)
	}
}

func TestAddSavesNothingForAMachineItCannotReach(t *testing.T) {
	w := newWorld(t, "")
	w.put("unknown-host")
	if code := w.run("add", "srv", "--ssh", "u@h", "--repos", "~/repos"); code != 1 || len(w.saved()) != 0 {
		t.Fatalf("code %d, saved %v", code, w.saved())
	}
	if !strings.Contains(w.out.String(), "this computer has not met u@h yet") || strings.Contains(w.errs.String(), "Claude Code not found") ||
		!strings.Contains(w.errs.String(), "profile srv was not saved") {
		t.Fatalf("said %q then %q", w.out, w.errs)
	}
}

func TestAddForceSavesAnywayAndSaysSo(t *testing.T) {
	w := newWorld(t, "")
	w.put("down")
	if code := w.run("add", "srv", "--ssh", "u@h", "--repos", "~/repos", "--force"); code != 1 {
		t.Fatalf("code %d: the test still failed", code)
	}
	if !strings.Contains(w.file("srv"), "host=u@h\n") || !strings.Contains(w.file("srv"), "claude=claude\n") {
		t.Fatalf("the file:\n%s", w.file("srv"))
	}
	if !strings.Contains(w.out.String(), "cannot reach it") ||
		!strings.HasSuffix(w.out.String(), "saved "+w.e.Paths.Profiles+"/srv.conf anyway (--force): its test did not pass\n") {
		t.Fatalf("said %q", w.out)
	}
}

func TestAddRefusesWhatCannotBeAProfile(t *testing.T) {
	w := newWorld(t, "")
	must(t, profile.Save(w.e.Paths.Profiles, "taken", "type=local\n"))
	must(t, os.Remove(w.home+"/bin/claude"))
	for want, args := range map[string][]string{
		"profile add: choose --local or --ssh USER@HOST":                                             {"x", "--repos", "/r"},
		"profile add: --ssh needs USER@HOST":                                                         {"x", "--ssh", "", "--repos", "/r"},
		"profile add: --repos PATH is required":                                                      {"x", "--local"},
		"SSH key not readable: " + w.home + "/nokey":                                                 {"x", "--ssh", "u@h", "--repos", "/r", "--key", "~/nokey"},
		"profile add: --root and --only are gone: a profile opens and lists sessions inside --repos": {"x", "--local", "--root", "/r"},
		"profile add: unknown option --frob":                                                         {"x", "--local", "--frob"},
		"profile name: lowercase letters, digits and dashes":                                         {"Mac", "--local", "--repos", "/r"},
		"profile 'taken' exists (iroost profile remove taken first)":                                 {"taken", "--local", "--repos", "/r"},
		"Claude Code not found on that machine (install it there, or pass --claude PATH)":            {"x", "--local", "--repos", w.home + "/repos"},
	} {
		if code := w.run(append([]string{"add"}, args...)...); code != 1 || w.errs.String() != "iroost: "+want+"\n" {
			t.Errorf("%v: code %d, said %q, want %q", args, code, w.errs, want)
		}
	}
	if got := w.saved(); len(got) != 1 {
		t.Fatalf("saved %v", got)
	}
}

func TestAddGuidedAsksForEverythingAndEnterTakesTheSuggestion(t *testing.T) {
	w := newWorld(t, "\n\n\n")
	must(t, os.Mkdir(w.home+"/code", 0o755))
	if code := w.run("add"); code != 0 {
		t.Fatalf("code %d: %s%s", code, w.out, w.errs)
	}
	if w.errs.String() != "  Profile name [anas-macbook]:   Choose 1 or 2 [1]:   Folder with your repositories ["+w.home+"/code]: " {
		t.Fatalf("asked %q", w.errs)
	}
	if !strings.HasPrefix(w.out.String(), "New iroost profile\n  A profile is one machine whose sessions the panel lists.\n  Target: 1) this computer   2) another machine over SSH\n") {
		t.Fatalf("said %q", w.out)
	}
	if strings.Contains(w.out.String(), "Claude Code sessions only") {
		t.Fatal("agy, opencode and plain terminals are sessions too")
	}
	if !strings.Contains(w.file("anas-macbook"), "type=local\nrepos="+w.home+"/code\n") {
		t.Fatalf("the file:\n%s", w.file("anas-macbook"))
	}
}

func TestAddGuidedForAnotherMachineAsksAgainUntilTheNameIsFree(t *testing.T) {
	w := newWorld(t, "Taken One\ntaken\nmy_srv\n2\nu@h\n\n2200\n\n~/repos\n")
	must(t, profile.Save(w.e.Paths.Profiles, "taken", "type=local\n"))
	w.c.hostname = func() string { return "taken" }
	if code := w.run("add"); code != 0 {
		t.Fatalf("code %d: %s%s", code, w.out, w.errs)
	}
	asked := w.errs.String()
	if strings.Count(asked, "  Profile name (e.g. macbook-pro-lazari): ") != 3 || !strings.Contains(asked, "  SSH user@host:   SSH key file (empty: your SSH defaults):   SSH port (empty: 22): ") ||
		strings.Count(asked, "  Folder with your repositories (e.g. ~/Github/my-repositories): ") != 2 {
		t.Fatalf("asked %q", asked)
	}
	for _, want := range []string{"  profile name: lowercase letters, digits and dashes\n", "  profile 'taken' exists (iroost profile remove taken first)\n", "  using my-srv\n"} {
		if !strings.Contains(w.out.String(), want) {
			t.Errorf("did not say %q:\n%s", want, w.out)
		}
	}
	if !strings.Contains(w.file("my-srv"), "type=ssh\nhost=u@h\nport=2200\nrepos=~/repos\n") {
		t.Fatalf("the file:\n%s", w.file("my-srv"))
	}
}

func TestAddGuidedStopsWhenTheAnswersEnd(t *testing.T) {
	w := newWorld(t, "x\n")
	if code := w.run("add"); code != 1 || !strings.HasSuffix(w.errs.String(), "\niroost: profile add: no answer\n") || len(w.saved()) != 0 {
		t.Fatalf("code %d, %q, saved %v", code, w.errs, w.saved())
	}
}

func TestSaveWritesANewProfileTheWizardBuilt(t *testing.T) {
	w := newWorld(t, "")
	p := profile.Profile{Name: "mac", Type: profile.Local, Repos: "/r", Claude: "claude"}
	must(t, Save(w.e, p))
	if !strings.HasPrefix(w.file("mac"), "# iroost profile: mac (written 20") || !strings.HasSuffix(w.file("mac"), "). Keep it out of git.\ntype=local\nrepos=/r\nroot=/r\nonly=/r\nclaude=claude\n") {
		t.Fatalf("the file:\n%s", w.file("mac"))
	}
	if got, err := profile.Load(w.e.Paths.Profiles, "mac", w.home); err != nil || got.Only != "/r" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestTheProfileCommandIsWired(t *testing.T) {
	w := newWorld(t, "")
	if code := Verbs()["profile"](w.e, []string{"list"}); code != 0 || w.out.String() != "no profiles yet: iroost profile add\n" {
		t.Fatalf("code %d, %q", code, w.out)
	}
}

func TestAddGoesToTheMachineOnlyForWhatItWasNotTold(t *testing.T) {
	w := newWorld(t, "")
	must(t, os.MkdirAll(w.home+"/.local/bin", 0o755))
	must(t, os.WriteFile(w.home+"/.local/bin/agy", []byte("#!/bin/sh\n"), 0o755))
	calls := func() int { log, _ := os.ReadFile(w.home + "/ssh.log"); return strings.Count(string(log), "\n") }
	if code := w.run("add", "all", "--ssh", "u@h", "--repos", "~/repos", "--claude", w.home+"/bin/claude", "--agy", "/my/agy", "--opencode", "/my/oc"); code != 0 || calls() != 1 {
		t.Fatalf("told all three: code %d, %d ssh calls, want only the test", code, calls())
	}
	if !strings.Contains(w.file("all"), "agy=/my/agy\nopencode=/my/oc\n") {
		t.Fatalf("the file:\n%s", w.file("all"))
	}
	for name, flags := range map[string][]string{"c": {"--claude", w.home + "/bin/claude"}, "a": {"--agy", "/my/agy"}, "o": {"--opencode", "/my/oc"},
		"ca": {"--claude", w.home + "/bin/claude", "--agy", "/my/agy"}, "co": {"--claude", w.home + "/bin/claude", "--opencode", "/my/oc"},
		"ao": {"--agy", "/my/agy", "--opencode", "/my/oc"}} {
		before := calls()
		if code := w.run(append([]string{"add", name, "--ssh", "u@h", "--repos", "~/repos"}, flags...)...); code != 0 || calls() != before+2 {
			t.Errorf("%v: code %d, %d ssh calls, want the lookup and the test", flags, code, calls()-before)
		}
		if strings.Contains(strings.Join(flags, " "), "--agy") != strings.Contains(w.file(name), "agy=/my/agy\n") ||
			!strings.Contains(w.file(name), "claude="+w.home+"/bin/claude\n") || (name == "c" && !strings.Contains(w.file(name), "agy="+w.home+"/.local/bin/agy\n")) {
			t.Errorf("%v: the file:\n%s", flags, w.file(name))
		}
	}
}

func TestAddGuidedSavesNothingWhenItsTestFailsAndTakesALastLineWithoutItsEnd(t *testing.T) {
	w := newWorld(t, "mac\n1\n"+lastAnswer)
	if code := w.run("add"); code != 1 || len(w.saved()) != 0 || !strings.Contains(w.errs.String(), "profile mac was not saved") ||
		!strings.Contains(w.out.String(), "repos: /no/such/folder missing\n") {
		t.Fatalf("code %d, saved %v, said %q %q", code, w.saved(), w.out, w.errs)
	}
}

const lastAnswer = "/no/such/folder" // the last answer, typed without Enter before the input ended
