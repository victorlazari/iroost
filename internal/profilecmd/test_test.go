package profilecmd

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/profile"
)

func TestTestReportsWhatTheMachineHas(t *testing.T) {
	w := newWorld(t, "")
	p := profile.Profile{Name: "mac", Type: profile.Local, Repos: w.home + "/repos", Only: w.home + "/repos", Claude: w.home + "/bin/claude"}
	r := Test(context.Background(), w.e, p)
	if !r.Reached || r.UnknownHost || !r.OK() || r.Err != "" {
		t.Fatalf("%+v", r)
	}
	var said bytes.Buffer
	r.Print(&said)
	want := "profile mac (local), only sessions in " + w.home + "/repos\n" +
		"  reach: ok\n  tmux: " + w.home + "/bin/tmux\n  claude: " + w.home + "/bin/claude\n" +
		"  agy: not installed (agy sessions unavailable)\n  opencode: not installed (opencode sessions unavailable)\n" +
		"  repos: " + w.home + "/repos (1 folders)\n  root: " + w.home + "/repos\n"
	if said.String() != want {
		t.Fatalf("said\n%s\nwant\n%s", said.String(), want)
	}
}

func TestTestNamesWhatIsMissingAndFails(t *testing.T) {
	w := newWorld(t, "")
	p := profile.Profile{Name: "srv", Type: profile.SSH, Host: "u@h", Repos: "~/nowhere", Root: "~/repos", Claude: "/no/claude"}
	r := Test(context.Background(), w.e, p)
	if !r.Reached || r.OK() {
		t.Fatalf("%+v", r)
	}
	var said bytes.Buffer
	r.Print(&said)
	for _, want := range []string{"profile srv (ssh u@h)\n", "  claude: missing\n", "  repos: " + w.home + "/nowhere missing\n", "  root: " + w.home + "/repos\n",
		"  fix the missing items above (tmux and Claude Code must be installed there)\n"} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("did not say %q:\n%s", want, said.String())
		}
	}
	missing := map[string]bool{}
	for _, l := range r.Lines {
		missing[l.Key] = l.Missing
	}
	if !missing["claude"] || !missing["repos"] || missing["tmux"] || missing["agy"] || missing["root"] {
		t.Fatalf("missing: %v", missing)
	}
}

func TestAMachineThatDoesNotAnswerIsSaidWithSSHsOwnWords(t *testing.T) {
	w := newWorld(t, "")
	w.put("down")
	r := Test(context.Background(), w.e, profile.Profile{Name: "srv", Type: profile.SSH, Host: "u@h", Repos: "~/r"})
	var said bytes.Buffer
	r.Print(&said)
	if r.Reached || r.UnknownHost || r.OK() ||
		said.String() != "profile srv (ssh u@h)\n  cannot reach it: ssh: connect to host h port 22: Operation timed out\n" {
		t.Fatalf("%+v\n%s", r, said.String())
	}
}

// Review 2.8: a first connection to a machine whose host key is unknown used to read "cannot reach it".
func TestAnUnknownHostKeySaysTheOneThingToDo(t *testing.T) {
	w := newWorld(t, "")
	w.put("unknown-host")
	p := profile.Profile{Name: "srv", Type: profile.SSH, Host: "u@h", Port: "2200", Key: "/k/id", Repos: "~/r"}
	r := Test(context.Background(), w.e, p)
	var said bytes.Buffer
	r.Print(&said)
	if r.Reached || !r.UnknownHost || r.OK() {
		t.Fatalf("%+v", r)
	}
	want := "profile srv (ssh u@h)\n" +
		"  this computer has not met u@h yet: it does not know that machine's host key, so it will not connect by itself.\n" +
		"  Run this once and answer yes:  ssh -p 2200 -i /k/id u@h\n" +
		"  Or run iroost setup, which shows the machine's fingerprint and asks.\n"
	if said.String() != want || strings.Contains(said.String(), "cannot reach it") {
		t.Fatalf("said\n%s\nwant\n%s", said.String(), want)
	}
	if got := FirstContact(profile.Profile{Type: profile.SSH, Host: "u@h"}); got != "ssh u@h" {
		t.Fatalf("with no key and no port: %s", got)
	}
}

func TestDoctorsProfilesSection(t *testing.T) {
	w := newWorld(t, "")
	got := Checks(w.e)
	if len(got) != 1 || got[0].Status != check.Problem || got[0].Text != "no profiles yet" || got[0].Hint != "iroost setup" {
		t.Fatalf("no profiles: %+v", got)
	}
	must(t, profile.Save(w.e.Paths.Profiles, "mac", "type=local\nrepos="+w.home+"/repos\nclaude=/no/claude\n"))
	must(t, profile.Save(w.e.Paths.Profiles, "srv", "type=ssh\nhost=u@h\nrepos=~/repos\nclaude="+w.home+"/bin/claude\n"))
	must(t, profile.Save(w.e.Paths.Profiles, "bad", "type=docker\n"))
	w.put("unknown-host")
	text := map[string]check.Result{}
	for _, r := range Checks(w.e) {
		text[r.Text] = r
	}
	for want, status := range map[string]check.Status{
		"bad: profile 'bad' needs type=local or type=ssh": check.Problem,
		"mac (local)":                                       check.OK,
		"mac tmux: " + w.home + "/bin/tmux":                 check.OK,
		"mac claude: missing":                               check.Problem,
		"mac agy: not installed (agy sessions unavailable)": check.Info,
		"srv (ssh u@h): this computer has not met u@h yet":  check.Problem,
	} {
		r, ok := text[want]
		if !ok || r.Status != status {
			t.Errorf("%q: %+v (there: %v), want status %v", want, r, ok, status)
		}
	}
	if _, there := text["mac reach: ok"]; there {
		t.Error("that the machine answered is the profile's own line, not one more")
	}
	if h := text["srv (ssh u@h): this computer has not met u@h yet"].Hint; h != "run once and answer yes: ssh u@h (or run iroost setup)" {
		t.Errorf("hint: %q", h)
	}
	if h := text["mac claude: missing"].Hint; h != "tmux and Claude Code must be installed there" {
		t.Errorf("hint: %q", h)
	}
	w.put("down")
	must(t, os.Remove(w.home+"/unknown-host"))
	found := false
	for _, r := range Checks(w.e) {
		if r.Text == "srv (ssh u@h): cannot reach it: ssh: connect to host h port 22: Operation timed out" && r.Status == check.Problem {
			found = true
		}
	}
	if !found {
		t.Errorf("a machine that is down is not a problem: %+v", Checks(w.e))
	}
}
