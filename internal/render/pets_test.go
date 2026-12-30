package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func petsFixture(mode PetMode) Data {
	d := fixture()
	d.Pets = Pets{Mode: mode, SleepAfter: 180, Of: map[string]Pet{
		"fx/billing-portal": {Number: 1, Awake: []string{"AAAAAAAAAA", "BBBBBBBBBB", "CCCCCCCCCC"}, Asleep: []string{"aaaaaaaaaa", "bbbbbbbbbb", "cccccccccc"}},
		"fx/atlas":          {Number: 25},
		"fx/calm":           {Number: 143, Awake: []string{"AAAAAAAAAA", "BBBBBBBBBB", "CCCCCCCCCC"}, Asleep: []string{"zzzzzzzzzz", "zzzzzzzzzz", "zzzzzzzzzz"}},
		"fx/a-very-long-session-name-that-will-not-fit-the-row": {Number: 7},
	}}
	return d
}

func item(t *testing.T, l List, key string) Item {
	t.Helper()
	for _, it := range l.Items {
		if it.Key == key {
			return it
		}
	}
	t.Fatalf("no row %s", key)
	return Item{}
}

// The text cards are the zsh panel's: the mood at the right of the task, the Pokémon's tag at the right of the place.
func TestTextModePutsTheMoodAndTheTagOnTheCard(t *testing.T) {
	l := Build(petsFixture(PetsText))
	for key, want := range map[string][2]string{
		"fx/billing-portal": {"     Docker dev data export and import               ", "     ⎇ feat/docker-dev-data +3 · bill… #001 bulbasaur"},
		"fx/atlas":          {"     ⧗ Do you want to run make test?                !", "     ⎇ feat/fees +7 · atlas              #025 pikachu"},
		"fx/calm":           {"     no task yet                                  zZz", "     r                                   #143 snorlax"},
		"fx/a-very-long-session-name-that-will-not-fit-the-row": {"     Review the tmux layer and a very long titl…    ✓", "     ⎇ main · garden                    #007 squirtle"},
	} {
		it := item(t, l, key)
		if got := [2]string{it.Lines[1].Text(), it.Lines[2].Text()}; got != want {
			t.Errorf("%s\n got %q\nwant %q", key, got, want)
		}
		if it.Art != nil {
			t.Errorf("%s: text mode has no art", key)
		}
	}
	// A session the theme has no Pokémon for yet (it just appeared) keeps the room for one and names none.
	bye := item(t, l, "fx/bye")
	if got := bye.Lines[2].Text(); got != "     x" {
		t.Errorf("got %q", got)
	}
	if w := bye.Lines[1].Width(); w != 53 {
		t.Errorf("task line %d cells", w)
	}
}

func TestTheMoodsHaveTheirColors(t *testing.T) {
	l := Build(petsFixture(PetsText))
	for key, want := range map[string]Style{"fx/atlas": BoldYellow, "fx/calm": Dim, "fx/a-very-long-session-name-that-will-not-fit-the-row": Green} {
		ln := item(t, l, key).Lines[1]
		if got := ln[len(ln)-1].Style; got != want {
			t.Errorf("%s: style %v", key, got)
		}
	}
}

func TestSpriteModePutsTheArtBesideANarrowerCard(t *testing.T) {
	l := Build(petsFixture(PetsSprite))
	work := item(t, l, "fx/billing-portal")
	if strings.Join(work.Art, "") != "AAAAAAAAAABBBBBBBBBBCCCCCCCCCC" {
		t.Fatalf("%q", work.Art)
	}
	if got := work.Lines[0].Width(); got != 54-11 {
		t.Fatalf("the card is %d cells: the art takes 11 of the 54", got)
	}
	if got := item(t, l, "fx/calm").Art[0]; got != "zzzzzzzzzz" {
		t.Fatalf("an idle session's Pokémon sleeps: %q", got)
	}
	if got := item(t, l, "fx/atlas").Art; len(got) != 3 || !strings.Contains(got[0], "▄████▄") {
		t.Fatalf("no art yet: the ball, got %q", got)
	}
	if strings.Contains(item(t, l, "fx/atlas").Lines[2].Text(), "#025") {
		t.Fatal("the tag is text mode's")
	}
	if item(t, l, "srv/").Art != nil || item(t, l, "+pr/").Art != nil {
		t.Fatal("only sessions have a Pokémon")
	}
}

func TestSpritesNeedRoom(t *testing.T) {
	d := petsFixture(PetsSprite)
	d.Width = 48 // 46 columns of rows, 35 beside the art: under 36, so the tags
	l := Build(d)
	it := item(t, l, "fx/atlas")
	if it.Art != nil || !strings.HasSuffix(it.Lines[2].Text(), "#025 pikachu") {
		t.Fatalf("%q %q", it.Art, it.Lines[2].Text())
	}
	d.Width = 49
	if Build(d).Items[1].Art == nil {
		t.Fatal("36 columns beside the art are enough")
	}
}

func TestOffIsTheListWithoutPokemon(t *testing.T) {
	sameAsZsh(t, "zsh-default.txt", petsFixture(PetsOff))
}

func TestAScrolledSectionKeepsItsBarBesideTheTag(t *testing.T) {
	d := petsFixture(PetsText)
	d.Layout.SessMax = 2
	l := Build(d)
	it := item(t, l, "fx/atlas")
	if got, want := it.Lines[2].Text(), "     ⎇ feat/fees +7 · atlas            #025 pikachu  "; !strings.HasPrefix(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
	for i, ln := range it.Lines {
		if ln.Width() != 54 {
			t.Fatalf("line %d is %d cells", i, ln.Width())
		}
	}
}

func TestTheFrameDrawsTheArtBeforeTheCard(t *testing.T) {
	d := petsFixture(PetsSprite)
	l := Build(d)
	f := l.Frame(View{Width: 56, Height: 30, Selected: 1, Status: "↻"})
	lines := make([]string, len(f.Lines))
	for i, ln := range f.Lines {
		lines[i] = ansi.Strip(ln)
	}
	if got, want := lines[3], "▌ AAAAAAAAAA  ▸▹▹ billing-portal            opus · 12m ●"; got != want {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
	if got, want := lines[4], "▌ BBBBBBBBBB      Docker dev data export and impo…      "; got != want {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
	for i, ln := range lines {
		if ansi.StringWidth(ln) > 56 {
			t.Fatalf("line %d is %d cells wide", i, ansi.StringWidth(ln))
		}
	}
	if i, ok := f.ItemAt(4); !ok || i != 1 {
		t.Fatal("a click on the art is a click on its card")
	}
}

func TestPrintIsTheListForATerminal(t *testing.T) {
	l := Build(petsFixture(PetsSprite))
	out := l.Print(false)
	var want strings.Builder
	for _, line := range strings.SplitAfter(l.Plain(), "\n") {
		_, text, tabbed := strings.Cut(line, "\t") // Plain has each row's key, then a tab
		if !tabbed {
			text = line
		}
		want.WriteString(text)
	}
	if got := ansi.Strip(out); got != want.String() {
		t.Fatalf("\n got %q\nwant %q", got, want.String())
	}
	if !strings.Contains(out, "\x1b[36m▸▹▹\x1b[m") {
		t.Fatalf("in color: %q", out)
	}
	if strings.Contains(out, "AAAAAAAAAA") {
		t.Fatal("the art is the panel's")
	}
}

func TestPrintCanKeepToThePullRequests(t *testing.T) {
	out := ansi.Strip(Build(fixture()).Print(true))
	if !strings.HasPrefix(out, " ↕ pull requests victorlazari · gh · 4 ") || strings.Count(out, "\n") != 17 || strings.Contains(out, "sessions") {
		t.Fatalf("%q", out)
	}
	d := fixture()
	d.PRs = nil
	if Build(d).Print(true) != "" {
		t.Fatal("no pull requests, nothing to print")
	}
}

func TestPrintOfThePullRequestsDropsOnlyTheGapAboveTheFirst(t *testing.T) {
	l := List{Summary: "s", Items: []Item{
		{Key: "fx/api", Gap: 1, Lines: []Line{{{"session", Plain}}}},
		{Key: "+pr/1", Gap: 2, Lines: []Line{{{"one", Plain}}}},
		{Key: "+pr/2", Gap: 1, Lines: []Line{{{"two", Plain}}}},
	}}
	if got := ansi.Strip(l.Print(true)); got != "one\n\ntwo\n" {
		t.Errorf("%q", got)
	}
	if got := ansi.Strip(l.Print(false)); got != "s\n\nsession\n\n\none\n\ntwo\n" {
		t.Errorf("%q", got)
	}
}

func TestArtStandsBesideItsOwnLineUnderAGap(t *testing.T) {
	l := List{Items: []Item{{Key: "fx/api", Gap: 2, Lines: []Line{{{"first", Plain}}, {{"second", Plain}}},
		Art: []string{"ART-ONE", "ART-TWO"}}}}
	f := l.Frame(View{Width: 40, Height: 12})
	for _, c := range [][2]string{{"first", "ART-ONE"}, {"second", "ART-TWO"}} {
		found := false
		for _, line := range f.Lines {
			if s := ansi.Strip(line); strings.Contains(s, c[0]) {
				found = strings.Contains(s, c[1])
			}
		}
		if !found {
			t.Errorf("%s has no %s beside it:\n%s", c[0], c[1], ansi.Strip(strings.Join(f.Lines, "\n")))
		}
	}
}
