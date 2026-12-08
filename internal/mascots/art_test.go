package mascots

import (
	"bytes"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
)

func TestMilestonesComeFromPetsAndFinishedTasks(t *testing.T) {
	for _, c := range []struct {
		pets, tasks int
		want        Milestone
		mark        string
	}{
		{0, 0, MilestoneNone, ""}, {9, 9, MilestoneNone, ""},
		{10, 0, MilestoneStar, "★"}, {0, 10, MilestoneStar, "★"},
		{99, 24, MilestoneStar, "★"}, {0, 25, MilestoneGem, "♦"},
		{0, 49, MilestoneGem, "♦"}, {0, 50, MilestoneCrown, "♛"}, {200, 500, MilestoneCrown, "♛"},
	} {
		got := MilestoneFor(c.pets, c.tasks)
		if got != c.want || MilestoneMark(got) != c.mark {
			t.Errorf("%d pets %d tasks: %v %q, want %v %q", c.pets, c.tasks, got, MilestoneMark(got), c.want, c.mark)
		}
	}
}

func TestEveryMilestoneIsDrawnOnThePictureAtTheTopLeft(t *testing.T) {
	reg := Default()
	p := reg.Pack("cats")
	c := p.Characters[0]
	plain := Render(p, c, RenderOpts{State: StatePerk})
	var seen []Grid
	for _, m := range []Milestone{MilestoneStar, MilestoneGem, MilestoneCrown} {
		g := Render(p, c, RenderOpts{State: StatePerk, Milestone: m})
		if g == plain {
			t.Fatalf("%v is not drawn", m)
		}
		for y := range GridH {
			for x := range GridW {
				if g[y][x] != plain[y][x] && (x > 4 || y > 2) {
					t.Fatalf("%v draws outside the corner at %d,%d", m, x, y)
				}
			}
		}
		seen = append(seen, g)
	}
	if seen[0] == seen[1] || seen[1] == seen[2] {
		t.Fatal("each milestone has its own badge")
	}
}

func TestEveryStateIsDrawnDifferentlyFromRest(t *testing.T) {
	p := Default().Pack("birds")
	c := p.Characters[0]
	rest := Render(p, c, RenderOpts{State: StatePerk})
	for _, o := range Tour() {
		if o.State == StateWork && o.Frame == 0 {
			continue // working is the mascot as it is; its second frame moves
		}
		if Render(p, c, o) == rest {
			t.Errorf("%+v looks like a mascot at rest", o)
		}
	}
	if Render(p, c, RenderOpts{State: StateWork, Perk: true}) == Render(p, c, RenderOpts{State: StateWork}) {
		t.Error("the pointer over it changes a working mascot")
	}
	if Render(p, c, RenderOpts{State: StateIdle, Perk: true}) != Render(p, c, RenderOpts{State: StateIdle}) {
		t.Error("a sleeping mascot does not wake for the pointer")
	}
}

func TestHalfBlocksAreThreeLinesOfTenCellsAndTransparentWhereThereIsNothing(t *testing.T) {
	var g Grid
	// A cell is 2x4 pixels: each half averages 2x2.
	g[0][0], g[2][0] = color.NRGBA{R: 200, A: 255}, color.NRGBA{B: 100, A: 255} // a whole cell
	g[4][2] = color.NRGBA{G: 50, A: 255}                                        // the top half only
	g[10][4] = color.NRGBA{G: 90, A: 255}                                       // the bottom half only
	lines := Blocks(g)
	if len(lines) != Lines {
		t.Fatalf("%d lines", len(lines))
	}
	if !strings.Contains(lines[0], "38;2;200;0;0;48;2;0;0;100m▀") {
		t.Errorf("both halves: %q", lines[0])
	}
	if !strings.Contains(lines[1], "38;2;0;50;0m▀") || !strings.Contains(lines[2], "38;2;0;90;0m▄") {
		t.Errorf("one half each: %q %q", lines[1], lines[2])
	}
	if !strings.Contains(lines[0], "\x1b[0m ") {
		t.Errorf("an empty cell is a blank: %q", lines[0])
	}
}

func TestDownsampleAveragesTheOpaquePixelsOfEachBlock(t *testing.T) {
	var g Grid
	g[0][0], g[0][1] = color.NRGBA{R: 100, A: 255}, color.NRGBA{R: 200, A: 255}
	g[1][0] = color.NRGBA{R: 255, A: 10} // nearly transparent: ignored
	ds := downsample(g)
	if ds[0][0] != (color.NRGBA{R: 150, A: 255}) {
		t.Fatalf("%+v", ds[0][0])
	}
	if ds[0][1].A != 0 {
		t.Fatal("nothing there")
	}
}

func TestThePNGIsA240By144PictureWithTheSpriteScaledElevenTimes(t *testing.T) {
	var g Grid
	g[GridH-1][GridW/2] = color.NRGBA{R: 1, G: 2, B: 3, A: 255}
	img, err := png.Decode(bytes.NewReader(PNG(g)))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 240 || b.Dy() != 144 {
		t.Fatalf("%v", b)
	}
	x, y := 10+GridW/2*11+5, 144-11+5
	if r, gg, b, a := img.At(x, y).RGBA(); r>>8 != 1 || gg>>8 != 2 || b>>8 != 3 || a>>8 != 255 {
		t.Fatalf("%d %d %d %d", r, gg, b, a)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatal("transparent elsewhere")
	}
}

func TestACharactersTagIsItsNumberItsFirstNameAndItsSpecies(t *testing.T) {
	for _, c := range []struct {
		char Character
		want string
	}{
		{Character{ID: 7, Name: "Coral Tabby", Species: "Tabby"}, "#07 coral · tabby"},
		{Character{ID: 3, Name: "Pip", Species: "pip"}, "#03 pip"},
		{Character{ID: 12, Name: "", Species: "Heron"}, "#12 heron"},
		{Character{ID: 1, Name: "Moss Finch", Species: "Finch"}, "#01 moss · finch"},
	} {
		if got := c.char.Tag(); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

func TestTheActiveThemeComesFromTheEnvironmentThenTheFileThenPokemon(t *testing.T) {
	s := Store{ConfigDir: t.TempDir()}
	if got := s.ActiveTheme(""); got != "pokemon" {
		t.Fatalf("%q", got)
	}
	s.SetActiveTheme("space")
	if got := s.ActiveTheme(" "); got != "space" {
		t.Fatalf("%q", got)
	}
	if got := s.ActiveTheme("ocean"); got != "ocean" {
		t.Fatalf("the environment wins: %q", got)
	}
	s.SetActiveTheme("")
	if got := s.ActiveTheme(""); got != "space" {
		t.Fatalf("an empty theme is no change: %q", got)
	}
	if got := (Store{}).ActiveTheme(""); got != "pokemon" {
		t.Fatal("no folder, no file")
	}
	(Store{}).SetActiveTheme("x") // nowhere to write: nothing happens
}

func TestCountingSeveralEventsKeepsTheNewOnesAndPassesOtherKindsThrough(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	at := time.Unix(5_000_000, 0)
	events := []Event{
		{Kind: Finished, Profile: "fx", Session: "a", At: at},
		{Kind: Finished, Profile: "fx", Session: "a", At: at}, // the same end, seen twice in one batch
		{Kind: Merged, Profile: "fx", Session: "b"},
		{Kind: Finished, Profile: "fx", Session: "c", At: at},
	}
	got := s.CountTasks(events)
	if len(got) != 3 || got[0].Session != "a" || got[1].Kind != Merged || got[2].Session != "c" {
		t.Fatalf("%+v", got)
	}
}

func TestRefsListEverySessionWithItsFolderAndBranch(t *testing.T) {
	rows := []collect.Rows{{Profile: "fx", Sessions: []collect.Session{{Name: "api", Dir: "/r/api", Branch: "feat"}, {Name: "sh"}}}, {Profile: "srv"}}
	got := Refs(rows)
	if len(got) != 2 || got[0] != (Ref{"fx", "api", "api", "feat"}) || got[1] != (Ref{"fx", "sh", "", ""}) {
		t.Fatalf("%+v", got)
	}
}
