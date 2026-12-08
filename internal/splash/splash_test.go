package splash

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

var escapes = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func text(s string) string { return escapes.ReplaceAllString(s, "") }

// at is a 5 s splash for two profiles, t seconds in, on a 100x30 terminal.
func at(t float64) view {
	return view{t: t, dur: 5, rows: 30, cols: 100, frame: 1, mode: "open", names: []string{"mac", "srv"},
		res: map[string]reach{}, version: "3.0.0", host: "box", arch: "arm64", runtime: "go1.27",
		picks: [2]string{"brewing fresh tokens", "warming up the viewer"}, random: func(int) int { return 0 }}
}

func TestAWordIsSixRowsCenteredInItsWidth(t *testing.T) {
	rows := word("IROOST", 46)
	if len(rows) != 6 {
		t.Fatalf("%d rows", len(rows))
	}
	for i, r := range rows {
		if n := len([]rune(r)); n != 46 {
			t.Errorf("row %d is %d wide", i, n)
		}
	}
	// I R O O S T: 3+8+9+9+8+9 = 46 columns, no room to pad.
	if rows[0] != "██╗██████╗  ██████╗  ██████╗ ███████╗████████╗" {
		t.Errorf("row 0: %q", rows[0])
	}
	if nest := word("NEST", 46); !strings.HasPrefix(nest[0], "     ███╗   ██╗") || len([]rune(nest[5])) != 46 {
		t.Errorf("NEST: %q", nest[0])
	}
}

func TestDotsFillTheWidthAndNeverFewerThanThree(t *testing.T) {
	if got := dots("ab", "cd", 12); got != "ab ...... cd" {
		t.Errorf("%q", got)
	}
	if got := dots("abcdef", "ghijkl", 10); got != "abcdef ... ghijkl" {
		t.Errorf("%q", got)
	}
}

func TestTheBootLogChecksEachMachine(t *testing.T) {
	v := at(2.39) // the log's last moment: boot is 2.4 s of 5
	v.res = map[string]reach{"mac": {ok: true, sessions: 1, repos: 12}}
	scr, _ := v.screen()
	var got []string
	for y := 2; y <= 10; y++ {
		got = append(got, text(scr[y]))
	}
	want := []string{
		"  IROOST BIOS v3.0.0  (c) iroost",
		"  CPU: arm64 · host: box · go1.27",
		"  Memory test " + strings.Repeat(".", 44) + " 640K OK",
		"  Detecting profiles " + strings.Repeat(".", 43) + " 2",
		"    mac " + strings.Repeat(".", 29) + " 1 session · 12 repos  [ OK ]",
		"    srv " + strings.Repeat(".", 51) + " [ ⠙⠦ ]",
		"  Mounting repositories " + strings.Repeat(".", 39) + " 12",
		"  Starting tmux " + strings.Repeat(".", 47) + " ok",
		"  Press any key to skip █",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d:\n %q\nwant\n %q", i+2, got[i], want[i])
		}
	}
	if !strings.Contains(scr[6], "\x1b[1;38;5;46m[ OK ]") {
		t.Errorf("OK is not green: %q", scr[6])
	}
	if !strings.HasPrefix(scr[2], "  \x1b[1mIROOST BIOS") {
		t.Errorf("the heading is not bold white: %q", scr[2])
	}
}

func TestAMachineThatDoesNotAnswerIsSkippedInRed(t *testing.T) {
	v := at(2.39)
	v.res = map[string]reach{"srv": {}, "mac": {ok: true, sessions: 2, repos: 1}}
	scr, _ := v.screen()
	if got := text(scr[7]); !strings.HasSuffix(got, " offline, skipped  [SKIP]") || !strings.Contains(scr[7], "\x1b[1;38;5;196m[SKIP]") {
		t.Errorf("%q", scr[7])
	}
	if got := text(scr[6]); !strings.Contains(got, " 2 sessions · 1 repos  [ OK ]") {
		t.Errorf("%q", got)
	}
}

func TestTheLogAppearsLineByLineWithABlinkingCursor(t *testing.T) {
	v := at(0)
	scr, _ := v.screen()
	if text(scr[2]) != "  IROOST BIOS v3.0.0  (c) iroost █" || scr[3] != "" {
		t.Errorf("at the start: %q then %q", text(scr[2]), scr[3])
	}
	v.frame = 3 // the cursor is off for three frames of six
	if scr, _ = v.screen(); text(scr[2]) != "  IROOST BIOS v3.0.0  (c) iroost" {
		t.Errorf("cursor off: %q", text(scr[2]))
	}
	v = at(0.5)
	v.frame = 3
	scr, _ = v.screen()
	if got := text(scr[4]); !strings.HasSuffix(got, " 533K") || scr[5] != "" {
		t.Errorf("the memory counts up: %q", got)
	}
}

func TestAShortTerminalKeepsTheLastLinesOfTheLogAndCutsLongOnes(t *testing.T) {
	v := at(2.39)
	v.frame = 3
	v.rows, v.cols = 9, 30 // room for three log lines
	scr, _ := v.screen()
	if got := text(scr[4]); got != "  Press any key to skip" {
		t.Errorf("the last line: %q", got)
	}
	if got := []rune(text(scr[2])); len(got) != 2+26 || got[len(got)-1] != '…' {
		t.Errorf("a long line: %q", string(got))
	}
	if got := text(scr[3]); !strings.HasPrefix(got, "  Starting tmux ") {
		t.Errorf("before it: %q", got)
	}
}

func TestInstallModeLogsWhatWasInstalled(t *testing.T) {
	v := at(2.39)
	v.mode = "install"
	scr, _ := v.screen()
	if got := text(scr[6]); !strings.HasPrefix(got, "  Installing the iroost command ") || !strings.HasSuffix(got, "[ OK ]") {
		t.Errorf("%q", got)
	}
	if got := text(scr[v.rows-3]); !strings.HasSuffix(got, "installed: command, Claude skill, shell hook") {
		t.Errorf("status from 30%% to 72%%: %q", got)
	}
	v.t = 1.0
	if scr, _ = v.screen(); !strings.HasSuffix(text(scr[v.rows-3]), "loading your profiles… 2 found") {
		t.Errorf("status before: %q", text(scr[v.rows-3]))
	}
	v.t = 3.7
	if scr, _ = v.screen(); !strings.HasSuffix(text(scr[v.rows-3]), "brewing fresh tokens") {
		t.Errorf("status after: %q", text(scr[v.rows-3]))
	}
}

func TestTheLogoLandsWhiteThenTakesItsColorsAndSwitchesWords(t *testing.T) {
	v := at(2.4 + 0.05)
	v.random = func(int) int { return 2 } // no shake: (2 - 2) * anything
	scr, _ := v.screen()
	top, left := (30-4-15)/2, (100-46)/2+1
	row := text(scr[top+1])
	if row != strings.Repeat(" ", left-1)+"██╗██████╗  ██████╗  ██████╗ ███████╗████████╗" {
		t.Errorf("the first row: %q", row)
	}
	if !strings.Contains(scr[top+1], "\x1b[38;5;231m") || strings.Contains(scr[top+1], "\x1b[38;5;51m") {
		t.Errorf("the flash is white: %q", scr[top+1])
	}
	if scr[top+7] != "" {
		t.Errorf("the gap between the words holds %q", scr[top+7])
	}
	if !strings.Contains(text(scr[top+8]), "███████╗████████╗ █████╗  ██████╗██╗  ██╗") {
		t.Errorf("STACK: %q", text(scr[top+8]))
	}
	v.t = 2.4 + 1.0
	scr, _ = v.screen()
	if !strings.HasPrefix(scr[top+1], strings.Repeat(" ", left-1)+"\x1b[38;5;51m██\x1b[38;5;60m╗\x1b[38;5;51m██████\x1b[38;5;60m╗\x1b[0m  \x1b[38;5;51m") {
		t.Errorf("blocks in the gradient, edges in shadow: %q", scr[top+1])
	}
	if !strings.Contains(scr[top+8], "\x1b[38;5;135m█") || !strings.Contains(scr[top+9], "\x1b[38;5;171m█") ||
		!strings.Contains(scr[top+12], "\x1b[38;5;219m█") || !strings.Contains(scr[top+13], "\x1b[38;5;60m╚") {
		t.Errorf("the second word goes on down the gradient: %q", scr[top+8])
	}
	tag := "▸ claude code sessions, on every machine you own ◂"
	if got := text(scr[top+15]); got != strings.Repeat(" ", (100-len([]rune(tag)))/2)+tag {
		t.Errorf("the tag: %q", got)
	}
	v.t = 2.4 + 0.41
	if scr, _ = v.screen(); len([]rune(text(scr[top+15]))) != (100-len([]rune(tag)))/2+len([]rune(tag))/2 {
		t.Errorf("the tag types itself in: %q", text(scr[top+15]))
	}
	v.t = 2.4 + 1.7
	if scr, _ = v.screen(); !strings.Contains(text(scr[top+8]), "███╗   ██╗███████╗") {
		t.Errorf("NEST after 1.6 s: %q", text(scr[top+8]))
	}
}

func TestTheLogoShakesAsItLands(t *testing.T) {
	v := at(2.4 + 0.1)
	v.random = func(int) int { return 4 } // (4 - 2) * (1 - 0.1/0.6) = 1.67: one column and one row
	scr, _ := v.screen()
	top, left := (30-4-15)/2+1, (100-46)/2+1+1
	if !strings.HasPrefix(text(scr[top+1]), strings.Repeat(" ", left-1)+"██╗") {
		t.Errorf("shaken: %q", text(scr[top+1]))
	}
	v.t = 2.4 + 0.4 // after 0.3 s only sideways
	if scr, _ = v.screen(); scr[top] == "" || !strings.HasPrefix(text(scr[top]), strings.Repeat(" ", 27)+"██╗") {
		t.Errorf("sideways only: %q", text(scr[top]))
	}
}

func TestASmallTerminalGetsAOneLineLogo(t *testing.T) {
	v := at(3)
	v.rows, v.cols = 12, 40
	scr, _ := v.screen()
	if got := text(scr[4]); got != strings.Repeat(" ", (40-18)/2)+"▟ IROOST ▸ STACK ▙" {
		t.Errorf("%q", got)
	}
	v.t = 2.4 + 1.7
	if scr, _ = v.screen(); !strings.Contains(text(scr[4]), "▟ IROOST ▸ NEST ▙") {
		t.Errorf("%q", text(scr[4]))
	}
}

func TestTheStatusLineTellsWhatHappens(t *testing.T) {
	for _, c := range []struct {
		t    float64
		done bool
		want string
	}{
		{0.5, false, "POST: power-on self test"},
		{1.0, false, "loading your profiles… 2 found"},
		{2.0, false, "dialing your machines… 1 of 2 answered"},
		{2.5, false, "counting your sessions… 3 live on 1 machine"},
		{3.2, false, "indexing your projects… 7 repositories"},
		{3.8, false, "brewing fresh tokens"},
		{4.3, false, "warming up the viewer"},
		{4.7, false, "still waiting on a machine…"},
		{4.7, true, "ready. go build something."},
	} {
		v := at(c.t)
		v.done, v.res = c.done, map[string]reach{"mac": {ok: true, sessions: 3, repos: 7}}
		scr, _ := v.screen()
		if got := text(scr[v.rows-3]); got != strings.Repeat(" ", (100-56-6)/2)+"⠙ "+c.want {
			t.Errorf("at %.1f: %q, want %q", c.t, got, c.want)
		}
	}
	v := at(2.5)
	v.res = map[string]reach{"mac": {ok: true}, "srv": {ok: true}}
	if scr, _ := v.screen(); !strings.HasSuffix(text(scr[v.rows-3]), "0 live on 2 machines") {
		t.Errorf("plural: %q", text(scr[v.rows-3]))
	}
}

func TestTheBarAndTheFooter(t *testing.T) {
	v := at(2.5)
	v.res = map[string]reach{"mac": {ok: true, sessions: 3, repos: 7}}
	scr, frac := v.screen()
	if frac != 0.5 {
		t.Fatalf("frac %v", frac)
	}
	pad := strings.Repeat(" ", (100-56-6)/2)
	if got := text(scr[28]); got != pad+strings.Repeat("━", 28)+"╸"+strings.Repeat("─", 28)+"  50%" {
		t.Errorf("the bar: %q", got)
	}
	foot := "0x0000 · 2 profiles · 3 sessions · 7 repos · any key skips"
	if got := text(scr[29]); got != strings.Repeat(" ", (100-len([]rune(foot)))/2)+foot {
		t.Errorf("the footer: %q", got)
	}
	v.cols = 30
	scr, _ = v.screen()
	if got := strings.TrimSpace(text(scr[29])); got != "any key skips" {
		t.Errorf("a narrow footer: %q", got)
	}
	if got := []rune(text(scr[27])); len(got) > 30 || got[len(got)-1] != '…' {
		t.Errorf("a narrow status: %q", string(got))
	}
	if got := text(scr[28]); !strings.Contains(got, strings.Repeat("━", 7)+"╸"+strings.Repeat("─", 7)+"  50%") {
		t.Errorf("a narrow bar: %q", got)
	}
}

func TestProgressWaitsUpToThreeSecondsForTheMachines(t *testing.T) {
	v := at(4.95)
	if _, frac := v.screen(); frac != 0.97 {
		t.Errorf("machines not done at 99%%: frac %v, want 0.97", frac)
	}
	v.done = true
	if scr, frac := v.screen(); frac < 0.98 || frac >= 1 || scr == nil {
		t.Errorf("done: frac %v", frac)
	}
	v = at(7.9)
	if _, frac := v.screen(); frac != 0.97 {
		t.Errorf("still inside the 3 s: %v", frac)
	}
	v = at(8.0)
	if scr, frac := v.screen(); frac < 1 || scr != nil {
		t.Errorf("after 3 s more it ends anyway, with nothing more to draw: %v", frac)
	}
}

// screenOf is a terminal for a test: time moves 45 ms each time the splash waits for a key.
type screenOf struct {
	now     float64
	out     strings.Builder
	keyAt   float64 // a key is pressed at this second; 0: never
	rows    int
	waits   int
	doneAt  float64
	reached map[string]reach
}

func (s *screenOf) Size() (int, int) { return s.rows, 100 }
func (s *screenOf) Key() bool {
	s.waits++
	s.now += 0.045
	return s.keyAt > 0 && s.now >= s.keyAt
}
func (s *screenOf) Write(text string) { s.out.WriteString(text) }

func (s *screenOf) run(v view) {
	loop(v, s, func() float64 { return s.now }, func() (map[string]reach, bool) { return s.reached, s.now >= s.doneAt })
}

func TestTheSplashRunsItsLengthOnTheAlternateScreenAndPutsTheTerminalBack(t *testing.T) {
	s := &screenOf{rows: 30}
	s.run(at(0))
	out := s.out.String()
	if !strings.HasPrefix(out, "\x1b[?1049h\x1b[?25l") || !strings.HasSuffix(out, "\x1b[?2026l\x1b[?25h\x1b[?1049l") {
		t.Fatalf("starts %q, ends %q", out[:20], out[len(out)-24:])
	}
	if s.now < 5 || s.now > 5.1 {
		t.Errorf("ended after %.2f s, want 5", s.now)
	}
	frames := strings.Count(out, "\x1b[?2026h\x1b[0m")
	if frames != s.waits-1 {
		t.Errorf("%d frames for %d waits", frames, s.waits)
	}
	if !strings.Contains(out, "\x1b[1;1H\x1b[K\x1b[2;1H") || !strings.Contains(out, "\x1b[30;1H\x1b[K\x1b[?2026l") {
		t.Errorf("each frame writes every line once, ending in erase-to-end")
	}
	if !strings.Contains(out, "ready. go build something.") {
		t.Errorf("never said ready")
	}
}

func TestAnyKeySkipsIt(t *testing.T) {
	s := &screenOf{rows: 30, keyAt: 1}
	s.run(at(0))
	if s.now > 1.05 || !strings.HasSuffix(s.out.String(), "\x1b[?25h\x1b[?1049l") {
		t.Fatalf("ended at %.2f s", s.now)
	}
}

func TestItWaitsForASlowMachineAndShowsItsAnswer(t *testing.T) {
	s := &screenOf{rows: 30, doneAt: 6.5, reached: map[string]reach{"mac": {ok: true, sessions: 4, repos: 9}}}
	s.run(at(0))
	if s.now < 6.5 || s.now > 6.7 {
		t.Errorf("ended at %.2f s, want just after the machines answered at 6.5", s.now)
	}
	if !strings.Contains(s.out.String(), "still waiting on a machine…") || !strings.Contains(s.out.String(), "4 sessions · 9 repos") {
		t.Errorf("did not show the wait or the answer")
	}
}

func TestSecondsAndModeComeFromTheSettings(t *testing.T) {
	for in, want := range map[string]float64{"": 5, "2": 2, "0.5": 0.5, "0": 5, "-1": 5, "soon": 5} {
		if got := seconds(in); got != want {
			t.Errorf("IROOST_SPLASH_SECONDS=%q: %v, want %v", in, got, want)
		}
	}
	for _, c := range []struct {
		args []string
		want string
	}{{nil, "open"}, {[]string{"--install"}, "install"}, {[]string{"open"}, "open"}} {
		if got := mode(c.args); got != c.want {
			t.Errorf("%v: %q", c.args, got)
		}
	}
}

func TestReachReadsAMachinesAnswer(t *testing.T) {
	if got := answer("3 12\n", nil); got != (reach{ok: true, sessions: 3, repos: 12}) {
		t.Errorf("%+v", got)
	}
	if got := answer("", nil); got.ok {
		t.Errorf("no answer is a machine that is off: %+v", got)
	}
}

func TestNoSplashWhenTurnedOffOrNotOnATerminal(t *testing.T) {
	var out bytes.Buffer
	e := &cli.Env{Stdout: &out, Stdin: strings.NewReader(""), Getenv: func(string) string { return "" }}
	Play(e, "open") // a buffer is no terminal
	if code := Verbs()["splash"](e, nil); code != 0 || out.Len() != 0 {
		t.Fatalf("code %d, wrote %q", code, out.String())
	}
	if on(func(string) string { return "0" }, true) || !on(func(string) string { return "" }, true) || on(func(string) string { return "" }, false) {
		t.Fatal("IROOST_SPLASH=0 and a pipe each skip it; a terminal with nothing set shows it")
	}
}

func TestEveryMachineIsAskedAtOnceAndItsAnswerKept(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"mac": "type=local\nrepos=/r\nonly=/r/x\n", "srv": "type=ssh\nhost=u@h\nrepos=~/w\n", "bad": "type=nope\n"} {
		os.WriteFile(filepath.Join(dir, name+".conf"), []byte(body), 0o600)
	}
	e := &cli.Env{Paths: profile.Paths{Config: dir, Profiles: dir}, Home: "/home/x", Version: "1.2.3",
		Getenv: func(k string) string { return map[string]string{"IROOST_SPLASH_SECONDS": "2"}[k] }}
	var mu sync.Mutex
	asked := map[string][]string{}
	run := func(_ context.Context, p profile.Profile, script string, args ...string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked[p.Name] = append([]string{script}, args...)
		if p.Name == "srv" {
			return "", errors.New("ssh: no route")
		}
		return "2 14\n", nil
	}
	v, m := start(e, "open", run)
	if v.dur != 2 || v.version != "1.2.3" || strings.Join(v.names, " ") != "bad mac srv" || v.picks[0] == "" || v.random(1) != 0 {
		t.Fatalf("%+v", v)
	}
	deadline := time.Now().Add(5 * time.Second)
	res, done := m.results()
	for !done && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		res, done = m.results()
	}
	want := map[string]reach{"mac": {ok: true, sessions: 2, repos: 14}, "srv": {}, "bad": {}}
	if !done || !reflect.DeepEqual(res, want) {
		t.Fatalf("done %v: %+v", done, res)
	}
	if got := asked["mac"]; len(got) != 3 || got[0] != scripts.Exp+scripts.Splash || got[1] != "/r" || got[2] != "/r/x" {
		t.Fatalf("mac was asked %q", got[1:])
	}
	if _, askedBad := asked["bad"]; askedBad {
		t.Fatal("a profile that cannot be read was asked")
	}
	// install checks no machine: nothing to wait for.
	_, m = start(e, "install", func(context.Context, profile.Profile, string, ...string) (string, error) {
		t.Error("install asked a machine")
		return "", nil
	})
	if res, done := m.results(); !done || len(res) != 0 {
		t.Fatalf("install: done %v, %v", done, res)
	}
}

func TestAKeyIsWaitedForOneFramesTime(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	tm := tty{in: r, out: w, keys: true}
	began := time.Now()
	if tm.Key() {
		t.Fatal("a key nobody pressed")
	}
	if waited := time.Since(began); waited < 40*time.Millisecond || waited > time.Second {
		t.Fatalf("waited %v, want a frame's 45 ms", waited)
	}
	w.WriteString("\x1b[A") // an arrow: three bytes, one key
	if !tm.Key() || tm.Key() {
		t.Fatal("one key press is one key")
	}
	began = time.Now()
	if (tty{}).Key() || time.Since(began) < 40*time.Millisecond {
		t.Fatal("with no keyboard a frame still takes its time")
	}
	if rows, cols := tm.Size(); rows != 24 || cols != 80 {
		t.Fatalf("a pipe has no size: %dx%d, want 24x80", rows, cols)
	}
	if f, restore := keys(r); f != nil {
		t.Fatal("a pipe is no keyboard")
	} else {
		restore()
	}
	if f, _ := keys(strings.NewReader("")); f != nil {
		t.Fatal("a reader is no keyboard")
	}
	tm.Write("frame")
	got := make([]byte, 5)
	if _, _ = r.Read(got); string(got) != "frame" {
		t.Fatalf("wrote %q", got)
	}
}

func TestTheEdgesOfTheBootLog(t *testing.T) {
	v := at(2.39)
	v.frame, v.rows, v.cols = 3, 9, 30
	scr, _ := v.screen()
	if got := text(scr[3]); got != "  Starting tmux ....... ok" {
		t.Errorf("a narrow log is as wide as the terminal less six: %q", got)
	}
	v.rows = 6 // no room: still its last line
	if scr, _ = v.screen(); text(scr[2]) != "  Press any key to skip" || scr[1] != "" {
		t.Errorf("six rows: %q", text(scr[2]))
	}
	v = at(0.6)
	v.frame = 3
	if scr, _ = v.screen(); !strings.HasSuffix(text(scr[4]), " 640K OK") {
		t.Errorf("the memory test ends at 0.6 s: %q", text(scr[4]))
	}
	v = at(2.39)
	scr, _ = v.screen()
	if !strings.HasPrefix(scr[7], "  \x1b[39m  srv ") || !strings.HasSuffix(scr[7], "[ ⠙⠦ ]\x1b[0m") || strings.Contains(scr[7], "196m") {
		t.Errorf("a machine still asked is plain: %q", scr[7])
	}
}

func TestPaintAndShort(t *testing.T) {
	for _, c := range []struct {
		e    entry
		want string
	}{
		{entry{"[ OK ]", "ok"}, "\x1b[39m\x1b[1;38;5;46m[ OK ]\x1b[0m"},
		{entry{"[SKIP]", "fail"}, "\x1b[39m\x1b[1;38;5;196m[SKIP]\x1b[0m"},
		{entry{"cut before its ma…", "ok"}, "\x1b[39mcut before its ma…\x1b[0m"},
		{entry{"cut before its ma…", "fail"}, "\x1b[39mcut before its ma…\x1b[0m"},
		{entry{"a [b]", dimText}, "\x1b[90ma [b]\x1b[0m"},
	} {
		if got := paint(c.e); got != c.want {
			t.Errorf("%+v: %q, want %q", c.e, got, c.want)
		}
	}
	for _, c := range []struct {
		in   string
		w    int
		want string
	}{{"abc", 3, "abc"}, {"abcd", 3, "ab…"}, {"abc", 1, "…"}, {"abc", 0, "…"}} {
		if got := short(c.in, c.w); got != c.want {
			t.Errorf("short(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
	}
}

// landed is the logo s seconds after it landed, exactly: with no length, the boot log takes no time.
func landed(s float64) view {
	v := at(s)
	v.dur = 0
	return v
}

func TestTheLogosMoments(t *testing.T) {
	top, pad := (30-4-15)/2, (100-46)/2
	// At 0.08 s the flash is over.
	v, scr := landed(0.08), map[int]string{}
	v.random = func(int) int { return 2 }
	v.logo(scr)
	if strings.Contains(scr[top+1], "231m") {
		t.Errorf("still white at 0.08 s: %q", scr[top+1])
	}
	// At 0.3 s it shakes sideways only: one column, no row.
	v, scr = landed(0.3), map[int]string{}
	v.random = func(int) int { return 4 }
	v.logo(scr)
	if !strings.HasPrefix(text(scr[top+1]), spaces(pad+1)+"██╗") || scr[top] != "" {
		t.Errorf("at 0.3 s: %q", text(scr[top+1]))
	}
	// Long after, no shake at all, whatever the dice say.
	v, scr = landed(3.3), map[int]string{}
	v.random = func(int) int { return 0 }
	v.logo(scr)
	if !strings.HasPrefix(text(scr[top+1]), spaces(pad)+"██╗") {
		t.Errorf("at 3.3 s: %q", text(scr[top+1]))
	}
	// On 22 rows a shake upward stops at the first row.
	v, scr = landed(0.1), map[int]string{}
	v.rows, v.random = 22, func(int) int { return 0 }
	v.logo(scr)
	if !strings.HasPrefix(text(scr[2]), spaces(pad-1)+"██╗") || scr[1] != "" {
		t.Errorf("22 rows: %q", text(scr[2]))
	}
}

func TestWhichPartShows(t *testing.T) {
	shows := func(v view) string {
		scr, _ := v.screen()
		all := ""
		for y := 1; y < v.rows-3; y++ {
			all += text(scr[y])
		}
		switch {
		case scr == nil:
			return "nothing"
		case strings.Contains(all, "BIOS"):
			return "log"
		case strings.Contains(all, "▟ IROOST"):
			return "small"
		case strings.Contains(all, "██╗"):
			return "logo"
		}
		return "?"
	}
	v := at(0)
	v.t = v.boot()
	if got := shows(v); got != "logo" {
		t.Errorf("at the boot's end: %s", got)
	}
	for _, c := range []struct {
		rows, cols int
		want       string
	}{{22, 50, "logo"}, {22, 49, "small"}, {21, 50, "small"}, {21, 49, "small"}, {40, 49, "small"}} {
		v := at(3)
		v.rows, v.cols = c.rows, c.cols
		if got := shows(v); got != c.want {
			t.Errorf("%dx%d: %s, want %s", c.cols, c.rows, got, c.want)
		}
	}
	v = at(5)
	v.done = true
	if got := shows(v); got != "nothing" {
		t.Errorf("at its length exactly: %s", got)
	}
	v = at(3)
	v.rows, v.cols = 5, 40
	if scr, _ := v.screen(); !strings.Contains(text(scr[1]), "▟ IROOST") {
		t.Errorf("five rows: the logo is on the first: %q", text(scr[1]))
	}
}

func TestTheStatusChangesOnTheDot(t *testing.T) {
	v := at(0)
	if got := v.status(0.12); got != "loading your profiles… 2 found" {
		t.Errorf("at 12%%: %q", got)
	}
	v.mode = "install"
	if got := v.status(0.30); got != "installed: command, Claude skill, shell hook" {
		t.Errorf("install at 30%%: %q", got)
	}
	if got := v.status(0.72); got != "brewing fresh tokens" {
		t.Errorf("install at 72%%: %q", got)
	}
}

func TestTheFootersEdges(t *testing.T) {
	v := at(2.5)
	foot := "0x0000 · 2 profiles · 0 sessions · 0 repos · any key skips"
	n := len([]rune(foot))
	v.cols = n + 2
	if scr, _ := v.screen(); strings.TrimSpace(text(scr[29])) != foot {
		t.Errorf("it fits with a column each side: %q", text(scr[29]))
	}
	v.cols = n + 1
	if scr, _ := v.screen(); strings.TrimSpace(text(scr[29])) != "any key skips" {
		t.Errorf("one column less: %q", text(scr[29]))
	}
	v.cols = 30
	scr, _ := v.screen()
	if got := []rune(text(scr[27])); len(got) != 5+24 {
		t.Errorf("a narrow status is %d wide, want 29", len(got))
	}
	v.cols = 16
	if scr, _ = v.screen(); !strings.HasPrefix(text(scr[28]), "━━━━━╸") {
		t.Errorf("16 columns: the bar starts at the edge: %q", text(scr[28]))
	}
}

func TestATerminalThatDoesNotSayItsSizeIs24By80(t *testing.T) {
	for _, c := range []struct {
		cols, rows int
		err        error
		r, c       int
	}{{100, 30, nil, 30, 100}, {100, 30, errors.New("no terminal"), 24, 80}, {0, 30, nil, 24, 80}, {100, 0, nil, 24, 80},
		{1, 1, nil, 1, 1}, {-1, 5, nil, 24, 80}, {5, -1, nil, 24, 80}} {
		if r, cl := size(c.cols, c.rows, c.err); r != c.r || cl != c.c {
			t.Errorf("size(%d, %d, %v) = %d rows, %d cols", c.cols, c.rows, c.err, r, cl)
		}
	}
}

func TestAFileThatIsNoTerminalGetsNoSplash(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	e := &cli.Env{Stdout: w, Stdin: strings.NewReader(""), Paths: profile.Paths{Profiles: t.TempDir()},
		Getenv: func(k string) string { return map[string]string{"IROOST_SPLASH_SECONDS": "0.1"}[k] }}
	Play(e, "install")
	w.Close()
	if b, _ := io.ReadAll(r); len(b) != 0 {
		t.Fatalf("a pipe got %d bytes of splash", len(b))
	}
}

func TestAFrameStartsAtTheFirstRow(t *testing.T) {
	s := &screenOf{rows: 30}
	s.run(at(0))
	if !strings.Contains(s.out.String(), "\x1b[?2026h\x1b[0m\x1b[1;1H") {
		t.Fatal("a frame's first line is row 1")
	}
}

// The splash's text is drawn in the terminal's own colors, so it reads on a light theme as well as a dark one: no
// fixed grey (232-255 on the 256-color cube) and no fixed bright white, at any moment of the animation.
func TestTheSplashsTextUsesTheTerminalsOwnColors(t *testing.T) {
	fixed := regexp.MustCompile(`\x1b\[[0-9;]*(38;5;(23[2-9]|24[0-9]|25[0-5])|1;97)m`)
	for _, s := range []float64{0.3, 0.6, 1.2, 2.39, 3.5, 4.9} {
		scr, _ := at(s).screen()
		for y, line := range scr {
			if m := fixed.FindString(line); m != "" {
				t.Errorf("%.2f s, line %d: %q in %q", s, y, m, line)
			}
		}
	}
}
