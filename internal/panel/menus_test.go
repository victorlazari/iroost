package panel

import (
	"errors"
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/prs"
)

var update = flag.Bool("update", false, "rewrite the golden screens in testdata")

// golden compares the screen with testdata/NAME; go test ./internal/panel -update rewrites the files.
func golden(t *testing.T, name string, h *harness) {
	t.Helper()
	got := strings.Join(h.lines(), "|\n") + "|\n"
	path := "testdata/" + name
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run: go test ./internal/panel -update)", err)
	}
	if got != string(want) {
		t.Fatalf("%s differs.\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func rich(w *fakeWorld) {
	w.raw["fx"] = rec("api", "work", "0", "60", "https://claude.ai/code/session_1", "opus", "/r/api", "task", "feat", "2", "", "") +
		session("web", "idle") + rec("oc", "work", "0", "5", "", "opencode", "", "", "", "", "", "") +
		rec("sh", "idle", "0", "5", "", "shell", "/r/sh", "", "", "", "", "")
	w.prs = &prs.List{Login: "me", Source: "gh", PRs: []prs.PR{
		{Repo: "o/api", Number: "9", Title: "a change", URL: "https://github.com/o/api/pull/9", Checks: "SUCCESS", Branch: "feat"},
		{Repo: "o/web", Number: "4", Title: "broken", URL: "https://github.com/o/web/pull/4", Checks: "FAILURE", Branch: "fix", Draft: true},
		{Repo: "o/docs", Number: "2", Title: "words", URL: "https://github.com/o/docs/pull/2", Review: "REVIEW_REQUIRED", Checks: "SUCCESS"},
	}}
}

func open(t *testing.T, opt func(*fakeWorld)) (*harness, *fakeWorld) {
	w := newWorld(t)
	rich(w)
	if opt != nil {
		opt(w)
	}
	h := start(t, w, nil)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 30})
	h.settle()
	return h, w
}

func TestTheKeysLegendShowsInThePanelUntilAKeyIsPressed(t *testing.T) {
	h, w := open(t, nil)
	h.key("?")
	golden(t, "keys.txt", h)
	if !strings.Contains(h.screen(), "iroost keys") || len(w.execs) != 0 {
		t.Fatalf("%s", h.screen())
	}
	h.key("down")
	h.key("pgdown")
	if strings.Contains(h.screen(), "iroost keys") || !strings.Contains(h.screen(), "press a key") {
		t.Fatalf("the arrows scroll a legend longer than the window:\n%s", h.screen())
	}
	for i := 0; i < 20; i++ {
		h.key("pgdown")
	}
	if !strings.Contains(h.screen(), "PRs:    ✓ checks passed") {
		t.Fatalf("its last line shows at the end:\n%s", h.screen())
	}
	h.key("pgup")
	h.key("up")
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if h.title() == "" {
		t.Fatal("scrolling keeps it open")
	}
	h.key("space")
	if h.title() != "" || !strings.Contains(h.screen(), "[≡ menu]") {
		t.Fatalf("any other key gives the list back:\n%s", h.screen())
	}
	h.key("?")
	h.send(tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseLeft})
	if h.title() != "" {
		t.Fatal("a click closes it too: a locked keyboard has only the mouse")
	}
}

func TestTheFooterMenu(t *testing.T) {
	h, w := open(t, nil)
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	golden(t, "menu-footer.txt", h)
	for _, close := range []func(){func() { h.key("esc") }, func() { h.key("q") },
		func() { h.send(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseRight}) }, func() { h.choose("cancel") }} {
		if h.title() != "iroost menu" {
			t.Fatal("the menu is not open")
		}
		close()
		if h.title() != "" || h.quit {
			t.Fatal("esc, q, the right button and cancel close the menu, not the panel")
		}
		h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	}
	h.send(tea.MouseClickMsg{X: 5, Y: 0, Button: tea.MouseLeft}) // the title is no choice
	h.send(tea.MouseClickMsg{X: 5, Y: 25, Button: tea.MouseLeft})
	if h.title() != "iroost menu" {
		t.Fatal("a click beside the choices does nothing")
	}
	scans := len(w.scans)
	h.choose("refresh")
	if len(w.scans) != scans+1 || len(w.prAsks) == 0 || !w.prAsks[len(w.prAsks)-1] {
		t.Fatal("refresh asks the machines and GitHub now")
	}
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	h.choose("full")
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	h.choose("opus")
	if strings.Join(w.quiet, ",") != "_full 7" || h.title() != "new opus on fx › " {
		t.Fatalf("quiet %v, then %q", w.quiet, h.title())
	}
	h.key("esc")
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	h.choose("keys")
	if !strings.Contains(h.screen(), "iroost keys") {
		t.Fatalf("%s", h.screen())
	}
	h.key("space")
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	h.choose("quit")
	if !h.quit {
		t.Fatal("quit closes the panel")
	}
}

func TestTheFooterMenuInAGhosttySplitHasNoFullViewer(t *testing.T) {
	h, _ := open(t, func(w *fakeWorld) { w.mode = "ghostty" })
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	if strings.Contains(strings.Join(h.choices(), " "), "full") {
		t.Fatalf("%v", h.choices())
	}
}

func TestAMenuTakesTheArrowKeysEnterAndTheWheel(t *testing.T) {
	h, _ := open(t, nil)
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	want := func(label string) {
		t.Helper()
		if !strings.Contains(h.highlighted(), label) {
			t.Fatalf("highlight on %q, want %q", h.highlighted(), label)
		}
	}
	want("new Opus")
	h.key("up")
	want("new Opus")
	h.key("down")
	want("new Sonnet")
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	want("new Agy")
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	want("new Sonnet")
	h.key("end")
	want("cancel")
	h.key("down")
	want("cancel")
	h.key("home")
	want("new Opus")
	h.key("pgdown")
	want("full viewer")
	h.key("pgup")
	want("new Opus")
	h.typed("zz") // a menu has nothing to type into
	want("new Opus")
	h.key("down")
	h.key("enter")
	if h.title() != "new sonnet on fx › " {
		t.Fatalf("enter takes the highlighted choice: %q", h.title())
	}
}

func TestTheListBehindAMenuKeepsRefreshingAndAResizeKeepsTheMenu(t *testing.T) {
	h, w := open(t, nil)
	h.key("m")
	w.raw["fx"] += session("late", "idle")
	h.fire(refreshMsg{})
	for i := 0; i < refreshEvery; i++ {
		h.fire(tickMsg{})
	}
	h.send(tea.WindowSizeMsg{Width: 60, Height: 40})
	if h.title() != "api" || len(h.lines()) != 40 {
		t.Fatalf("menu %q, %d lines", h.title(), len(h.lines()))
	}
	h.key("esc")
	if !strings.Contains(h.screen(), "late") {
		t.Fatalf("the list took the machines' answers meanwhile:\n%s", h.screen())
	}
}

func TestCtrlCAndCtrlLWorkOverAMenu(t *testing.T) {
	h, _ := open(t, nil)
	h.key("m")
	h.key("ctrl+l")
	if h.clears != 1 || h.title() == "" {
		t.Fatal("ctrl-l redraws and leaves the menu")
	}
	h.key("ctrl+c")
	if !h.quit {
		t.Fatal("ctrl-c closes the panel")
	}
}

func TestTheLockIsToggledFromTheFooterMenu(t *testing.T) {
	h, w := open(t, nil)
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	h.choose("keylock")
	if len(w.locks) != 1 || !w.locks[0] || !strings.Contains(h.lines()[1], "🔒 keys locked") {
		t.Fatalf("%v %q", w.locks, h.lines()[1])
	}
}

func TestTheLayoutMenuStaysOpenOnItsLine(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.names = []string{"fx", "gx"}; w.raw["gx"] = session("other", "idle") })
	h.key("l")
	golden(t, "menu-layout.txt", h)
	step := func(id string) {
		t.Helper()
		h.choose(id)
		if !strings.HasPrefix(h.title(), "sidebar layout") {
			t.Fatalf("%s closed the menu", id)
		}
	}
	step("prtoggle")
	if w.layout.PRMax != 0 || !strings.Contains(h.highlighted(), "expand pull requests") {
		t.Fatalf("PRMax %d, highlight %q", w.layout.PRMax, h.highlighted())
	}
	step("prtoggle")
	step("prdn")
	step("prless")
	if w.layout.PRMax != 8 || w.layout.PRGap != 4 || !strings.Contains(h.title(), "PR gap:4L max:8") {
		t.Fatalf("%+v %q", w.layout, h.title())
	}
	step("prup")
	step("prmore")
	if w.layout.PRMax != 10 || w.layout.PRGap != 3 {
		t.Fatalf("%+v", w.layout)
	}
	for _, want := range []int{3, 5, 8, 0} {
		step("sesscap")
		if w.layout.SessMax != want {
			t.Fatalf("the cap cycles auto, 3, 5, 8: got %d want %d", w.layout.SessMax, want)
		}
	}
	step("pdn:fx")
	if strings.Join(w.layout.Order, ",") != "gx,fx" || !strings.Contains(h.highlighted(), "move profile gx down") {
		t.Fatalf("%v, highlight %q", w.layout.Order, h.highlighted())
	}
	step("pup:fx")
	step("pginc:gx")
	step("pginc:gx")
	step("pgdec:gx")
	if w.layout.Gaps["gx"] != 2 || !strings.Contains(h.highlighted(), "less space above gx      (now 2L)") {
		t.Fatalf("%v, highlight %q", w.layout.Gaps, h.highlighted())
	}
	saves := len(w.saved)
	step("reset")
	if len(w.saved) != saves+1 || len(w.layout.Gaps) != 0 || w.layout.PRGap != 3 || w.layout.PRMax != 10 || len(w.layout.Order) != 0 {
		t.Fatalf("%+v", w.layout)
	}
	h.choose("done")
	if h.title() != "" {
		t.Fatal("done closes it")
	}
}

func TestTheLayoutMenuResetsTheSectionsScroll(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.layout.SessMax = 3 })
	h.key("]")
	if !strings.Contains(h.screen(), "1 earlier session") {
		t.Fatalf("%s", h.screen())
	}
	h.key("l")
	h.choose("sesscap")
	h.choose("sesscap")
	h.choose("sesscap")
	h.choose("sesscap")
	h.choose("done")
	if w.layout.SessMax != 3 || strings.Contains(h.screen(), "earlier session") {
		t.Fatalf("a new cap starts at the top:\n%s", h.screen())
	}
}

func TestTheThemeMenu(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.theme = Theme{Mode: "text", Forced: "text"} })
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	if !strings.Contains(h.screen(), "◐ Enable / disable theme") {
		t.Fatalf("%s", h.screen())
	}
	h.choose("theme")
	golden(t, "menu-theme.txt", h)
	h.choose("cancel")
	if len(w.themes) != 0 {
		t.Fatal("cancel keeps the theme")
	}
	h.send(tea.MouseClickMsg{X: 5, Y: 29, Button: tea.MouseLeft})
	h.choose("theme")
	h.choose("off")
	if strings.Join(w.themes, ",") != "off" {
		t.Fatalf("%v", w.themes)
	}
}

func TestASessionsMenuListsWhatFitsThatSession(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.mode = "ghostty"; w.theme.Mode = "sprite" })
	h.key("m")
	golden(t, "menu-session.txt", h)
	if got := strings.Join(h.choices(), " "); got != "view focus tab rc copyrc pr github pokemon attach folder termhere opushere sonnethere agyhere "+
		"opencodehere term opus agy opencode esc rename end cancel" {
		t.Fatalf("%s", got)
	}
	h.key("esc")
	w.mode, w.theme.Mode = "tmux", "off"
	h.click(" oc ", tea.MouseRight)
	if got := strings.Join(h.choices(), " "); got != "view focus attach term opus agy opencode esc rename end cancel" {
		t.Fatalf("no link, no folder, no pull request, no tab, no Pokémon: %s", got)
	}
	if !strings.Contains(h.screen(), "interrupt it (Esc)") || !strings.Contains(h.screen(), "end it: stop opencode and close its tmux session…") {
		t.Fatalf("%s", h.screen())
	}
	h.key("esc")
	h.click(" sh ", tea.MouseRight)
	if !strings.Contains(h.screen(), "end it: close its tmux session…") || strings.Contains(h.screen(), "interrupt") {
		t.Fatalf("a plain shell has no agent to stop:\n%s", h.screen())
	}
}

func TestASessionOnAnotherMachineHasNoFolderToOpenHere(t *testing.T) {
	h, _ := open(t, func(w *fakeWorld) { w.names = []string{"srv"}; w.raw["srv"] = session("far", "idle") })
	h.key("m")
	if got := strings.Join(h.choices(), " "); strings.Contains(got, "folder") || !strings.Contains(got, "github") {
		t.Fatalf("%s", got)
	}
}

func sessionAct(t *testing.T, act string, opt func(*fakeWorld)) (*harness, *fakeWorld) {
	t.Helper()
	h, w := open(t, func(w *fakeWorld) {
		w.mode, w.theme.Mode = "ghostty", "sprite"
		if opt != nil {
			opt(w)
		}
	})
	h.key("m")
	h.choose(act)
	return h, w
}

func TestASessionsMenuActs(t *testing.T) {
	h, w := sessionAct(t, "view", nil)
	last := w.selects[len(w.selects)-1]
	if last.Key != "fx/api" || !last.Force || len(w.quiet) != 0 {
		t.Fatalf("view shows it and leaves the keyboard: %+v %v", last, w.quiet)
	}
	h.key("m")
	h.choose("focus")
	if strings.Join(w.quiet, ",") != "_focus 7" {
		t.Fatalf("focus moves the keyboard too: %v", w.quiet)
	}
	h.key("m")
	h.choose("tab")
	if w.quiet[len(w.quiet)-1] != "_tab 7 fx/api" {
		t.Fatalf("%v", w.quiet)
	}
	for act, want := range map[string]string{"rc": "https://claude.ai/code/session_1", "pr": "https://github.com/o/api/pull/9", "folder": "/r/api"} {
		_, w := sessionAct(t, act, nil)
		if strings.Join(w.browsed, ",") != want {
			t.Errorf("%s opened %v", act, w.browsed)
		}
	}
	for act, want := range map[string]string{"copyrc": "https://claude.ai/code/session_1", "attach": "tmux attach -t =api"} {
		_, w := sessionAct(t, act, nil)
		if strings.Join(w.copied, ",") != want {
			t.Errorf("%s copied %v", act, w.copied)
		}
	}
	_, w = sessionAct(t, "esc", nil)
	if strings.Join(w.runs, ",") != "fx interrupt api opus" {
		t.Fatalf("%v", w.runs)
	}
	h, _ = sessionAct(t, "end", nil)
	if !strings.HasPrefix(h.title(), "End 'api' on fx?") {
		t.Fatalf("%q", h.title())
	}
	h, _ = sessionAct(t, "opus", nil)
	if h.title() != "new opus on fx › " {
		t.Fatalf("%q", h.title())
	}
}

func TestOpenItsRepositoryOnGitHub(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:o/api.git\n":       "https://github.com/o/api",
		"ssh://git@github.com/o/api.git\n": "https://github.com/o/api",
		"https://github.com/o/api\n":       "https://github.com/o/api",
		"git@elsewhere.test:o/api.git\n":   "",
		"":                                 "",
	} {
		_, w := sessionAct(t, "github", func(w *fakeWorld) { w.runOut["origin"] = remote })
		if strings.Join(w.runs, ",") != "fx origin /r/api" || strings.Join(w.browsed, ",") != want {
			t.Errorf("%q: ran %v, opened %v", remote, w.runs, w.browsed)
		}
	}
}

func TestTheAttachCommandOfAnSSHProfileNamesItsKeyAndPort(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.names = []string{"srv"}; w.raw["srv"] = session("far", "idle") })
	m := h.m.(Model)
	p := m.profiles["srv"]
	p.Host, p.Key, p.Port = "me@srv", "/keys/id", "2200"
	if got := attachCommand(p, "far"); got != "ssh -i /keys/id -p 2200 -t me@srv tmux attach -t =far" {
		t.Fatalf("%q", got)
	}
	p.Key, p.Port = "", ""
	if got := attachCommand(p, "far"); got != "ssh -t me@srv tmux attach -t =far" {
		t.Fatalf("%q", got)
	}
	_ = w
}

func TestWhereThisComputerCannotCopyTheTerminalDoes(t *testing.T) {
	h, w := sessionAct(t, "attach", func(w *fakeWorld) { w.noCopy = true })
	if strings.Join(h.osc52, ",") != "tmux attach -t =api" || len(w.copied) != 0 {
		t.Fatalf("osc52 %v", h.osc52)
	}
	// A browser's panel: the copy goes to the browser, never to the clipboard of the computer that serves it.
	h, w = sessionAct(t, "attach", func(w *fakeWorld) { w.browser = true })
	if strings.Join(h.osc52, ",") != "tmux attach -t =api" || len(w.copied) != 0 {
		t.Fatalf("osc52 %v copied %v", h.osc52, w.copied)
	}
}

func TestAnotherSessionInTheSameFolder(t *testing.T) {
	h, w := sessionAct(t, "sonnethere", nil)
	if len(w.starts) != 1 || w.starts[0].Model != "sonnet" || w.starts[0].Name != "api" || w.starts[0].Dir != "/r/api" || w.starts[0].Profile.Name != "fx" {
		t.Fatalf("%+v", w.starts)
	}
	if h.title() != "" {
		t.Fatalf("no question is asked: %q", h.title())
	}
	_, w = sessionAct(t, "termhere", func(w *fakeWorld) {
		w.raw["fx"] = rec("api", "idle", "0", "60", "", "opus", "/r/my.site", "", "", "", "", "")
	})
	if len(w.starts) != 1 || w.starts[0].Model != "term" || w.starts[0].Name != "my-site" {
		t.Fatalf("a folder's dots are not a session's: %+v", w.starts)
	}
	if sessionName("") != "session" || sessionName("a:b/c|d") != "a-b-c-d" {
		t.Fatal("sessionName")
	}
}

func TestAProfilesMenu(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.names = []string{"fx", "gx"}; w.raw["gx"] = session("other", "idle") })
	h.send(tea.WindowSizeMsg{Width: 56, Height: 44})
	menu := func() {
		t.Helper()
		h.key("esc")
		h.click("gx local", tea.MouseRight)
	}
	menu()
	golden(t, "menu-profile.txt", h)
	h.choose("pup")
	if strings.Join(w.layout.Order, ",") != "gx,fx" {
		t.Fatalf("%v", w.layout.Order)
	}
	menu()
	h.choose("pdn")
	menu()
	h.choose("pginc")
	menu()
	if !strings.HasPrefix(h.title(), "gx · space above: 2L") {
		t.Fatalf("%q", h.title())
	}
	h.choose("pgdec")
	if w.layout.Gaps["gx"] != 1 {
		t.Fatalf("%v", w.layout.Gaps)
	}
	menu()
	h.choose("layout")
	if !strings.HasPrefix(h.title(), "sidebar layout") {
		t.Fatalf("%q", h.title())
	}
	menu()
	h.choose("agy")
	if h.title() != "new agy on gx › " {
		t.Fatalf("a row's own menu names the machine: no second question. Got %q", h.title())
	}
	if strings.Join(w.runs, ",") != "gx repos " {
		t.Fatalf("%v", w.runs)
	}
	menu()
	w.iroostOut = "gx\n  ✓ tmux 3.5\x1b[31m\n"
	h.choose("test")
	if strings.Join(w.iroosts, ",") != "profile test gx" || !strings.Contains(h.screen(), "✓ tmux 3.5[31m") {
		t.Fatalf("%v\n%s", w.iroosts, h.screen())
	}
	menu()
	h.choose("edit")
	if strings.Join(w.execs, ",") != "profile edit gx" {
		t.Fatalf("editing a profile asks its own questions on the terminal: %v", w.execs)
	}
}

func TestRemovingAProfileMovesTheViewerFirst(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.names = []string{"fx", "gx"}; w.raw["gx"] = session("other", "idle") })
	h.click("fx local", tea.MouseRight)
	h.choose("remove")
	if h.title() != "Remove profile fx? Its sessions keep running in tmux; the panel stops listing them. [y/N]" {
		t.Fatalf("%q", h.title())
	}
	h.key("n")
	if len(w.removed) != 0 || h.title() != "" {
		t.Fatal("anything but y keeps it")
	}
	h.click("fx local", tea.MouseRight)
	h.choose("remove")
	h.key("y")
	last := w.selects[len(w.selects)-1]
	if strings.Join(w.removed, ",") != "fx" || last.Key != "gx/other" || !last.Force {
		t.Fatalf("removed %v, viewer on %+v", w.removed, last)
	}
}

func TestRemovingTheOnlyProfileLeavesTheViewerOnNothing(t *testing.T) {
	h, w := open(t, nil)
	h.click("fx local", tea.MouseRight)
	h.choose("remove")
	h.key("Y")
	if strings.Join(w.cleared, ",") != "fx/api" || strings.Join(w.removed, ",") != "fx" {
		t.Fatalf("cleared %v removed %v", w.cleared, w.removed)
	}
}

func TestRemovingAProfileTheViewerIsNotOnLeavesTheViewerAlone(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.names = []string{"fx", "gx"}; w.raw["gx"] = session("other", "idle") })
	n := len(w.selects)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 44})
	h.click("gx local", tea.MouseRight)
	h.choose("remove")
	h.key("y")
	if len(w.selects) != n || len(w.cleared) != 0 || strings.Join(w.removed, ",") != "gx" {
		t.Fatalf("selects %v cleared %v removed %v", w.selects[n:], w.cleared, w.removed)
	}
}

func prMenu(t *testing.T, row string, opt func(*fakeWorld)) (*harness, *fakeWorld) {
	t.Helper()
	h, w := open(t, opt)
	h.send(tea.WindowSizeMsg{Width: 56, Height: 44}) // room for every pull request
	h.click(row, tea.MouseRight)
	return h, w
}

func TestAPullRequestsMenuListsWhatItsStateAllows(t *testing.T) {
	h, _ := prMenu(t, "#9 - a change", nil)
	golden(t, "menu-pr.txt", h)
	if got := strings.Join(h.choices(), " "); got != "open checks files copy copybranch session review merge close cancel" {
		t.Fatalf("green and ready: %s", got)
	}
	h, _ = prMenu(t, "#4 - broken", nil)
	if got := strings.Join(h.choices(), " "); got != "open checks files copy copybranch session review fix rerun ready close cancel" {
		t.Fatalf("a failing draft: %s", got)
	}
	h, _ = prMenu(t, "#2 - words", nil)
	if got := strings.Join(h.choices(), " "); got != "open checks files copy session review close cancel" {
		t.Fatalf("waiting for a review, no branch: %s", got)
	}
	for review, merge := range map[string]bool{"CHANGES_REQUESTED": false, "APPROVED": true} {
		h, _ = prMenu(t, "#9 - a change", func(w *fakeWorld) { w.prs.PRs[0].Review = review })
		if strings.Contains(strings.Join(h.choices(), " "), "merge") != merge {
			t.Errorf("%s: %v", review, h.choices())
		}
	}
	h, _ = prMenu(t, "#4 - broken", func(w *fakeWorld) { w.prs.PRs[1].Checks = "ERROR" })
	if !strings.Contains(strings.Join(h.choices(), " "), "fix rerun") {
		t.Fatalf("%v", h.choices())
	}
}

func TestAPullRequestsMenuActs(t *testing.T) {
	for act, want := range map[string]string{"open": "https://github.com/o/api/pull/9", "checks": "https://github.com/o/api/pull/9/checks",
		"files": "https://github.com/o/api/pull/9/files"} {
		h, w := prMenu(t, "#9 - a change", nil)
		h.choose(act)
		if strings.Join(w.browsed, ",") != want {
			t.Errorf("%s opened %v", act, w.browsed)
		}
	}
	for act, want := range map[string]string{"copy": "https://github.com/o/api/pull/9", "copybranch": "feat"} {
		h, w := prMenu(t, "#9 - a change", nil)
		h.choose(act)
		if strings.Join(w.copied, ",") != want {
			t.Errorf("%s copied %v", act, w.copied)
		}
	}
	h, w := prMenu(t, "#9 - a change", nil)
	h.choose("session")
	if len(w.starts) != 1 || w.starts[0].Name != "api" || w.starts[0].Model != "opus" || w.starts[0].Prompt != "" {
		t.Fatalf("%+v", w.starts)
	}
	h, w = prMenu(t, "#9 - a change", nil)
	h.choose("review")
	if len(w.starts) != 1 || w.starts[0].Name != "api-pr9" || !strings.HasPrefix(w.starts[0].Prompt, "Review pull request #9 of o/api (https://github.com/o/api/pull/9). If this folder is not a clone of o/api, clone it first. Check it out with gh pr checkout 9,") {
		t.Fatalf("%+v", w.starts)
	}
	h, w = prMenu(t, "#4 - broken", nil)
	h.choose("fix")
	if len(w.starts) != 1 || w.starts[0].Name != "web-pr4" || !strings.Contains(w.starts[0].Prompt, "are failing.") || !strings.Contains(w.starts[0].Prompt, "gh pr checks 4, fix it and push.") {
		t.Fatalf("%+v", w.starts)
	}
}

func TestChangesOnGitHubShowGhsAnswerAndAskForTheListAgain(t *testing.T) {
	h, w := prMenu(t, "#4 - broken", func(w *fakeWorld) { w.outputOut = "77\n" })
	asks := len(w.prAsks)
	h.choose("rerun")
	if strings.Join(w.outputs, "|") != "gh run list --repo o/web --branch fix --status failure -L 1 --json databaseId -q .[0].databaseId|gh run rerun 77 --failed --repo o/web" {
		t.Fatalf("%v", w.outputs)
	}
	if !strings.Contains(h.screen(), "re-running the failed checks of #4 ...") || !strings.Contains(h.screen(), "77") {
		t.Fatalf("%s", h.screen())
	}
	if len(w.prAsks) != asks+1 || !w.prAsks[asks] {
		t.Fatal("the pull requests are asked for again, now")
	}
	h, w = prMenu(t, "#4 - broken", nil)
	h.choose("ready")
	if strings.Join(w.outputs, "|") != "gh pr ready 4 --repo o/web" {
		t.Fatalf("%v", w.outputs)
	}
	for act, c := range map[string][2]string{"merge": {"Merge #9 of o/api (squash)? [y/N]", "gh pr merge 9 --repo o/api --squash"},
		"close": {"Close #9 of o/api without merging? [y/N]", "gh pr close 9 --repo o/api"}} {
		h, w = prMenu(t, "#9 - a change", nil)
		h.choose(act)
		if h.title() != c[0] {
			t.Errorf("%s asks %q", act, h.title())
		}
		h.key("x")
		if len(w.outputs) != 0 {
			t.Errorf("%s: anything but y changes nothing", act)
		}
		h.click("#9 - a change", tea.MouseRight)
		h.choose(act)
		h.key("y")
		if strings.Join(w.outputs, "|") != c[1] {
			t.Errorf("%s ran %v", act, w.outputs)
		}
	}
}

func TestThePullRequestsSectionMenu(t *testing.T) {
	h, w := prMenu(t, "pull requests me", nil)
	golden(t, "menu-section.txt", h)
	h.choose("all")
	if strings.Join(w.browsed, ",") != "https://github.com/pulls" {
		t.Fatalf("%v", w.browsed)
	}
	for act, want := range map[string][2]int{"prdn": {4, 9}, "prup": {2, 11}, "prless": {3, 9}, "prmore": {3, 11}, "prtoggle": {3, 0}} {
		h, w = prMenu(t, "pull requests me", nil)
		h.choose(act)
		if w.layout.PRGap != want[0] || w.layout.PRMax != want[1] {
			t.Errorf("%s: gap %d max %d", act, w.layout.PRGap, w.layout.PRMax)
		}
	}
	h, w = prMenu(t, "pull requests me", nil)
	asks := len(w.prAsks)
	h.choose("refresh")
	if len(w.prAsks) != asks+1 || !w.prAsks[asks] {
		t.Fatal("refresh asks GitHub now")
	}
	h, _ = prMenu(t, "pull requests me", nil)
	h.choose("layout")
	if !strings.HasPrefix(h.title(), "sidebar layout") {
		t.Fatalf("%q", h.title())
	}
}

func TestARowThatIsGoneHasNoMenu(t *testing.T) {
	h, _ := open(t, nil)
	m := h.m.(Model)
	for _, key := range []string{"fx/nope", "+pr/https://nope", "nope/", "+sess:up/", "-/", ""} {
		if cmd := m.rowMenu(key); cmd != nil || m.ov != nil {
			t.Fatalf("%q opened a menu", key)
		}
	}
}

func TestTheWebMenuWhenTheRemoteIsOff(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) { w.remote.Allow = "me@example.com" })
	h.key("w")
	golden(t, "prompt-remote.txt", h)
	h.key("enter")
	if strings.Join(w.iroosts, "|") != "remote on --allow me@example.com" {
		t.Fatalf("%v", w.iroosts)
	}
	h, w = open(t, nil)
	h.key("w")
	w.iroostOut = "remote: on\n  url: https://x\n"
	h.key("enter")
	if strings.Join(w.iroosts, "|") != "remote on" || !strings.Contains(h.screen(), "url: https://x") {
		t.Fatalf("nothing typed: this machine's login. %v\n%s", w.iroosts, h.screen())
	}
	h, w = open(t, nil)
	h.key("w")
	h.key("esc")
	if len(w.iroosts) != 0 {
		t.Fatal("esc keeps it off")
	}
}

func TestTheWebMenuWhenTheRemoteIsOn(t *testing.T) {
	on := func(w *fakeWorld) {
		w.remote = Remote{On: true, URL: "https://m.ts.net/u/", Password: "pw", Browsers: 2, Expires: time.Date(2026, 1, 2, 17, 30, 0, 0, time.Local)}
	}
	h, w := open(t, on)
	h.key("w")
	golden(t, "menu-web.txt", h)
	h.choose("url")
	if strings.Join(w.copied, ",") != "https://m.ts.net/u/" || !strings.Contains(h.lines()[29], "copied the URL") {
		t.Fatalf("%v %q", w.copied, h.lines()[29])
	}
	h.fire(settleMsg{})
	if !strings.Contains(h.lines()[29], "[↻]") {
		t.Fatalf("the footer comes back: %q", h.lines()[29])
	}
	h.key("w")
	h.choose("password")
	if strings.Join(w.copied, ",") != "https://m.ts.net/u/,pw" || !strings.Contains(h.lines()[29], "copied the password") {
		t.Fatalf("%v", w.copied)
	}
	h.key("w")
	w.iroostOut = "signed in: none\nbrowsers open now: 2"
	h.choose("who")
	if strings.Join(w.iroosts, "|") != "remote who" || !strings.Contains(h.screen(), "browsers open now: 2") {
		t.Fatalf("%v", w.iroosts)
	}
	h.key("space")
	for act, q := range map[string]string{"off": "2 browsers will be logged out. Turn it off? [y/N]", "rotate": "2 browsers will be logged out. Rotate the password? [y/N]"} {
		h, w = open(t, on)
		h.key("w")
		h.choose(act)
		if h.title() != q {
			t.Errorf("%s asks %q", act, h.title())
		}
		h.key("y")
		if strings.Join(w.iroosts, "|") != "remote "+act {
			t.Errorf("%s ran %v", act, w.iroosts)
		}
	}
	h, w = open(t, func(w *fakeWorld) { on(w); w.remote.Browsers = 0 })
	h.key("w")
	if !strings.HasSuffix(h.title(), "· 0 browsers") {
		t.Fatalf("%q", h.title())
	}
	h.choose("off")
	if strings.Join(w.iroosts, "|") != "remote off" {
		t.Fatalf("nobody to log out: no question. %v", w.iroosts)
	}
	h, _ = open(t, func(w *fakeWorld) { on(w); w.remote.Browsers = 1; w.browser = true })
	h.key("w")
	if got := strings.Join(h.choices(), " "); got != "url password who cancel" || !strings.HasSuffix(h.title(), "· 1 browser") {
		t.Fatalf("a browser's panel never switches off the remote it uses: %s (%q)", got, h.title())
	}
}

func TestAWaitCanBeLeftAndItsResultIsThenDropped(t *testing.T) {
	w := newWorld(t)
	rich(w)
	h := start(t, w, nil)
	m := h.m.(Model)
	cmd := m.busy("slow…", func() func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd { m.note("arrived"); return nil }
	})
	h.m = m
	if !strings.Contains(h.screen(), "slow…") || !strings.Contains(h.screen(), "esc stops waiting") {
		t.Fatalf("%s", h.screen())
	}
	h.key("x")
	h.send(tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseLeft})
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if !strings.Contains(h.screen(), "slow…") {
		t.Fatal("only esc leaves a wait")
	}
	h.key("esc")
	h.key("m") // another overlay meanwhile
	h.run(cmd)
	if h.title() != "api" {
		t.Fatalf("a result nobody waits for is not shown: %q", h.title())
	}
	h.key("esc")
	h.run(cmd)
	if h.title() != "" {
		t.Fatalf("nor over the list: %q", h.title())
	}
	h.send(doneMsg{seq: m.ovSeq})
	_ = errors.New
}
