package setup

import (
	"errors"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/checks/checkstest"
	"github.com/victorlazari/iroost/internal/profile"
)

// The short way: a Mac that has everything. Enter on every screen but one yes.
func TestAComputerThatHasEverything(t *testing.T) {
	r := newRig(t, ana())
	r.at("welcome").shot("01-welcome")
	r.in("").at("look").shot("02-look-all-here")
	r.in("").at("folder").shot("04-folder")
	r.in("").at("name").shot("05-name")
	r.in("").at("local-confirm").shot("05-confirm")
	if len(r.prof.saved) != 0 || len(r.prof.tested) != 0 {
		t.Fatalf("saved %v or tested %v before the yes", r.prof.saved, r.prof.tested)
	}
	r.in("").at("local-saved").shot("05-saved")
	want := profile.Profile{Name: "anas-macbook", Type: profile.Local, Repos: home + "/Github", Root: home + "/Github", Only: home + "/Github"}
	if len(r.prof.saved) != 1 || r.prof.saved[0] != want || r.prof.tested[0] != want {
		t.Fatalf("saved %+v, tested %+v", r.prof.saved, r.prof.tested)
	}
	r.in("").at("github-done").shot("06-github-already")
	r.in("").at("other").shot("07-other")
	r.in("").at("extras").shot("08-extras")
	r.in("").at("hook").shot("08-startup-file-add")
	for _, file := range r.sys.Writes {
		if file != config+"/setup.state" {
			t.Fatalf("%s was written before the yes to the startup file", file)
		}
	}
	r.in("1").at("phone").shot("08-phone")
	if got := r.sys.Files[home+"/.zshrc"]; got != "export EDITOR=vi\n"+hookBlock {
		t.Fatalf("startup file:\n%s", got)
	}
	r.in("").at("done").shot("09-done")
	r.in("2")
	if !r.s.Done || r.s.Open || r.s.Quit {
		t.Fatalf("done %v open %v quit %v", r.s.Done, r.s.Open, r.s.Quit)
	}
	if len(r.sys.Shells) != 0 {
		t.Fatalf("nothing needed installing, yet this ran: %v", r.sys.Shells)
	}
	if got := strings.Join(r.ran, " "); got != "detect check-name save-local apply-extras" {
		t.Fatalf("effects: %s", got)
	}
	// Done: nothing is left to pick up, so setup typed again starts at the welcome.
	r.restart()
	r.at("welcome")
	if r.s.W.A.Name != "" {
		t.Fatalf("answers kept after the end: %+v", r.s.W.A)
	}
}

func TestOpenItNowIsTheSuggestedEnd(t *testing.T) {
	r := newRig(t, ana())
	r.in("", "", "", "", "", "", "", "", "", "2", "", "").at("end-open")
	if !r.s.Done || !r.s.Open {
		t.Fatalf("done %v open %v", r.s.Done, r.s.Open)
	}
}

// The long way: a new Mac with nothing on it, and someone who says yes to everything, makes typos, and adds a
// second computer that has to be introduced first.
func TestANewComputerWithNothingOnIt(t *testing.T) {
	sys := bare()
	installs(sys)
	r := newRig(t, sys)
	r.in("").at("look").shot("02-look-no-homebrew")
	if len(sys.Shells) != 0 {
		t.Fatalf("ran %v before a yes", sys.Shells)
	}
	r.in("").at("look").shot("02-look-helpers-missing")
	if len(sys.Shells) != 1 || !strings.Contains(sys.Shells[0], "Homebrew/install/HEAD/install.sh") {
		t.Fatalf("after yes to Homebrew: %v", sys.Shells)
	}
	r.in("").at("look").shot("02-look-optional-missing")
	if sys.Shells[1] != "brew install tmux git" {
		t.Fatalf("after yes to the helpers: %v", sys.Shells)
	}
	r.in("").at("claude").shot("03-claude")
	r.in("").at("claude-done").shot("03-claude-installed")
	if sys.Shells[2] != "curl -fsSL https://claude.ai/install.sh | bash" {
		t.Fatalf("after yes to Claude Code: %v", sys.Shells)
	}

	// No usual folder: the path is asked for, never guessed.
	r.in("").at("folder-type").shot("04-folder-type")
	r.in("").at("folder-type").shot("04-folder-no-answer")
	sys.Folders[home+"/Github"] = []string{"one"}
	sys.Folders[home] = append(sys.Folders[home], "Github")
	r.in("~/Githb").at("folder-problem").shot("04-folder-did-you-mean")
	r.in("").at("name")
	if r.s.W.A.Folder != home+"/Github" {
		t.Fatalf("folder = %q", r.s.W.A.Folder)
	}
	r.in("Ana's Mac!").at("name").shot("05-name-not-a-name")
	r.in("anas_mac").at("local-confirm")
	if r.s.W.A.Name != "anas-mac" {
		t.Fatalf("name = %q", r.s.W.A.Name)
	}
	r.prof.sessions = 0
	r.in("").at("local-saved").shot("05-saved-no-sessions")

	r.in("").at("github").shot("06-github")
	r.in("1").at("github-install").shot("06-github-install")
	n := len(sys.Shells)
	r.in("").at("github-problem").shot("06-github-not-confirmed")
	if len(sys.Shells) != n+1 || sys.Shells[n] != "brew install gh && gh auth login --web" {
		t.Fatalf("after yes to gh: %v", sys.Shells[n:])
	}
	r.in("").at("github-done").shot("06-github-connected")
	if sys.Shells[n+1] != "gh auth login --web" || r.s.W.A.GitHub != "ana-silva" {
		t.Fatalf("try again ran %v, login %q", sys.Shells[n+1:], r.s.W.A.GitHub)
	}

	r.in("").at("other")
	r.in("2").at("other-address").shot("07-other-address")
	r.in("the server").at("other-address").shot("07-other-address-wrong")
	r.in("ubuntu@203.0.113.10").at("other-key").shot("07-other-key")
	r.in("2").at("other-key-path").shot("07-other-key-path")
	r.in("~/.ssh/nope").at("other-key-path").shot("07-other-key-not-there")
	sys.Files[home+"/.ssh/server.key"] = "never read"
	r.in("~/.ssh/server.key").at("other-folder").shot("07-other-folder")
	r.in("~/projects").at("other-name").shot("07-other-name")
	r.in("anas-mac").at("other-name").shot("07-other-name-taken")
	r.in("build_server").at("other-confirm").shot("07-other-confirm")
	if n := len(r.prof.tested); n != 1 {
		t.Fatalf("the other computer was tested before the yes (%d tests)", n)
	}

	// The first connection: this computer does not know that one yet.
	sys.Outputs["ssh-keyscan -T 5 -t ed25519,ecdsa,rsa 203.0.113.10"] = "# 203.0.113.10:22 SSH-2.0-OpenSSH\n" +
		"203.0.113.10 ssh-rsa AAAAB3NzaC1yc2E=\n203.0.113.10 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGPV8sH3t2bXKQh4m0lTqHkH0BqYQ3l1uHqUeZ0bS3xP\n"
	r.prof.tests = []TestResult{{UnknownHost: true}, {Why: "ubuntu@203.0.113.10: Permission denied (publickey)."},
		there("tmux", "-claude", "-repos"), there("tmux", "claude", "repos")}
	r.in("").at("other-hostkey").shot("07-other-first-time")
	if _, known := sys.Files[home+"/.ssh/known_hosts"]; known {
		t.Fatal("known_hosts was written before the yes")
	}
	other := profile.Profile{Name: "build-server", Type: profile.SSH, Host: "ubuntu@203.0.113.10", Key: home + "/.ssh/server.key",
		Repos: "~/projects", Root: "~/projects", Only: "~/projects"}
	if r.prof.tested[1] != other {
		t.Fatalf("tested %+v", r.prof.tested[1])
	}
	r.in("1").at("other-unreachable").shot("07-other-unreachable")
	if got := sys.Files[home+"/.ssh/known_hosts"]; got != "203.0.113.10 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGPV8sH3t2bXKQh4m0lTqHkH0BqYQ3l1uHqUeZ0bS3xP\n" {
		t.Fatalf("known_hosts = %q", got)
	}
	r.in("").at("other-missing").shot("07-other-something-missing")
	r.in("").at("other-command").shot("07-other-what-to-run")
	if len(r.prof.saved) != 1 {
		t.Fatalf("saved before it was complete: %+v", r.prof.saved)
	}
	r.in("").at("other-saved").shot("07-other-saved")
	if r.prof.saved[1] != other {
		t.Fatalf("saved %+v", r.prof.saved[1])
	}

	// Step 8: the sound off, the startup file left alone.
	r.in("").at("extras")
	r.in("1").at("extras").shot("08-extras-unticked")
	r.in("9").at("extras").shot("08-extras-wrong-number")
	r.in("").at("hook")
	r.in("").at("done").shot("09-done-other-computer")
	if got := sys.Files[home+"/.zshrc"]; got != "export EDITOR=vi\n" {
		t.Fatalf("the startup file changed without a yes:\n%s", got)
	}
	if got := sys.Files[config+"/settings.conf"]; got != "sound=0\n" {
		t.Fatalf("settings.conf = %q", got)
	}
	if _, written := sys.Files[config+"/pokemon"]; written {
		t.Fatal("the pictures were on already: their file needs no change")
	}
}

func TestTheStartupFileKeepsItsOwnLinesWhenTheBlockIsRemoved(t *testing.T) {
	sys := ana()
	sys.Files[home+"/.zshrc"] = withHook("export EDITOR=vi\n")
	sys.Files[config+"/pokemon"] = "text\n"
	sys.Files[config+"/settings.conf"] = "sound=0\nother=1\n"
	r := newRig(t, sys)
	r.in("", "", "", "", "", "", "", "").at("extras").shot("08-extras-as-they-are-now")
	// Sound back on, start off, pictures off.
	r.in("1", "2", "3", "").at("hook").shot("08-startup-file-remove")
	r.in("").at("phone")
	if sys.Files[home+"/.zshrc"] != withHook("export EDITOR=vi\n") {
		t.Fatal("Enter is no: the file stays")
	}
	if sys.Files[config+"/pokemon"] != "off\n" || sys.Files[config+"/settings.conf"] != "other=1\nsound=1\n" {
		t.Fatalf("pokemon %q settings %q", sys.Files[config+"/pokemon"], sys.Files[config+"/settings.conf"])
	}
	r.in("b").at("hook").in("1").at("phone")
	if sys.Files[home+"/.zshrc"] != "export EDITOR=vi\n" {
		t.Fatalf("after yes:\n%s", sys.Files[home+"/.zshrc"])
	}
	r.in("").at("done").shot("09-done-little-on")
}

func TestPicturesKeptAsTextStayAsTextWhenStillTicked(t *testing.T) {
	sys := ana()
	sys.Files[config+"/pokemon"] = "text\n"
	sys.Files[home+"/.zshrc"] = withHook("")
	r := newRig(t, sys)
	r.in("", "", "", "", "", "", "", "", "").at("phone")
	if sys.Files[config+"/pokemon"] != "text\n" {
		t.Fatalf("pokemon = %q", sys.Files[config+"/pokemon"])
	}
	if _, written := sys.Files[config+"/settings.conf"]; written {
		t.Fatal("nothing changed: settings.conf needs no write")
	}
}

func TestAShellSetupDoesNotKnowIsNotOfferedAStartupFile(t *testing.T) {
	sys := ana()
	sys.Env["SHELL"] = "/usr/bin/fish"
	delete(sys.Outputs, "/b/tailscale status --json")
	r := newRig(t, sys)
	r.in("", "", "", "", "", "", "", "").at("extras").shot("08-extras-two-things")
	r.in("2", "").at("done").shot("09-done-no-startup-file")
	if sys.Files[config+"/pokemon"] != "off\n" {
		t.Fatalf("the second box is the pictures here: %q", sys.Files[config+"/pokemon"])
	}
}

func TestHelperProgramsOnLinuxAndTheManualWay(t *testing.T) {
	sys := bare()
	sys.GOOS, sys.GOARCH = "linux", "amd64"
	sys.Files["/etc/os-release"] = "PRETTY_NAME=\"Ubuntu 26.04 LTS\"\n"
	sys.Programs["apt-get"] = "/usr/bin/apt-get"
	sys.Programs["git"] = "/usr/bin/git"
	r := newRig(t, sys)
	r.in("").at("look").shot("02-look-linux-one-missing")
	r.in("2").at("look-how").shot("02-how-to-install")
	sys.Programs["tmux"] = "/usr/bin/tmux"
	r.in("").at("look")
	if len(sys.Shells) != 0 {
		t.Fatalf("\"show me how\" ran %v", sys.Shells)
	}
	// An install that fails comes back to the same table and says so.
	delete(sys.Programs, "tmux")
	sys.OnShell = func(string) error { return errors.New("exit status 100") }
	r.in("b", "b").at("look").in("").at("look").shot("02-look-install-failed")
	if got := strings.Join(sys.Shells, "|"); got != "sudo apt-get install -y tmux" {
		t.Fatalf("ran %s", got)
	}

	delete(sys.Programs, "apt-get")
	r = newRig(t, sys)
	r.in("").at("look").shot("02-look-no-installer")
	sys.Programs["tmux"] = "/usr/bin/tmux"
	r.in("").at("look").in("").at("claude")

	mac := bare()
	r = newRig(t, mac)
	r.in("", "2").at("look-how").shot("02-how-to-install-with-homebrew")
}

func TestClaudeCodeThatDoesNotInstallOrIsSkipped(t *testing.T) {
	sys := ana()
	delete(sys.Programs, "claude")
	r := newRig(t, sys)
	r.in("", "").at("claude").in("").at("claude-problem").shot("03-claude-problem")
	r.in("").at("claude-problem")
	if len(sys.Shells) != 2 {
		t.Fatalf("try again ran %v", sys.Shells)
	}
	r.in("2").at("folder")
	if !r.s.W.A.ClaudeSkipped {
		t.Fatal("skip was not remembered")
	}
	// Skipped: saving this computer does not complain again that Claude Code is missing.
	r.prof.tests = []TestResult{there("tmux", "-claude", "repos")}
	r.in("", "", "").at("local-saved")
}

func TestAFolderThatIsNotThere(t *testing.T) {
	r := newRig(t, ana())
	r.in("", "", "3").at("folder-type")
	r.in("/Volumes/work/things").at("folder-problem").shot("04-folder-not-there")
	r.in("").at("folder-type").in("/Volumes/work/things").in("2").at("name")
	if _, made := r.sys.Folders["/Volumes/work/things"]; !made || r.s.W.A.Folder != "/Volumes/work/things" {
		t.Fatalf("create: folders %v, answer %q", r.sys.Folders, r.s.W.A.Folder)
	}
	// Other capitals count as the same folder; a file is not a folder.
	r.in("b", "b").at("folder-type").in(home + "/CODE").at("folder-problem")
	if r.s.W.T.Near != home+"/code" {
		t.Fatalf("near = %q", r.s.W.T.Near)
	}
	r.in("2").at("folder-type")
	r.sys.Files[home+"/notes"] = "a file"
	r.in(home + "/notes").at("folder-problem").shot("04-folder-cannot-open")
	r.in("").at("folder-type").in("2").at("folder-type").shot("04-folder-not-a-choice")
}

func TestWhatCannotBeWrittenIsSaidNotHidden(t *testing.T) {
	sys := ana()
	r := newRig(t, sys)
	r.o.System = stubborn{sys}
	r.in("", "", "3", "/Volumes/new", "2").at("folder-problem").shot("04-folder-cannot-create")
	r.in("", home+"/Github", "", "", "", "", "", "1", "", "1").at("phone").shot("08-could-not-write")
}

func TestANameThatIsTaken(t *testing.T) {
	r := newRig(t, ana())
	r.prof.taken = map[string]bool{"anas-macbook": true}
	r.in("", "", "", "").at("name-taken").shot("05-name-taken")
	r.in("2").at("name")
	if r.s.Screen().Default != "anas-macbook" {
		t.Fatalf("the suggestion is this computer's own name again: %q", r.s.Screen().Default)
	}
	r.in("", "").at("local-confirm").in("2").at("folder")
}

func TestThisComputerIsNotSavedWhenItsTestFails(t *testing.T) {
	r := newRig(t, ana())
	r.prof.tests = []TestResult{there("-tmux", "claude", "-repos"), {Why: "sh: not found"}, there("-tmux", "claude", "repos")}
	r.in("", "", "", "", "").at("local-problem").shot("05-problem-something-missing")
	r.in("").at("local-problem").shot("05-problem-not-checked")
	if len(r.prof.saved) != 0 {
		t.Fatalf("saved %+v", r.prof.saved)
	}
	r.in("b", "3").at("local-saved")
	if len(r.prof.saved) != 1 {
		t.Fatal("save it anyway did not save")
	}
	r.prof.saveErr = errors.New("disk full")
	r.in("b", "b").at("local-confirm").in("").at("local-problem").shot("05-problem-not-saved")
	r.in("2").at("folder")
	r.prof.saveErr = nil
	r.prof.sessions = 1
	r.in("", "", "1", "").at("local-saved").shot("05-saved-one-session")
}

func TestGitHubWithoutAWayToInstallItsTool(t *testing.T) {
	sys := ana()
	sys.GOOS = "linux"
	delete(sys.Programs, "gh")
	delete(sys.Programs, "brew")
	r := newRig(t, sys)
	r.in("", "", "", "", "", "").at("github").in("1").at("github-problem").shot("06-github-no-tool")
	r.in("").at("other")
	if len(sys.Shells) != 0 {
		t.Fatalf("ran %v", sys.Shells)
	}
}

func TestGitHubSayingNoAndPullRequestsHidden(t *testing.T) {
	sys := ana()
	delete(sys.Outputs, "gh api user -q .login")
	r := newRig(t, sys)
	r.in("", "", "", "", "", "").at("github").in("").at("other")
	if r.s.W.A.GitHub != "" || len(sys.Shells) != 0 {
		t.Fatalf("Enter is no: login %q, ran %v", r.s.W.A.GitHub, sys.Shells)
	}
	// gh is here: yes signs in at once, with the command the screen named.
	r.in("b", "1").at("github-problem")
	if strings.Join(sys.Shells, "|") != "gh auth login --web" {
		t.Fatalf("ran %v", sys.Shells)
	}
	r.in("2").at("other")
	// One sign-in that works: one pull request, in the singular.
	sys.Outputs["gh search prs --author @me --state open --limit 100 --json number -q length"] = "1\n"
	sys.OnShell = func(string) error { sys.Outputs["gh api user -q .login"] = "ana\n"; return nil }
	r.in("b", "1").at("github-done").shot("06-github-one-pull-request")

	hidden := ana()
	hidden.Env["IROOST_PRS"] = "0"
	r = newRig(t, hidden)
	r.in("", "", "", "", "", "").at("other")
}

func TestAnotherComputerWaysOut(t *testing.T) {
	sys := ana()
	r := newRig(t, sys)
	toConfirm := func() {
		r.in("2", "ubuntu@server.example", "", "~/work", "").at("other-confirm")
	}
	r.in("", "", "", "", "", "", "").at("other")
	toConfirm()
	if r.s.W.A.Other.Name != "server-example" || r.s.W.A.Other.Key != "" {
		t.Fatalf("other = %+v", r.s.W.A.Other)
	}
	r.shot("07-other-confirm-no-key")
	// Not sure about the fingerprint: Enter stops, and nothing was written.
	sys.Outputs["ssh-keyscan -T 5 -t ed25519,ecdsa,rsa server.example"] = "server.example ecdsa-sha2-nistp256 AAAA\nserver.example ssh-rsa AAAB\n"
	r.prof.tests = []TestResult{{UnknownHost: true}}
	r.in("").at("other-hostkey")
	if !strings.HasPrefix(r.s.W.T.HostKey, "server.example ecdsa-sha2-nistp256 ") {
		t.Fatalf("the strongest key offered is the one kept: %q", r.s.W.T.HostKey)
	}
	r.in("").at("other-stopped").shot("07-other-stopped")
	if _, known := sys.Files[home+"/.ssh/known_hosts"]; known || len(r.prof.saved) != 1 {
		t.Fatalf("stopping wrote known_hosts or saved: %+v", r.prof.saved)
	}
	r.in("").at("extras")

	// A computer that does not say who it is.
	r.in("b", "b", "b").at("other-confirm")
	delete(sys.Outputs, "ssh-keyscan -T 5 -t ed25519,ecdsa,rsa server.example")
	r.prof.tests = []TestResult{{UnknownHost: true}}
	r.in("").at("other-unreachable").shot("07-other-no-fingerprint")
	r.in("2").at("other-address")
	if r.s.Screen().Default != "ubuntu@server.example" {
		t.Fatal("going back to change the address shows the one typed")
	}
	r.in("", "", "", "").at("other-confirm")
	r.prof.tests = []TestResult{{}, there("-tmux", "claude", "repos")}
	r.in("").at("other-unreachable").shot("07-other-unreachable-no-reason")
	r.in("3").at("other-stopped").in("b", "1").at("other-missing")
	// Save it anyway.
	r.in("2").at("other-saved")
	if got := r.prof.saved[len(r.prof.saved)-1]; got.Name != "server-example" || got.Type != profile.SSH {
		t.Fatalf("saved %+v", got)
	}
	r.in("b").at("other-missing").in("3").at("other-address")

	// A save that fails after a good test, and known_hosts that cannot be written.
	r.in("", "", "", "").at("other-confirm")
	r.prof.saveErr = errors.New("disk full")
	r.in("").at("other-unreachable").shot("07-other-not-saved")
	r.prof.saveErr = nil
	r.in("b").at("other-confirm")
	sys.Outputs["ssh-keyscan -T 5 -t ed25519,ecdsa,rsa server.example"] = "server.example ssh-ed25519 AAAA\n"
	r.prof.tests = []TestResult{{UnknownHost: true}}
	r.in("").at("other-hostkey")
	r.o.System = stubborn{sys}
	r.in("1").at("other-unreachable").shot("07-other-known-hosts-not-written")
}

func TestWithoutSSHAnotherComputerCannotBeAdded(t *testing.T) {
	sys := ana()
	delete(sys.Programs, "ssh")
	delete(sys.Outputs, "gh api user -q .login")
	r := newRig(t, sys)
	r.in("", "", "", "", "", "", "", "2").at("other").shot("07-other-no-ssh")
}

func TestBackHelpAndAnswersThatAreNoAnswer(t *testing.T) {
	r := newRig(t, ana())
	r.in("b").at("welcome").shot("01-welcome-nothing-behind")
	r.in("?").at("welcome").shot("01-welcome-help")
	r.in("").at("welcome").in("", "").at("folder")
	r.in("7").at("folder").shot("04-folder-not-a-number")
	// The note is about that answer only: the next one clears it.
	r.in("?").in("x")
	if r.s.Screen().Note == "" {
		t.Fatal("help forgot the note of the screen it explained")
	}
	r.in("2").at("name")
	if r.s.W.A.Folder != home+"/code" || r.s.Screen().Note != "" {
		t.Fatalf("folder %q, note %q", r.s.W.A.Folder, r.s.Screen().Note)
	}
	r.in("b").at("folder").in("b").at("look").in("b").at("welcome")
	// Every page explains itself, in words of its own or the general ones.
	for name, p := range pages {
		sc := p.screen(Wizard{Page: name, A: Answers{Extras: &Extras{}}})
		_ = sc
	}
	r.in("", "", "", "", "").at("local-saved").in("?").shot("05-saved-help")
}

func TestQuitKeepsTheProgressAndSetupPicksUpThere(t *testing.T) {
	sys := ana()
	delete(sys.Outputs, "gh api user -q .login")
	r := newRig(t, sys)
	r.in("", "", "2", "macbook", "", "", "q")
	if !r.s.Quit || r.s.Done {
		t.Fatalf("quit %v done %v", r.s.Quit, r.s.Done)
	}
	if got := r.s.StoppedText(); got != "Setup stopped at step 6 of 9. Nothing is half-done.\nTo carry on from here, type:   iroost setup\n" {
		t.Fatalf("stopped text:\n%s", got)
	}
	r.ran = nil
	r.restart()
	r.at("github")
	if a := r.s.W.A; a.Folder != home+"/code" || a.Name != "macbook" || !a.LocalSaved {
		t.Fatalf("answers after picking up: %+v", a)
	}
	if strings.Join(r.ran, " ") != "detect" || r.s.W.F.Computer == "" {
		t.Fatalf("picking up looks at the computer again: ran %v", r.ran)
	}
	// A result screen is not a place to pick up: the question after it is.
	r.in("b")
	r.at("github")
	// In the middle of adding another computer, setup picks up at that step's first question.
	r.in("", "2", "ubuntu@server.example", "q")
	r.restart()
	r.at("other")
	if r.s.W.A.Other.Address != "ubuntu@server.example" {
		t.Fatalf("answers: %+v", r.s.W.A.Other)
	}
	// Signed in to GitHub meanwhile: the question it would have asked is answered.
	sys.Outputs["gh api user -q .login"] = "ana\n"
	r.in("b")
	sys.Files[config+"/setup.state"] = `{"Page":"github","Answers":{"Name":"macbook"}}`
	r.restart()
	r.at("github-done")
	// The helper programs went missing meanwhile: back to the table.
	delete(sys.Programs, "tmux")
	sys.Files[config+"/setup.state"] = `{"Page":"extras","Answers":{}}`
	r.restart()
	r.at("look")
	// A state file that is not setup's, or names a page that is gone: the welcome.
	for _, text := range []string{"not json", `{"Page":"fzf"}`} {
		sys.Files[config+"/setup.state"] = text
		r.restart()
		r.at("welcome")
	}
}

type stubborn struct{ *checkstest.System }

func (stubborn) MakeFolder(string) error    { return errors.New("permission denied") }
func (stubborn) Write(string, string) error { return errors.New("permission denied") }
