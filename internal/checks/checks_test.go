package checks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/checks/checkstest"
)

// mac is a Mac with everything iroost uses.
func mac() *checkstest.System {
	return &checkstest.System{
		Programs: map[string]string{"tmux": "/b/tmux", "git": "/b/git", "claude": "/b/claude", "gh": "/b/gh",
			"brew": "/b/brew", "ssh": "/b/ssh", "tailscale": "/b/tailscale"},
		Outputs: map[string]string{
			"sw_vers -productVersion": "27.2\n", "tmux -V": "tmux 3.8\n", "git --version": "git version 2.50.1\n",
			"/b/claude --version": "2.1.0 (Claude Code)\n", "gh --version": "gh version 2.80.0 (2026-01-01)\nhttps://x\n",
			"gh api user -q .login": "ana-silva\n", "/b/tailscale version": "1.90.1\n  tailscale commit: x\n",
			"/b/tailscale status --json": `{"BackendState":"Running"}`,
			"gh search prs --author @me --state open --limit 100 --json number -q length": "4\n",
		},
		Env:     map[string]string{"HOME": "/Users/ana"},
		Folders: map[string][]string{"/Applications/Ghostty.app": {}},
		Files: map[string]string{"/Users/ana/Library/Application Support/com.mitchellh.ghostty/config.ghostty": "font-size = 14\n" +
			"keybind = performable:ctrl+c=copy_to_clipboard\n"},
	}
}

func TestDetectReadsTheComputerAndItsPrograms(t *testing.T) {
	f := Detect(context.Background(), mac())
	if f.Computer != "macOS 27, Apple chip" {
		t.Errorf("computer = %q", f.Computer)
	}
	want := []Program{
		{Name: "tmux", Version: "3.8", Why: "keeps your sessions running", Found: true, Required: true},
		{Name: "git", Version: "2.50.1", Why: "names the branch each session is on", Found: true, Required: true},
	}
	for i, p := range f.Helpers {
		if p != want[i] {
			t.Errorf("helper %d = %+v, want %+v", i, p, want[i])
		}
	}
	if !f.Claude.Found || f.Claude.Version != "2.1.0" || !f.GH.Found || f.GH.Version != "2.80.0" {
		t.Errorf("claude %+v, gh %+v", f.Claude, f.GH)
	}
	if !f.Tailscale.Found || f.Tailscale.Version != "1.90.1" || !f.TailscaleOn {
		t.Errorf("tailscale %+v on %v", f.Tailscale, f.TailscaleOn)
	}
	if f.GitHub.Login != "ana-silva" || f.GitHub.Via != "gh" {
		t.Errorf("github %+v", f.GitHub)
	}
	if len(f.MissingHelpers()) != 0 {
		t.Errorf("missing %v", f.MissingHelpers())
	}
}

func TestTheComputerIsNamedInPlainWords(t *testing.T) {
	intel := mac()
	intel.GOARCH = "amd64"
	if got := Detect(context.Background(), intel).Computer; got != "macOS 27, Intel chip" {
		t.Errorf("intel mac = %q", got)
	}
	linux := &checkstest.System{GOOS: "linux", GOARCH: "amd64", Files: map[string]string{"/etc/os-release": "NAME=x\nPRETTY_NAME=\"Ubuntu 26.04 LTS\"\n"}}
	if got := Detect(context.Background(), linux).Computer; got != "Ubuntu 26.04 LTS, 64-bit Intel or AMD" {
		t.Errorf("linux = %q", got)
	}
	arm := &checkstest.System{GOOS: "linux", GOARCH: "arm64"}
	if got := Detect(context.Background(), arm).Computer; got != "Linux, 64-bit ARM" {
		t.Errorf("linux without a name = %q", got)
	}
	old := mac()
	delete(old.Outputs, "sw_vers -productVersion")
	if got := Detect(context.Background(), old).Computer; got != "macOS, Apple chip" {
		t.Errorf("mac that does not say its version = %q", got)
	}
}

func TestAMissingHelperIsInstalledTheWayThisComputerInstallsPrograms(t *testing.T) {
	s := mac()
	delete(s.Programs, "tmux")
	delete(s.Programs, "git")
	f := Detect(context.Background(), s)
	if got := strings.Join(f.MissingHelpers(), " "); got != "tmux git" {
		t.Fatalf("missing = %q", got)
	}
	if !f.Installer.Found || f.Installer.Name != "Homebrew" || f.Installer.Command("tmux", "git") != "brew install tmux git" {
		t.Errorf("installer %+v: %s", f.Installer, f.Installer.Command("tmux", "git"))
	}
	delete(s.Programs, "brew")
	f = Detect(context.Background(), s)
	if f.Installer.Found || f.Installer.Name != "Homebrew" || !strings.Contains(f.Installer.Setup, "Homebrew/install/HEAD/install.sh") {
		t.Errorf("a Mac without Homebrew: %+v", f.Installer)
	}
	for program, want := range map[string]string{
		"apt-get": "sudo apt-get install -y tmux", "dnf": "sudo dnf install -y tmux",
		"pacman": "sudo pacman -S --needed --noconfirm tmux", "zypper": "sudo zypper install -y tmux",
	} {
		linux := &checkstest.System{GOOS: "linux", Programs: map[string]string{program: "/usr/bin/" + program}}
		in := Detect(context.Background(), linux).Installer
		if !in.Found || in.Command("tmux") != want || in.Setup != "" {
			t.Errorf("%s: %+v gives %q, want %q", program, in, in.Command("tmux"), want)
		}
	}
	bare := Detect(context.Background(), &checkstest.System{GOOS: "linux"}).Installer
	if bare.Found || bare.Setup != "" || bare.Name != "" {
		t.Errorf("a Linux with no package manager iroost knows: %+v", bare)
	}
}

func TestTailscaleIsFoundInTheMacAppToo(t *testing.T) {
	s := mac()
	delete(s.Programs, "tailscale")
	app := "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
	s.Files[app] = ""
	s.Outputs[app+" version"] = "1.2.3\n"
	s.Outputs[app+" status --json"] = `{"BackendState":"Stopped"}`
	f := Detect(context.Background(), s)
	if !f.Tailscale.Found || f.Tailscale.Version != "1.2.3" || f.TailscaleOn {
		t.Errorf("tailscale %+v on %v", f.Tailscale, f.TailscaleOn)
	}
	delete(s.Files, app)
	if f := Detect(context.Background(), s); f.Tailscale.Found || f.TailscaleOn {
		t.Errorf("no Tailscale: %+v", f.Tailscale)
	}
}

func TestClaudeCodeIsFoundInItsOwnFolderToo(t *testing.T) {
	s := mac()
	delete(s.Programs, "claude")
	s.Files["/Users/ana/.local/bin/claude"] = ""
	s.Outputs["/Users/ana/.local/bin/claude --version"] = "2.2.0 (Claude Code)"
	if c := Detect(context.Background(), s).Claude; !c.Found || c.Version != "2.2.0" {
		t.Errorf("claude = %+v", c)
	}
}

func TestGitHubAccountIsFoundTheWaysThePanelFindsIt(t *testing.T) {
	ctx := context.Background()
	signedOut := func() *checkstest.System {
		s := mac()
		delete(s.Outputs, "gh api user -q .login")
		return s
	}
	s := signedOut()
	if g := FindGitHub(ctx, s); g.Via != "" || g.Login != "" {
		t.Errorf("signed out: %+v", g)
	}
	// A token in the shell that GitHub refuses hides a good gh sign-in.
	s = signedOut()
	s.Env["GITHUB_TOKEN"] = "old"
	s.Outputs["env GITHUB_TOKEN= GH_TOKEN= gh api user -q .login"] = "ana-silva"
	if g := FindGitHub(ctx, s); g.Via != "gh-without-token" || g.Login != "ana-silva" {
		t.Errorf("a refused token: %+v", g)
	}
	// No token set: the second question is not asked.
	s = signedOut()
	FindGitHub(ctx, s)
	for _, asked := range s.Asked {
		if strings.HasPrefix(asked, "env ") {
			t.Errorf("asked %q with no token in the shell", asked)
		}
	}
	s = signedOut()
	s.Outputs["ssh -T -o BatchMode=yes -o ConnectTimeout=5 git@github.com"] = "Hi ana-silva! You've successfully authenticated, but GitHub does not provide shell access.\n"
	if g := FindGitHub(ctx, s); g.Via != "ssh" || g.Login != "ana-silva" {
		t.Errorf("only an SSH key: %+v", g)
	}
	s = mac()
	s.Env["IROOST_PRS"] = "0"
	if g := FindGitHub(ctx, s); g.Via != "hidden" {
		t.Errorf("IROOST_PRS=0: %+v", g)
	}
	if n := OpenPullRequests(ctx, mac()); n != 4 {
		t.Errorf("open pull requests = %d", n)
	}
	if n := OpenPullRequests(ctx, signedOut2()); n != 0 {
		t.Errorf("gh that cannot say: %d", n)
	}
}

func signedOut2() *checkstest.System {
	s := mac()
	delete(s.Outputs, "gh search prs --author @me --state open --limit 100 --json number -q length")
	return s
}

func texts(rs []check.Result) string {
	var b strings.Builder
	for _, r := range rs {
		b.WriteString([]string{"✓", "·", "·", "✗"}[r.Status] + " " + r.Text)
		if r.Hint != "" {
			b.WriteString(" → " + r.Hint)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func TestComputerLinesWhenEverythingIsHere(t *testing.T) {
	s := mac()
	s.Programs["agy"] = "/b/agy"
	s.Outputs["/b/agy --version"] = "agy v1.4.0"
	got := texts(Computer(s)(nil))
	want := `✓ macOS 27, Apple chip
✓ tmux 3.8: keeps your sessions running
✓ git 2.50.1: names the branch each session is on
✓ ssh: reaches your other computers
✓ Claude Code 2.1.0
✓ agy 1.4.0
· opencode is not on this computer: opencode sessions cannot be started here → brew install sst/tap/opencode, or see opencode.ai
✓ Ghostty
✓ Ghostty: Ctrl+C copies what you selected
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestComputerLinesSayWhatIsMissingAndOfferTheFix(t *testing.T) {
	s := mac()
	for _, p := range []string{"tmux", "claude", "ssh"} {
		delete(s.Programs, p)
	}
	s.Files["/Users/ana/Library/Application Support/com.mitchellh.ghostty/config.ghostty"] = "font-size = 14"
	rs := Computer(s)(nil)
	got := texts(rs)
	for _, want := range []string{
		"✗ tmux is not on this computer: it keeps your sessions running → install it with: brew install tmux\n",
		"· ssh is not on this computer: iroost cannot reach other computers without it\n",
		"· Claude Code is not on this computer → install it with: curl -fsSL https://claude.ai/install.sh | bash\n",
		"· agy is not on this computer: agy sessions cannot be started here\n",
		"· Ghostty: Ctrl+C does not copy what you selected yet → iroost doctor --fix adds one line to Ghostty's settings\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no line %q in:\n%s", want, got)
		}
	}
	fixes := map[string]*check.Fix{}
	for _, r := range rs {
		if r.Fix != nil {
			fixes[r.Fix.What] = r.Fix
		}
	}
	tmux, claude, ghostty := fixes["install tmux"], fixes["install Claude Code"], fixes["make Ctrl+C copy in Ghostty"]
	if tmux == nil || claude == nil || ghostty == nil || len(fixes) != 3 {
		t.Fatalf("fixes = %v", fixes)
	}
	if tmux.Changes || strings.Join(tmux.Shows, "|") != "brew install tmux" {
		t.Errorf("tmux fix %+v", tmux)
	}
	if len(s.Shells) != 0 || len(s.Writes) != 0 {
		t.Fatalf("something ran before a yes: %v %v", s.Shells, s.Writes)
	}
	if err := tmux.Do(context.Background(), nil); err != nil || strings.Join(s.Shells, "|") != "brew install tmux" {
		t.Errorf("tmux fix ran %v, err %v", s.Shells, err)
	}
	if err := claude.Do(context.Background(), nil); err != nil || s.Shells[1] != "curl -fsSL https://claude.ai/install.sh | bash" {
		t.Errorf("claude fix ran %v, err %v", s.Shells, err)
	}
	path := "/Users/ana/Library/Application Support/com.mitchellh.ghostty/config.ghostty"
	if !ghostty.Changes || !strings.Contains(strings.Join(ghostty.Shows, "\n"), path) {
		t.Errorf("the Ghostty fix changes a file of the person's and must name it: %+v", ghostty)
	}
	if err := ghostty.Do(context.Background(), nil); err != nil || s.Files[path] != "font-size = 14\nkeybind = performable:ctrl+c=copy_to_clipboard\n" {
		t.Errorf("ghostty settings = %q, err %v", s.Files[path], err)
	}
}

func TestAFixThatFailsSaysSo(t *testing.T) {
	s := mac()
	delete(s.Programs, "git")
	s.OnShell = func(string) error { return errors.New("no network") }
	for _, r := range Computer(s)(nil) {
		if r.Fix != nil && r.Fix.Do(context.Background(), nil) == nil {
			t.Errorf("%s: a failed install reported no error", r.Fix.What)
		}
	}
}

func TestWithoutAWayToInstallTheLineOnlyNamesTheProgram(t *testing.T) {
	s := &checkstest.System{GOOS: "linux"}
	rs := Computer(s)(nil)
	got := texts(rs)
	if !strings.Contains(got, "✗ tmux is not on this computer: it keeps your sessions running → install tmux with your system's package manager\n") {
		t.Errorf("got:\n%s", got)
	}
	if strings.Contains(got, "Ghostty") {
		t.Errorf("Ghostty is a Mac matter:\n%s", got)
	}
	for _, r := range rs {
		if r.Fix != nil && r.Fix.What != "install Claude Code" {
			t.Errorf("a fix with no package manager: %+v", r.Fix)
		}
	}
	mac := mac()
	delete(mac.Programs, "brew")
	delete(mac.Programs, "git")
	if got := texts(Computer(mac)(nil)); !strings.Contains(got, "→ install Homebrew first (https://brew.sh), then: brew install git\n") {
		t.Errorf("a Mac without Homebrew:\n%s", got)
	}
	delete(mac.Folders, "/Applications/Ghostty.app")
	if got := texts(Computer(mac)(nil)); !strings.Contains(got, "· Ghostty is not on this computer: iroost opens as a tmux layout in your terminal\n") {
		t.Errorf("no Ghostty:\n%s", got)
	}
}

func TestGitHubLines(t *testing.T) {
	s := mac()
	if got := texts(GitHubLines(s)(nil)); got != "✓ signed in to GitHub as ana-silva\n" {
		t.Errorf("signed in: %q", got)
	}
	s.Env["IROOST_PRS"] = "0"
	if got := texts(GitHubLines(s)(nil)); got != "· pull requests are hidden (IROOST_PRS=0)\n" {
		t.Errorf("hidden: %q", got)
	}
	s = mac()
	delete(s.Outputs, "gh api user -q .login")
	rs := GitHubLines(s)(nil)
	if got := texts(rs); got != "✗ iroost found no GitHub account, so it cannot list your pull requests → sign in with: gh auth login --web\n" {
		t.Errorf("signed out: %q", got)
	}
	if rs[0].Fix == nil || rs[0].Fix.Shows[0] != "gh auth login --web" {
		t.Fatalf("no sign-in fix: %+v", rs[0])
	}
	_ = rs[0].Fix.Do(context.Background(), nil)
	if strings.Join(s.Shells, "|") != "gh auth login --web" {
		t.Errorf("ran %v", s.Shells)
	}
	delete(s.Programs, "gh")
	rs = GitHubLines(s)(nil)
	if got := texts(rs); got != "✗ iroost found no GitHub account, so it cannot list your pull requests → install GitHub's tool and sign in: brew install gh && gh auth login --web\n" {
		t.Errorf("no gh: %q", got)
	}
	_ = rs[0].Fix.Do(context.Background(), nil)
	if s.Shells[len(s.Shells)-1] != "brew install gh && gh auth login --web" {
		t.Errorf("ran %v", s.Shells)
	}
	s.Outputs["ssh -T -o BatchMode=yes -o ConnectTimeout=5 git@github.com"] = "Hi ana! You've"
	if got := texts(GitHubLines(s)(nil)); got != "✓ your SSH key belongs to ana on GitHub (public pull requests only) → for every pull request, with checks and reviews: gh auth login --web\n" {
		t.Errorf("ssh only: %q", got)
	}
	s = mac()
	delete(s.Outputs, "gh api user -q .login")
	s.Env["GH_TOKEN"] = "old"
	s.Outputs["env GITHUB_TOKEN= GH_TOKEN= gh api user -q .login"] = "ana"
	want := "✓ signed in to GitHub as ana (iroost skips the GITHUB_TOKEN or GH_TOKEN that GitHub refuses) → remove the old token from your shell's startup file; in tmux: tmux set-environment -g -u GITHUB_TOKEN\n"
	if got := texts(GitHubLines(s)(nil)); got != want {
		t.Errorf("refused token: %q", got)
	}
}
