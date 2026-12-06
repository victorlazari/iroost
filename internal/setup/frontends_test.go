package setup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/checks"
	"github.com/victorlazari/iroost/internal/checks/checkstest"
	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

// golden compares text with a golden file of its own.
func golden(t *testing.T, name, got string) {
	t.Helper()
	file := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/setup -update)", err)
	}
	if got != string(want) {
		t.Errorf("%s:\n--- got\n%s--- want\n%s", file, got, want)
	}
}

// setup runs `iroost setup` as a person would, with what they type, on a computer of the test's.
func setup(t *testing.T, sys *checkstest.System, prof *fakeProfiles, typed string, args ...string) (out string, code int, opened bool) {
	t.Helper()
	var b bytes.Buffer
	e := &cli.Env{Stdin: strings.NewReader(typed), Stdout: &b, Stderr: &b, Getenv: func(k string) string { return sys.Env[k] },
		Paths: profile.Paths{Config: config}}
	d := Deps{System: func(*cli.Env) checks.System { return sys }, Profiles: func(*cli.Env) Profiles { return prof },
		Open: func(*cli.Env, []string) int { opened = true; return 7 }}
	code = Verbs(d)["setup"](e, args)
	return b.String(), code, opened
}

func TestTheLineByLineSetupFromWelcomeToDone(t *testing.T) {
	sys := ana()
	delete(sys.Programs, "claude")
	installs(sys)
	prof := &fakeProfiles{sessions: 2}
	// Enter, Enter, install Claude Code, Enter, folder 2, a name, yes, Enter, Enter, no other computer, untick the
	// pictures, Enter, yes to the startup file, Enter, finish.
	out, code, opened := setup(t, sys, prof, "\n\n1\n\n2\nmacbook\n\n\n\n\n3\n\n1\n\n2\n", "--plain")
	golden(t, "plain-whole-run", out)
	if code != 0 || opened {
		t.Fatalf("code %d, opened %v", code, opened)
	}
	if strings.Contains(out, "\x1b") {
		t.Fatal("the line-by-line setup printed an escape sequence")
	}
	for i, line := range strings.Split(out, "\n") {
		if n := len([]rune(line)); n > Width {
			t.Errorf("line %d is %d columns: %q", i+1, n, line)
		}
	}
	if len(prof.saved) != 1 || prof.saved[0].Name != "macbook" || prof.saved[0].Repos != home+"/code" {
		t.Fatalf("saved %+v", prof.saved)
	}
	if sys.Files[config+"/pokemon"] != "off\n" || !strings.HasSuffix(sys.Files[home+"/.zshrc"], hookBlock) {
		t.Fatalf("pokemon %q, startup file %q", sys.Files[config+"/pokemon"], sys.Files[home+"/.zshrc"])
	}
	if LoadState(sys, config+"/setup.state") != (State{}) && LoadState(sys, config+"/setup.state").Page != "" {
		t.Fatalf("state after the end: %s", sys.Files[config+"/setup.state"])
	}
}

func TestThePipeIsTheLineByLineSetupWithoutBeingAsked(t *testing.T) {
	out, code, _ := setup(t, ana(), &fakeProfiles{}, "")
	if code != 0 || !strings.HasPrefix(out, "Step 1 of 9\n\niroost setup\n") {
		t.Fatalf("code %d:\n%s", code, out)
	}
	// The answers ran out at the first question: that is a quit, and it says where setup stopped.
	if !strings.HasSuffix(out, "Setup stopped at step 1 of 9. Nothing is half-done.\nTo carry on from here, type:   iroost setup\n") {
		t.Fatalf("no stopped message:\n%s", out)
	}
}

func TestQuittingSaysWhereSetupStoppedAndTheNextRunPicksUpThere(t *testing.T) {
	sys, prof := ana(), &fakeProfiles{}
	out, _, _ := setup(t, sys, prof, "\n\n\nq\n", "--plain")
	if !strings.HasSuffix(out, "\nSetup stopped at step 5 of 9. Nothing is half-done.\nTo carry on from here, type:   iroost setup\n") {
		t.Fatalf("got:\n%s", out)
	}
	out, _, _ = setup(t, sys, prof, "q\n", "--plain")
	golden(t, "plain-picking-up", out)
	if !strings.HasPrefix(out, "Checking this computer...\n\nStep 5 of 9\n") {
		t.Fatalf("the next run did not pick up at step 5:\n%s", out)
	}
}

func TestOpenItNowOpensIroostAndItsCodeIsSetups(t *testing.T) {
	sys := ana()
	sys.Files[config+"/setup.state"] = `{"Page":"done","Answers":{"Name":"macbook","Folder":"/Users/ana/code","LocalSaved":true}}`
	out, code, opened := setup(t, sys, &fakeProfiles{}, "\n", "--plain")
	if !opened || code != 7 || strings.Contains(out, "Setup stopped") {
		t.Fatalf("opened %v, code %d:\n%s", opened, code, out)
	}
	sys.Files[config+"/setup.state"] = `{"Page":"done","Answers":{}}`
	out, code, opened = setup(t, sys, &fakeProfiles{}, "2\n", "--plain")
	if opened || code != 0 || strings.Contains(out, "Setup stopped") {
		t.Fatalf("finish: opened %v, code %d:\n%s", opened, code, out)
	}
}

func TestWhatSetupDoesNotUnderstandIsRefused(t *testing.T) {
	out, code, _ := setup(t, ana(), &fakeProfiles{}, "", "--fast")
	if code != 1 || out != "iroost: usage: iroost setup [--plain] [--undo]\n" {
		t.Fatalf("code %d: %q", code, out)
	}
	var b bytes.Buffer
	e := &cli.Env{Stdin: strings.NewReader(""), Stdout: &b, Stderr: &b, Getenv: func(string) string { return "" }}
	if code := Verbs(Deps{})["setup"](e, nil); code != 1 || !strings.Contains(b.String(), "no profiles") {
		t.Fatalf("setup without its profiles: code %d %q", code, b.String())
	}
}

func TestUndoRemovesIroostsLinesAndOnlyThose(t *testing.T) {
	sys := ana()
	sys.Files[home+"/.zshrc"] = "export EDITOR=vi\n" + hookBlock + "alias ll='ls -l'\n"
	sys.Files[home+"/.bashrc"] = "# >>> lzr1-panel >>>\nold\n# <<< lzr1-panel <<<\n"
	out, code, _ := setup(t, sys, nil, "", "--undo")
	want := "Removed the 24 lines marked \"iroost\" from /Users/ana/.zshrc\nRemoved the 3 lines marked \"iroost\" from /Users/ana/.bashrc\n"
	if out != want || code != 0 {
		t.Fatalf("code %d: %q", code, out)
	}
	if sys.Files[home+"/.zshrc"] != "export EDITOR=vi\nalias ll='ls -l'\n" || sys.Files[home+"/.bashrc"] != "" {
		t.Fatalf("zshrc %q bashrc %q", sys.Files[home+"/.zshrc"], sys.Files[home+"/.bashrc"])
	}
	sys.Writes = nil
	out, code, _ = setup(t, sys, nil, "", "--undo")
	if code != 0 || out != "There are no lines marked \"iroost\" in your shell's startup files. Nothing was changed.\n" || len(sys.Writes) != 0 {
		t.Fatalf("a second undo: code %d %q, wrote %v", code, out, sys.Writes)
	}
}

func TestUndoThatCannotWriteSaysSo(t *testing.T) {
	sys := ana()
	sys.Files[home+"/.zshrc"] = hookBlock
	var b bytes.Buffer
	e := &cli.Env{Stdout: &b, Stderr: &b}
	if code := undo(e, stubborn{sys}); code != 1 || !strings.Contains(b.String(), "cannot write /Users/ana/.zshrc: permission denied") {
		t.Fatalf("code %d: %q", code, b.String())
	}
}

// The full-screen setup, driven by keys.

func TestKeysAnswerAtOnceWhereNothingIsTyped(t *testing.T) {
	r := newRig(t, ana())
	d := newDrive(t, r, true)
	d.keys("?")
	if !strings.Contains(d.frame(), "What is this?") {
		t.Fatalf("? did not explain:\n%s", d.frame())
	}
	d.keys("enter", "enter")
	r.at("look")
	d.keys("b")
	r.at("welcome")
	d.keys("enter", "enter")
	r.at("folder")
	// A digit is the answer shown after the prompt; the arrows move it, within the options; Enter takes it.
	d.keys("3")
	if !strings.Contains(d.frame(), "Your answer [1]: 3\n") {
		t.Fatalf("the digit is not shown:\n%s", d.frame())
	}
	d.keys("up")
	if !strings.Contains(d.frame(), "Your answer [1]: 2\n") {
		t.Fatalf("up from 3:\n%s", d.frame())
	}
	d.keys("down", "down", "down")
	if !strings.Contains(d.frame(), "Your answer [1]: 3\n") {
		t.Fatalf("down stops at the last option:\n%s", d.frame())
	}
	d.keys("backspace", "up", "up")
	if !strings.Contains(d.frame(), "Your answer [1]: 1\n") {
		t.Fatalf("up stops at the first option:\n%s", d.frame())
	}
	d.keys("down", "x", "enter")
	r.at("name")
	if r.s.W.A.Folder != home+"/code" {
		t.Fatalf("folder = %q", r.s.W.A.Folder)
	}
	d.keys("esc")
	r.at("folder")
	if quit := d.keys("q"); !quit || !r.s.Quit {
		t.Fatal("q did not quit")
	}
}

func TestWhereAnAnswerIsTypedTheLettersAreLetters(t *testing.T) {
	r := newRig(t, ana())
	d := newDrive(t, r, true)
	d.keys("enter", "enter", "enter")
	r.at("name")
	d.keys("bob?s", "backspace", "backspace", "s-québec", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	if !strings.Contains(d.frame(), "Name [anas-macbook]: bobs\n") {
		t.Fatalf("typed:\n%s", d.frame())
	}
	d.keys("backspace", "backspace", "backspace", "backspace", "backspace", "q-mac", "enter")
	r.at("local-confirm")
	if r.s.W.A.Name != "q-mac" {
		t.Fatalf("name = %q", r.s.W.A.Name)
	}
	// Alone on its line, b is still back, and ? still explains.
	d.keys("b")
	r.at("name")
	d.keys("?", "enter")
	if !strings.Contains(d.frame(), "What is this?") {
		t.Fatalf("? then Enter did not explain:\n%s", d.frame())
	}
	d.keys("enter", "b", "enter")
	r.at("folder")
	if quit := d.keys("ctrl+c"); !quit || !r.s.Quit {
		t.Fatal("ctrl+c did not quit and keep the progress")
	}
}

func TestTheBoxesAreTickedWithSpaceOrTheirNumber(t *testing.T) {
	sys := ana()
	r := newRig(t, sys)
	r.in("", "", "", "", "", "", "", "").at("extras")
	d := newDrive(t, r, true)
	d.keys("up", "space", "down", "down", "down", "space", "2")
	want := "  1) [ ] A sound when a session needs you\n  2) [ ] Start iroost when I open my terminal\n> 3) [ ] Small pictures next to each session\n"
	if !strings.Contains(d.frame(), want) {
		t.Fatalf("boxes:\n%s", d.frame())
	}
	golden(t, "08-extras-keys.tui", d.frame()+"\n")
	d.keys("x", "2", "enter")
	r.at("hook")
	if e := r.s.W.A.Extras; e.Sound || !e.Start || e.Pictures {
		t.Fatalf("extras = %+v", e)
	}
	if !strings.Contains(d.frame(), "Your answer [2]:\n") {
		t.Fatalf("the cursor of the boxes leaked into the next screen:\n%s", d.frame())
	}
	// Back on the boxes, they are as they were left, and the keyboard is on the first again.
	d.keys("b")
	if !strings.Contains(d.frame(), "> 1) [ ] A sound") || !strings.Contains(d.frame(), "  2) [x] Start") {
		t.Fatalf("back on the boxes:\n%s", d.frame())
	}
}

func TestWhileSomethingRunsTheScreenSaysWhatAndKeysWait(t *testing.T) {
	sys := ana()
	delete(sys.Programs, "claude")
	installs(sys)
	r := newRig(t, sys)
	m := newModel(context.Background(), r.o, r.s, false)
	var ran []string
	m.exec = nil // not reached before a yes
	cmd := m.key(named["enter"])
	if cmd == nil || !m.busy || strings.Join(m.Frame(), "\n") != "Step 1 of 9\n\nChecking this computer..." {
		t.Fatalf("busy %v:\n%s", m.busy, strings.Join(m.Frame(), "\n"))
	}
	if m.key(named["enter"]) != nil || m.key(named["b"]) != nil {
		t.Fatal("a key did something while the computer was being checked")
	}
	_, next := m.Update(cmd())
	if next != nil || m.busy {
		t.Fatal("the check did not end")
	}
	r.at("look")
	m.key(named["enter"])
	r.at("claude")
	// A command on the terminal: it runs first, the rest after it, and its failure reaches the rest.
	m.exec = func(command string, done func(error) tea_Msg) tea_Cmd {
		ran = append(ran, command)
		return func() tea_Msg { return done(sys.Shell(context.Background(), command)) }
	}
	cmd = m.key(named["enter"])
	if strings.Join(m.Frame(), "\n") != "Step 3 of 9\n\nInstalling Claude Code ..." {
		t.Fatalf("frame:\n%s", strings.Join(m.Frame(), "\n"))
	}
	_, cmd = m.Update(cmd())
	if len(ran) != 1 || cmd == nil || !m.busy {
		t.Fatalf("ran %v", ran)
	}
	_, cmd = m.Update(cmd())
	r.at("claude-done")
	if cmd != nil || m.busy {
		t.Fatal("still busy after the install")
	}
}

func TestTheRealTerminalCommandWaitsForEnterAndKeepsItsExitCode(t *testing.T) {
	var out bytes.Buffer
	e := &cli.Env{Stdin: strings.NewReader("\n"), Stdout: &out, Stderr: &out, Getenv: os.Getenv}
	c := onTerminal{context.Background(), Outside{System: checks.NewReal(e)}, "echo installed; exit 3"}
	c.SetStdin(nil)
	c.SetStdout(nil)
	c.SetStderr(nil)
	err := c.Run()
	if err == nil || !strings.Contains(err.Error(), "3") || out.String() != "installed\n\nPress Enter to go back to setup: " {
		t.Fatalf("err %v, out %q", err, out.String())
	}
	m := newModel(context.Background(), Outside{System: checks.NewReal(e)}, NewSession(State{}, nil), true)
	if m.exec("true", func(error) tea_Msg { return nil }) == nil || m.Init() != nil {
		t.Fatal("the model hands a command to the terminal, and a new setup has nothing to do before its first screen")
	}
	if v := m.View(); !v.AltScreen || v.WindowTitle != "iroost setup" || !strings.HasPrefix(v.Content, "Step 1 of 9\n") {
		t.Fatalf("view %+v", v)
	}
}

func TestPickingUpLooksAtTheComputerBeforeTheFirstScreen(t *testing.T) {
	sys := ana()
	sys.Files[config+"/setup.state"] = `{"Page":"other","Answers":{}}`
	r := &rig{t: t, sys: sys, prof: &fakeProfiles{}}
	r.o = Outside{System: sys, Profiles: r.prof, Config: config}
	r.s = NewSession(LoadState(sys, config+"/setup.state"), nil)
	d := newDrive(t, r, false)
	r.at("other")
	if d.m.busy || r.s.W.F.Computer == "" {
		t.Fatal("the computer was not looked at")
	}
}
