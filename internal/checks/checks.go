// Package checks looks at this computer for the setup and for `iroost doctor`: which helper programs are here, how
// a missing one gets installed, whether GitHub knows the person. Both read the same Facts, so the setup's table and
// the doctor's lines never disagree. Everything it asks the computer goes through System.
package checks

import (
	"context"
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
)

// System is the computer iroost runs on.
type System interface {
	OS() string   // darwin or linux
	Arch() string // arm64 or amd64
	Getenv(key string) string
	Look(program string) string // its path; empty when it is not here
	// Out runs a program and returns what it printed. It never needs the terminal.
	Out(ctx context.Context, program string, args ...string) (string, error)
	Exists(path string) bool
	Read(path string) (text string, ok bool)
	Dirs(path string) (names []string, ok bool) // what a folder holds; not ok when it cannot be read
	Write(path, text string) error
	MakeFolder(path string) error
	// Shell runs a command line on the person's terminal: an install, a sign-in. It may ask them things.
	Shell(ctx context.Context, command string) error
}

// Program is a program iroost uses.
type Program struct {
	Name     string
	Version  string
	Why      string // what it does for the person, in a few words
	Found    bool
	Required bool
}

// Installer is how helper programs get onto this computer.
type Installer struct {
	Name   string // Homebrew, apt, dnf, pacman, zypper; empty when iroost knows none here
	Found  bool
	Setup  string // the command that installs the installer itself (Homebrew on a Mac); empty when there is none
	prefix string
}

// Command is the command line that installs programs.
func (in Installer) Command(programs ...string) string {
	return in.prefix + " " + strings.Join(programs, " ")
}

// GitHub is the account iroost lists pull requests for.
type GitHub struct {
	Login string
	// Via: gh (signed in), gh-without-token (signed in, behind a token GitHub refuses), ssh (only an SSH key: public
	// pull requests), hidden (IROOST_PRS=0), or empty: no account found.
	Via string
}

// Facts is what the computer answered.
type Facts struct {
	Computer    string    // "macOS 27, Apple chip"
	Helpers     []Program // what iroost cannot work without
	Claude      Program
	GH          Program
	Tailscale   Program
	TailscaleOn bool // signed in and connected
	Installer   Installer
	GitHub      GitHub
}

// MissingHelpers names the helper programs that are not here.
func (f Facts) MissingHelpers() []string {
	var out []string
	for _, p := range f.Helpers {
		if !p.Found {
			out = append(out, p.Name)
		}
	}
	return out
}

const (
	// ClaudeInstall is Claude Code's official installer.
	ClaudeInstall = "curl -fsSL https://claude.ai/install.sh | bash"
	// GitHubSignIn opens the browser to sign in.
	GitHubSignIn = "gh auth login --web"
	brewSetup    = `/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"`
	tailscaleApp = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
)

// Detect asks the computer everything. It changes nothing.
func Detect(ctx context.Context, s System) Facts {
	f := Facts{Computer: computer(ctx, s), Installer: installer(s), GitHub: FindGitHub(ctx, s)}
	f.Helpers = []Program{
		program(ctx, s, Program{Name: "tmux", Why: "keeps your sessions running", Required: true}, "tmux", 1, "-V"),
		program(ctx, s, Program{Name: "git", Why: "names the branch each session is on", Required: true}, "git", 2, "--version"),
	}
	f.Claude = program(ctx, s, Program{Name: "Claude Code"}, home(s, "claude", ".local/bin/claude"), 0, "--version")
	f.GH = program(ctx, s, Program{Name: "gh", Why: "shows your pull requests"}, "gh", 2, "--version")
	ts := tailscale(s)
	f.Tailscale = program(ctx, s, Program{Name: "Tailscale", Why: "lets you use iroost from your phone"}, ts, 0, "version")
	f.TailscaleOn = f.Tailscale.Found && tailscaleRunning(ctx, s, ts)
	return f
}

// home is a program by its name on PATH, or else in a folder under the person's home.
func home(s System, name, under string) string {
	if p := s.Look(name); p != "" {
		return p
	}
	return s.Getenv("HOME") + "/" + under
}

func tailscale(s System) string {
	if p := s.Look("tailscale"); p != "" {
		return p
	}
	return tailscaleApp
}

// program fills in whether p is here and its version: word number `word` of the first line it prints for arg.
func program(ctx context.Context, s System, p Program, path string, word int, arg string) Program {
	if s.Look(path) == "" {
		return p
	}
	p.Found = true
	out, _ := s.Out(ctx, path, arg)
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if words := strings.Fields(line); word < len(words) {
		p.Version = strings.TrimPrefix(words[word], "v")
	}
	return p
}

func tailscaleRunning(ctx context.Context, s System, path string) bool {
	out, _ := s.Out(ctx, path, "status", "--json")
	var st struct{ BackendState string }
	_ = json.Unmarshal([]byte(out), &st)
	return st.BackendState == "Running"
}

var chips = map[string]map[string]string{
	"darwin": {"arm64": "Apple chip", "amd64": "Intel chip"},
	"linux":  {"arm64": "64-bit ARM", "amd64": "64-bit Intel or AMD"},
}

var prettyName = regexp.MustCompile(`(?m)^PRETTY_NAME="?([^"\n]+)"?$`)

// computer names the system and its processor in words a person would use.
func computer(ctx context.Context, s System) string {
	name := "Linux"
	if s.OS() == "darwin" {
		name = "macOS"
		out, _ := s.Out(ctx, "sw_vers", "-productVersion")
		if major, _, _ := strings.Cut(strings.TrimSpace(out), "."); major != "" {
			name += " " + major
		}
	} else if text, _ := s.Read("/etc/os-release"); prettyName.MatchString(text) {
		name = prettyName.FindStringSubmatch(text)[1]
	}
	return name + ", " + chips[s.OS()][s.Arch()]
}

var linuxInstallers = []Installer{
	{Name: "apt", prefix: "sudo apt-get install -y"}, {Name: "dnf", prefix: "sudo dnf install -y"},
	{Name: "pacman", prefix: "sudo pacman -S --needed --noconfirm"}, {Name: "zypper", prefix: "sudo zypper install -y"},
}

func installer(s System) Installer {
	if s.OS() == "darwin" {
		in := Installer{Name: "Homebrew", prefix: "brew install", Found: s.Look("brew") != ""}
		if !in.Found {
			in.Setup = brewSetup
		}
		return in
	}
	for _, in := range linuxInstallers {
		program, _, _ := strings.Cut(strings.TrimPrefix(in.prefix, "sudo "), " ")
		if s.Look(program) != "" {
			in.Found = true
			return in
		}
	}
	return Installer{}
}

var sshGreeting = regexp.MustCompile(`(?m)^Hi ([^!]+)!`)

// FindGitHub finds the account the way the panel does: gh; gh without the tokens of the shell, when GitHub refuses
// them; then the SSH key, which shows public pull requests only.
func FindGitHub(ctx context.Context, s System) GitHub {
	if s.Getenv("IROOST_PRS") == "0" {
		return GitHub{Via: "hidden"}
	}
	if s.Look("gh") != "" {
		if login, err := s.Out(ctx, "gh", "api", "user", "-q", ".login"); err == nil {
			return GitHub{Login: strings.TrimSpace(login), Via: "gh"}
		}
		if s.Getenv("GITHUB_TOKEN")+s.Getenv("GH_TOKEN") != "" {
			if login, err := s.Out(ctx, "env", "GITHUB_TOKEN=", "GH_TOKEN=", "gh", "api", "user", "-q", ".login"); err == nil {
				return GitHub{Login: strings.TrimSpace(login), Via: "gh-without-token"}
			}
		}
	}
	// GitHub answers an SSH sign-in with a greeting and a failing exit code: only the greeting counts.
	hi, _ := s.Out(ctx, "ssh", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "git@github.com")
	if m := sshGreeting.FindStringSubmatch(hi); m != nil {
		return GitHub{Login: m[1], Via: "ssh"}
	}
	return GitHub{}
}

// OpenPullRequests counts the person's open pull requests, 0 when gh cannot say.
func OpenPullRequests(ctx context.Context, s System) int {
	out, _ := s.Out(ctx, "gh", "search", "prs", "--author", "@me", "--state", "open", "--limit", "100", "--json", "number", "-q", "length")
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n
}

// shell is a fix that runs one command line on the person's terminal.
func shell(s System, what, command string) *check.Fix {
	return &check.Fix{What: what, Shows: []string{command},
		Do: func(ctx context.Context, _ io.Writer) error { return s.Shell(ctx, command) }}
}

// install is how to get a program: the hint, and the fix when this computer has a way to install programs.
func install(s System, in Installer, name string) (hint string, fix *check.Fix) {
	switch {
	case in.Found:
		return "install it with: " + in.Command(name), shell(s, "install "+name, in.Command(name))
	case in.Setup != "":
		return "install Homebrew first (https://brew.sh), then: " + in.Command(name), nil
	}
	return "install " + name + " with your system's package manager", nil
}

// optional is a line for a program iroost works without.
func optional(p Program, without string) check.Result {
	if p.Found {
		return check.Result{Status: check.OK, Text: strings.TrimSpace(p.Name + " " + p.Version)}
	}
	return check.Result{Status: check.Info, Text: p.Name + " is not on this computer: " + without}
}

const ghosttyBind = "keybind = performable:ctrl+c=copy_to_clipboard"

// ghostty: on a Mac, iroost opens as a split of Ghostty when it is there; its Ctrl+C can copy a selection.
func ghostty(s System) []check.Result {
	if !s.Exists("/Applications/Ghostty.app") {
		return []check.Result{{Status: check.Info, Text: "Ghostty is not on this computer: iroost opens as a tmux layout in your terminal"}}
	}
	mine := s.Getenv("HOME") + "/Library/Application Support/com.mitchellh.ghostty/config.ghostty"
	for _, path := range []string{mine, s.Getenv("HOME") + "/.config/ghostty/config", s.Getenv("HOME") + "/.config/ghostty/config.ghostty"} {
		if text, _ := s.Read(path); strings.Contains(text, "performable:ctrl+c=copy_to_clipboard") {
			return []check.Result{{Status: check.OK, Text: "Ghostty"}, {Status: check.OK, Text: "Ghostty: Ctrl+C copies what you selected"}}
		}
	}
	fix := &check.Fix{What: "make Ctrl+C copy in Ghostty", Changes: true,
		Shows: []string{"add this line to " + mine + ":", "    " + ghosttyBind},
		Do: func(context.Context, io.Writer) error {
			text, _ := s.Read(mine)
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			return s.Write(mine, text+ghosttyBind+"\n")
		}}
	return []check.Result{{Status: check.OK, Text: "Ghostty"}, {Status: check.Missing, Fix: fix,
		Text: "Ghostty: Ctrl+C does not copy what you selected yet", Hint: "iroost doctor --fix adds one line to Ghostty's settings"}}
}

// Computer is the doctor's "this computer": the helper programs, the assistants, the terminal.
func Computer(s System) func(*cli.Env) []check.Result {
	return func(*cli.Env) []check.Result {
		ctx := context.Background()
		f := Detect(ctx, s)
		out := []check.Result{{Status: check.OK, Text: f.Computer}}
		for _, p := range f.Helpers {
			r := check.Result{Status: check.OK, Text: p.Name + " " + p.Version + ": " + p.Why}
			if !p.Found {
				r = check.Result{Status: check.Problem, Text: p.Name + " is not on this computer: it " + p.Why}
				r.Hint, r.Fix = install(s, f.Installer, p.Name)
			}
			out = append(out, r)
		}
		ssh := optional(Program{Name: "ssh", Found: s.Look("ssh") != ""}, "iroost cannot reach other computers without it")
		if ssh.Status == check.OK {
			ssh.Text = "ssh: reaches your other computers"
		}
		claude := optional(f.Claude, "")
		if !f.Claude.Found {
			claude = check.Result{Status: check.Missing, Text: "Claude Code is not on this computer",
				Hint: "install it with: " + ClaudeInstall, Fix: shell(s, "install Claude Code", ClaudeInstall)}
		}
		agy := program(ctx, s, Program{Name: "agy"}, home(s, "agy", ".local/bin/agy"), 1, "--version")
		oc := program(ctx, s, Program{Name: "opencode"}, home(s, "opencode", ".opencode/bin/opencode"), 0, "--version")
		opencode := optional(oc, "opencode sessions cannot be started here")
		if !oc.Found {
			opencode.Hint = "brew install sst/tap/opencode, or see opencode.ai"
		}
		out = append(out, ssh, claude, optional(agy, "agy sessions cannot be started here"), opencode)
		if s.OS() == "darwin" {
			out = append(out, ghostty(s)...)
		}
		return out
	}
}

// GitHubLines is the doctor's "github": the account the pull requests are listed for.
func GitHubLines(s System) func(*cli.Env) []check.Result {
	return func(*cli.Env) []check.Result {
		g := FindGitHub(context.Background(), s)
		switch g.Via {
		case "hidden":
			return []check.Result{{Status: check.Info, Text: "pull requests are hidden (IROOST_PRS=0)"}}
		case "gh":
			return []check.Result{{Status: check.OK, Text: "signed in to GitHub as " + g.Login}}
		case "gh-without-token":
			return []check.Result{{Status: check.OK,
				Text: "signed in to GitHub as " + g.Login + " (iroost skips the GITHUB_TOKEN or GH_TOKEN that GitHub refuses)",
				Hint: "remove the old token from your shell's startup file; in tmux: tmux set-environment -g -u GITHUB_TOKEN"}}
		case "ssh":
			return []check.Result{{Status: check.OK, Text: "your SSH key belongs to " + g.Login + " on GitHub (public pull requests only)",
				Hint: "for every pull request, with checks and reviews: " + GitHubSignIn}}
		}
		r := check.Result{Status: check.Problem, Text: "iroost found no GitHub account, so it cannot list your pull requests",
			Hint: "sign in with: " + GitHubSignIn, Fix: shell(s, "sign in to GitHub", GitHubSignIn)}
		if in := installer(s); s.Look("gh") == "" && in.Found {
			command := in.Command("gh") + " && " + GitHubSignIn
			r.Hint, r.Fix = "install GitHub's tool and sign in: "+command, shell(s, "install GitHub's tool and sign in", command)
		}
		return []check.Result{r}
	}
}
