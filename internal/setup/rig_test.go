package setup

import (
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/checks/checkstest"
	"github.com/victorlazari/iroost/internal/profile"
)

var update = flag.Bool("update", false, "write the golden files")

// fakeProfiles stands in for the profiles: which names are taken, what each computer answers a test with.
type fakeProfiles struct {
	taken    map[string]bool
	tests    []TestResult // what the next tests answer, in order; then: reached, everything there
	sessions int
	saveErr  error

	tested []profile.Profile
	saved  []profile.Profile
}

var nameForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func (f *fakeProfiles) Name(name string) (string, string, bool) {
	clean := strings.ReplaceAll(name, "_", "-")
	if !nameForm.MatchString(clean) {
		return clean, "profile name: lowercase letters, digits and dashes", false
	}
	return clean, "", f.taken[clean]
}

func there(names ...string) TestResult {
	t := TestResult{Reached: true}
	for _, n := range names {
		t.Lines = append(t.Lines, TestLine{Name: strings.TrimPrefix(n, "-"), Missing: strings.HasPrefix(n, "-")})
	}
	return t
}

func (f *fakeProfiles) Test(_ context.Context, p profile.Profile) TestResult {
	f.tested = append(f.tested, p)
	if len(f.tests) > 0 {
		t := f.tests[0]
		f.tests = f.tests[1:]
		return t
	}
	return there("tmux", "claude", "agy", "repos", "root")
}

func (f *fakeProfiles) Save(p profile.Profile) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved = append(f.saved, p)
	if f.taken == nil {
		f.taken = map[string]bool{}
	}
	f.taken[p.Name] = true
	return nil
}

func (f *fakeProfiles) Sessions(context.Context, profile.Profile) (int, error) {
	return f.sessions, nil
}

const home = "/Users/ana"

// ana is a Mac with everything: the helper programs, Claude Code, GitHub signed in, Tailscale on.
func ana() *checkstest.System {
	many := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}
	return &checkstest.System{
		Programs: map[string]string{"tmux": "/b/tmux", "git": "/b/git", "claude": "/b/claude", "gh": "/b/gh",
			"brew": "/b/brew", "ssh": "/b/ssh", "tailscale": "/b/tailscale"},
		Outputs: map[string]string{
			"sw_vers -productVersion": "27.2\n", "tmux -V": "tmux 3.8\n", "git --version": "git version 2.50.1\n",
			"/b/claude --version": "2.1.0 (Claude Code)\n", "gh --version": "gh version 2.80.0 (2026-01-01)\n",
			"gh api user -q .login": "ana-silva\n", "/b/tailscale version": "1.90.1\n",
			"/b/tailscale status --json": `{"BackendState":"Running"}`, "hostname -s": "Anas-MacBook\n",
			"gh search prs --author @me --state open --limit 100 --json number -q length": "4\n",
		},
		Env:     map[string]string{"HOME": home, "SHELL": "/bin/zsh"},
		Folders: map[string][]string{home: {"Github", "code", "Desktop"}, home + "/Github": many, home + "/code": {"x", "y", "z"}},
		Files:   map[string]string{home + "/.zshrc": "export EDITOR=vi\n"},
	}
}

// bare is a new Mac: no Homebrew, no helper programs, no assistant, nothing signed in, no usual folder.
func bare() *checkstest.System {
	s := ana()
	s.Programs = map[string]string{"ssh": "/b/ssh"}
	delete(s.Outputs, "gh api user -q .login")
	s.Folders = map[string][]string{home: {"Desktop", "Documents", "Projects-old"}}
	return s
}

const config = home + "/.config/iroost"

// rig is one run of setup against a computer that exists only in the test.
type rig struct {
	t    *testing.T
	sys  *checkstest.System
	prof *fakeProfiles
	o    Outside
	s    *Session
	ran  []string // the effects that ran, by name
}

func newRig(t *testing.T, sys *checkstest.System) *rig {
	t.Helper()
	r := &rig{t: t, sys: sys, prof: &fakeProfiles{sessions: 2}}
	r.o = Outside{System: sys, Profiles: r.prof, Config: config}
	r.restart()
	return r
}

// restart is `iroost setup` typed again: a new session from the saved state.
func (r *rig) restart() {
	file := config + "/setup.state"
	r.s = NewSession(LoadState(r.sys, file), saver(r.sys, file))
	if eff := r.s.Start(); eff != nil {
		r.perform(eff)
	}
}

func (r *rig) perform(eff *Effect) {
	r.ran = append(r.ran, eff.Name)
	var err error
	if eff.Shell != "" {
		err = r.sys.Shell(context.Background(), eff.Shell)
	}
	r.s.Apply(eff.Run(context.Background(), r.o, err))
}

// in types answers, one per screen; "" is Enter.
func (r *rig) in(lines ...string) *rig {
	r.t.Helper()
	for _, line := range lines {
		if eff := r.s.Input(line); eff != nil {
			r.perform(eff)
		}
	}
	return r
}

// at fails unless setup is on the page.
func (r *rig) at(page string) *rig {
	r.t.Helper()
	if r.s.W.Page != page {
		r.t.Fatalf("on page %q, want %q\n%s", r.s.W.Page, page, strings.Join(r.plain(), "\n"))
	}
	return r
}

// plain is the screen as the line-by-line front end prints it.
func (r *rig) plain() []string {
	st := Style{Lines: true}
	sc := r.s.Screen()
	return append(append(Render(sc, st, -1), Controls()...), sc.Prompt(st))
}

// full is the screen as the full-screen front end draws it, in colour.
func (r *rig) full(color bool) []string {
	return newModel(context.Background(), r.o, r.s, color).Frame()
}

// Every screen a test looked at, for the rules that hold on all of them.
var shots = map[string][]string{}

// shot compares the screen, in both front ends, with its golden files.
func (r *rig) shot(name string) *rig {
	r.t.Helper()
	for kind, lines := range map[string][]string{"plain": r.plain(), "tui": r.full(true)} {
		got := strings.Join(lines, "\n") + "\n"
		shots[name+"."+kind] = lines
		file := filepath.Join("testdata", name+"."+kind+".golden")
		if *update {
			if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
				r.t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(file)
		if err != nil {
			r.t.Fatalf("%v (run go test ./internal/setup -update)", err)
		}
		if got != string(want) {
			r.t.Errorf("%s:\n--- got\n%s--- want\n%s", file, got, want)
		}
	}
	// Without colour the full screen is the same words with no escape sequence at all.
	plainFull := strings.Join(r.full(false), "\n")
	if strings.Contains(plainFull, "\x1b") || plainFull != stripSGR(strings.Join(r.full(true), "\n")) {
		r.t.Errorf("%s: NO_COLOR is not the coloured screen without its colours:\n%q", name, plainFull)
	}
	return r
}

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripSGR(s string) string { return sgr.ReplaceAllString(s, "") }

// installs makes the fake computer's terminal commands do what the real ones do: put programs on it.
func installs(s *checkstest.System) {
	s.OnShell = func(command string) error {
		switch {
		case strings.Contains(command, "Homebrew/install"):
			s.Programs["brew"] = "/b/brew"
		case strings.HasPrefix(command, "brew install tmux git"):
			s.Programs["tmux"], s.Programs["git"] = "/b/tmux", "/b/git"
		case command == "curl -fsSL https://claude.ai/install.sh | bash":
			s.Programs["claude"] = "/b/claude"
		case strings.HasPrefix(command, "brew install gh"):
			s.Programs["gh"] = "/b/gh"
			return errors.New("the browser was closed")
		case command == "gh auth login --web":
			s.Outputs["gh api user -q .login"] = "ana-silva\n"
		}
		return nil
	}
}

// drive is the full-screen front end without a terminal: keys in, frames out. Commands run at once, in order.
type drive struct {
	t *testing.T
	m *model
	r *rig
}

func newDrive(t *testing.T, r *rig, color bool) *drive {
	m := newModel(context.Background(), r.o, r.s, color)
	m.exec = func(command string, done func(error) tea.Msg) tea.Cmd {
		return func() tea.Msg { return done(r.sys.Shell(context.Background(), command)) }
	}
	d := &drive{t: t, m: m, r: r}
	d.settle(m.Init())
	return d
}

func (d *drive) settle(cmd tea.Cmd) (quit bool) {
	for cmd != nil {
		msg := cmd()
		if _, ok := msg.(tea.QuitMsg); ok {
			return true
		}
		_, cmd = d.m.Update(msg)
	}
	return false
}

var named = map[string]tea.KeyPressMsg{
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "backspace": {Code: tea.KeyBackspace},
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "space": {Code: tea.KeySpace, Text: " "},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
}

// keys presses keys: a named one ("enter", "up"), or each letter of anything else. It says whether setup ended.
func (d *drive) keys(keys ...string) (quit bool) {
	d.t.Helper()
	for _, k := range keys {
		presses := []tea.KeyPressMsg{named[k]}
		if _, ok := named[k]; !ok {
			presses = nil
			for _, r := range k {
				presses = append(presses, tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		}
		for _, p := range presses {
			_, cmd := d.m.Update(p)
			quit = d.settle(cmd) || quit
		}
	}
	return quit
}

func (d *drive) frame() string { return strings.Join(d.m.Frame(), "\n") }
