// Package setup is `iroost setup`: the guided setup, one question per screen. It is one state machine (Wizard: a
// page, the answers so far, what the computer said) with two front ends over it, a full-screen one and a
// line-by-line one. A page's answer gives the next Wizard and, when something outside has to happen, an Effect; the
// front end runs the Effect and hands its result back. Nothing here touches the computer except through Outside.
package setup

import (
	"context"
	"strconv"
	"strings"

	"github.com/victorlazari/iroost/internal/checks"
	"github.com/victorlazari/iroost/internal/profile"
)

// Profiles is what setup needs of the profiles: a profile is one computer whose sessions iroost lists.
type Profiles interface {
	// Name cleans a name a person typed (a _ becomes a dash). why is what is wrong with it, empty when nothing;
	// exists says a profile has that name already.
	Name(name string) (clean, why string, exists bool)
	// Test reaches the profile's computer and looks for what iroost needs there. It saves nothing.
	Test(ctx context.Context, p profile.Profile) TestResult
	// Save writes the profile, replacing one of the same name.
	Save(p profile.Profile) error
	// Sessions counts the sessions running in the profile's projects folder.
	Sessions(ctx context.Context, p profile.Profile) (int, error)
}

// TestResult is what a profile's computer answered.
type TestResult struct {
	Reached     bool
	UnknownHost bool   // SSH has never talked to this host: its key is not known yet
	Why         string // not reached: what the connection said, one line
	Lines       []TestLine
}

// TestLine is one thing looked for on the computer. Name is tmux, claude or repos; other names are not shown.
type TestLine struct {
	Name    string
	Missing bool
}

// Outside is everything outside the wizard, for one run.
type Outside struct {
	System   checks.System
	Profiles Profiles
	Config   string // iroost's own folder: settings.conf, pokemon, setup.state
}

// Other is another computer being added.
type Other struct {
	Address string // user@host
	Key     string // the key file's path; empty: none
	Folder  string // its projects folder, as typed: a ~ is its own home
	Name    string
	Saved   bool
}

// Answers is what the person said so far. It is what setup.state keeps.
type Answers struct {
	Folder        string
	Name          string
	LocalSaved    bool
	ClaudeSkipped bool
	ClaudeNew     bool   // installed during this setup: the last screen reminds them to sign in
	GitHub        string // the login connected; empty: not connected
	Other         Other
	Extras        *Extras // nil: not answered yet
}

// Extras are the three small things of step 8.
type Extras struct{ Sound, Start, Pictures bool }

// Folder is a folder that may hold the person's projects.
type Folder struct {
	Path  string
	Count int // folders inside
}

// Local is what setup found on this computer besides its programs.
type Local struct {
	Home       string
	Candidates []Folder
	Host       string // this computer's name, as a profile name
	RC         string // the shell's startup file; empty: a shell setup does not know
	HookLines  int    // the lines of iroost's block in RC; 0: none
	Extras     Extras // how the three small things are now
	PRs        int    // open pull requests, when GitHub is connected
	SSH        bool   // this computer can connect to others
}

// Shown is what the last Effect found, for the screen after it.
type Shown struct {
	Test        TestResult
	Sessions    int
	Err         string
	Fingerprint string
	HostKey     string // the known_hosts line to add after a yes
	Near        string // the folder the person may have meant
	Typed       string // the folder they typed
	Info        string // one sentence about what just happened
	Ticks       []bool // step 8's boxes while they are being ticked
}

// Wizard is the whole state: where the person is, what they said, what the computer said.
type Wizard struct {
	Page string
	A    Answers
	F    checks.Facts
	L    Local
	T    Shown
}

// Update is what an Effect found, as a change to the Wizard.
type Update func(Wizard) Wizard

// Effect is something that has to happen outside before the next screen.
type Effect struct {
	Name  string // for the tests: what it is
	Doing string // the one line shown while it runs
	// Shell, when set, is a command line run first on the person's own terminal (an install, a sign-in).
	Shell string
	// Run does the rest. shellErr is how Shell ended.
	Run func(ctx context.Context, o Outside, shellErr error) Update
}

// Answer is what the person answered on a screen.
type Answer struct {
	Choice int // Choice: the option, from 0
	Text   string
}

// page is one screen and what its answer leads to.
type page struct {
	step   int
	resume string // where `iroost setup` picks up after a quit here; empty: this page
	screen func(Wizard) Screen
	next   func(Wizard, Answer) (Wizard, *Effect)
}

// Session is one run of setup: the Wizard, the screens behind it for `b`, and what the person asked of setup itself.
type Session struct {
	W    Wizard
	Quit bool // q: stop here and keep the progress
	Done bool // the last screen was answered
	Open bool // ... with "Open it now"

	back []Wizard
	help bool
	note string
	save func(page string, a Answers)
}

// NewSession starts at the welcome, or where a saved state stopped. save is called after every step.
func NewSession(saved State, save func(page string, a Answers)) *Session {
	w := Wizard{Page: "welcome", A: saved.Answers}
	if _, ok := pages[saved.Page]; ok {
		w.Page = saved.Page
	}
	return &Session{W: w, save: save}
}

// Start is what has to happen before the first screen: when setup picks up where it stopped, a look at the computer.
func (s *Session) Start() *Effect {
	if s.W.Page == "welcome" {
		return nil
	}
	return detect(s.W.Page)
}

// Step is the step the person is on, 1 to 9.
func (s *Session) Step() int { return pages[s.W.Page].step }

// Screen is what to show now.
func (s *Session) Screen() Screen {
	sc := pages[s.W.Page].screen(s.W)
	sc.Step = s.Step()
	if s.help {
		help := sc.Help
		if len(help) == 0 {
			help = []Line{{Plain, "This screen shows what the last step did. Press Enter to go on."}}
		}
		return Screen{Step: sc.Step, Body: append([]Line{{Bold, "What is this?"}, {}}, help...)}
	}
	if sc.Kind == Ticks && s.W.T.Ticks != nil {
		for i := range sc.Ticks {
			sc.Ticks[i].On = s.W.T.Ticks[i]
		}
	}
	sc.Note = s.note
	return sc
}

// Input is one answer: a line the person typed, or what a key stands for. b goes back, q quits, ? explains; an
// empty line is the suggested answer. It returns what has to happen before the next screen, if anything.
func (s *Session) Input(line string) *Effect {
	line = strings.TrimSpace(line)
	note := s.note
	s.note = ""
	if s.help {
		s.help = false
		s.note = note
		return nil
	}
	switch line {
	case "?":
		s.help = true
		s.note = note
		return nil
	case "q":
		s.Quit = true
		return nil
	case "b":
		if len(s.back) == 0 {
			s.note = "This is the first screen: there is nothing to go back to."
			return nil
		}
		s.W, s.back = s.back[len(s.back)-1], s.back[:len(s.back)-1]
		s.saved()
		return nil
	}
	sc := pages[s.W.Page].screen(s.W)
	a, ok := s.parse(sc, line)
	if !ok {
		return nil
	}
	before := s.W
	w, eff := pages[s.W.Page].next(s.W, a)
	s.note, w.T.Info = w.T.Info, ""
	if w.Page == before.Page && eff == nil {
		s.W = w // the same question again: its note says why
		return nil
	}
	s.back = append(s.back, before)
	s.W = w
	s.finish()
	return eff
}

// number reads line as one of n numbered things, from 0. Not ok: it is none of them, and note says so.
func (s *Session) number(line string, n int) (int, bool) {
	i, err := strconv.Atoi(line)
	if err != nil || i < 1 || i > n {
		s.note = "Please type a number from 1 to " + strconv.Itoa(n) + ", or press Enter."
		return 0, false
	}
	return i - 1, true
}

// typed is the answer to a Text screen: the line, or what Enter takes.
func (s *Session) typed(sc Screen, line string) (Answer, bool) {
	if line == "" {
		line = sc.Default
	}
	if line == "" {
		s.note = "Please type an answer, then press Enter."
		return Answer{}, false
	}
	return Answer{Text: line}, true
}

// parse reads line as an answer to sc. Not ok: the answer was no answer, and note says so, or a box was ticked.
func (s *Session) parse(sc Screen, line string) (Answer, bool) {
	switch {
	case sc.Kind == Text:
		return s.typed(sc, line)
	case line == "" && sc.Kind == Choice:
		return Answer{Choice: sc.Suggested}, true
	case line == "" || sc.Kind == Info:
		return Answer{}, true
	case sc.Kind == Choice:
		n, ok := s.number(line, len(sc.Options))
		return Answer{Choice: n}, ok
	}
	if n, ok := s.number(line, len(sc.Ticks)); ok {
		ticks := make([]bool, len(sc.Ticks))
		for i, t := range s.Screen().Ticks {
			ticks[i] = t.On != (i == n)
		}
		s.W.T.Ticks = ticks
	}
	return Answer{}, false
}

// Apply is an Effect's result.
func (s *Session) Apply(u Update) {
	s.W = u(s.W)
	s.note, s.W.T.Info = s.W.T.Info, ""
	s.finish()
}

func (s *Session) finish() {
	switch s.W.Page {
	case "end-open":
		s.Done, s.Open = true, true
	case "end":
		s.Done = true
	}
	s.saved()
}

func (s *Session) saved() {
	if s.save == nil {
		return
	}
	if s.Done {
		s.save("", Answers{}) // nothing is left to pick up
		return
	}
	p := pages[s.W.Page]
	if p.resume != "" {
		s.save(p.resume, s.W.A)
		return
	}
	s.save(s.W.Page, s.W.A)
}

// StoppedText is what quitting part way prints.
func (s *Session) StoppedText() string {
	return "Setup stopped at step " + strconv.Itoa(s.Step()) + " of " + strconv.Itoa(Steps) + ". Nothing is half-done.\n" +
		"To carry on from here, type:   iroost setup\n"
}
