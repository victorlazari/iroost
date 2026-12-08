package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/theme"
)

func playing() *Music {
	return &Music{Playing: true, Name: "Weird Fishes / Arpeggi", Artist: "Radiohead", Album: "In Rainbows", Pos: 65, Dur: 318,
		Volume: 80, Cover: []string{"11111111", "22222222", "33333333", "44444444"}}
}

func TestTheMusicBlockSitsAboveTheMenuLine(t *testing.T) {
	f := Build(fixture()).Frame(View{Width: 56, Height: 34, Selected: 1, Status: "↻", Music: playing()})
	golden(t, "frame-music.txt", text(f))
	if len(f.Lines) != 34 {
		t.Fatalf("%d lines", len(f.Lines))
	}
	if f.Footer(3, 33) != FooterMenu || f.Footer(14, 33) != FooterRefresh {
		t.Fatal("the menu line is still the last one")
	}
}

func TestANarrowPanelOrNoCoverGivesTheShortBlock(t *testing.T) {
	mu := playing()
	mu.Playing, mu.Volume = false, -1
	narrow := Build(fixture()).Frame(View{Width: 39, Height: 20, Status: "↻", Music: mu})
	got := strings.Split(text(narrow), "\n")[16:20]
	want := []string{
		"   ♪ Weird Fishes / Arpeggi · Radi…|",
		"   1:05 ━━━━─────────────────── 5:18|",
		"    ⏮  ▶  ⏭  |",
		"   [≡ menu]  [↻] |",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d\n got %q\nwant %q", i, got[i], want[i])
		}
	}
	mu.Cover = nil
	if n := MusicLines(56, mu); n != 3 {
		t.Fatalf("no cover: %d lines", n)
	}
	if MusicLines(56, playing()) != 5 || MusicLines(56, nil) != 0 || MusicLines(39, playing()) != 3 {
		t.Fatal("five lines with a cover, none without music")
	}
}

func TestTheListGivesTheBlockItsLines(t *testing.T) {
	l := Build(fixture())
	plain := l.Frame(View{Width: 56, Height: 20})
	with := l.Frame(View{Width: 56, Height: 20, Offset: 1 << 20, Music: playing()})
	if got, want := with.Offset, l.Height()-(20-4-5); got != want {
		t.Fatalf("the last screenful starts at %d, want %d", got, want)
	}
	if _, ok := with.ItemAt(14); ok {
		t.Fatal("the block's lines belong to no row")
	}
	if _, ok := plain.ItemAt(14); !ok {
		t.Fatal("without it they are the list's")
	}
}

func TestClicksOnTheBlockAreItsButtonsAndItsBar(t *testing.T) {
	mu := playing()
	f := Build(fixture()).Frame(View{Width: 56, Height: 34, Music: mu})
	lines := make([]string, len(f.Lines))
	for i, l := range f.Lines {
		lines[i] = ansi.Strip(l)
	}
	col := func(line int, what string) int {
		t.Helper()
		i := strings.Index(lines[line], what)
		if i < 0 {
			t.Fatalf("no %q in %q", what, lines[line])
		}
		return ansi.StringWidth(lines[line][:i])
	}
	for what, want := range map[string]MusicPart{"⏮": MusicPrev, "⏸": MusicPlay, "⏭": MusicNext} {
		if got, _ := f.Music(col(31, what), 31); got != want {
			t.Errorf("%s: got %v", what, got)
		}
	}
	if got, _ := f.Music(col(31, "vol"), 31); got != NotMusic {
		t.Errorf("the volume is no button: %v", got)
	}
	if got, _ := f.Music(col(31, "⏮"), 30); got != NotMusic {
		t.Errorf("the album's line is no button: %v", got)
	}
	// The bar is 40 cells for 318 s: a click on its cell 10 seeks to 79 s.
	start := col(32, "━")
	if strings.Count(lines[32], "━")+strings.Count(lines[32], "─") != 40 {
		t.Fatalf("%q", lines[32])
	}
	if part, secs := f.Music(start+10, 32); part != MusicSeek || secs != 79 {
		t.Errorf("got %v %d", part, secs)
	}
	if part, secs := f.Music(start, 32); part != MusicSeek || secs != 0 {
		t.Errorf("got %v %d", part, secs)
	}
	for _, x := range []int{start - 1, start + 40} {
		if part, _ := f.Music(x, 32); part != NotMusic {
			t.Errorf("column %d is beside the bar: %v", x, part)
		}
	}
	if part, _ := f.Music(start, 33); part != NotMusic {
		t.Error("the menu line is not the block's")
	}
	if part, _ := Build(fixture()).Frame(View{Width: 56, Height: 34}).Music(start, 32); part != NotMusic {
		t.Error("no block, no buttons")
	}
}

func TestTheBarFillsWithTheTrack(t *testing.T) {
	for _, c := range []struct{ pos, dur, fill int }{{0, 318, 0}, {159, 318, 20}, {318, 318, 40}, {999, 318, 40}, {5, 0, 40}} {
		mu := playing()
		mu.Pos, mu.Dur = c.pos, c.dur
		f := Build(fixture()).Frame(View{Width: 56, Height: 34, Music: mu})
		if got := strings.Count(ansi.Strip(f.Lines[32]), "━"); got != c.fill {
			t.Errorf("%+v: %d cells filled: %q", c, got, ansi.Strip(f.Lines[32]))
		}
	}
}

func TestACoverNeedsFortyColumns(t *testing.T) {
	if MusicLines(40, playing()) != 5 {
		t.Error("40 columns: the cover fits")
	}
}

func TestTheBlockShowsAMutedVolumeAndNeverANegativePosition(t *testing.T) {
	mu := playing()
	mu.Volume, mu.Pos = 0, -5
	b := mu.layout(theme.Terminal, 56)
	if got := ansi.Strip(b.lines[3]); !strings.HasSuffix(got, " vol 0%") {
		t.Errorf("%q", got)
	}
	if got := ansi.Strip(b.lines[4]); !strings.HasPrefix(got, "   0:00 ") {
		t.Errorf("%q", got)
	}
}

func TestTheBlockCutsLongNamesToTheRoomBesideTheCover(t *testing.T) {
	mu := playing()
	long := strings.Repeat("abcdefghij", 6)
	mu.Name, mu.Artist, mu.Album = long, long, long
	b := mu.layout(theme.Terminal, 56) // 52 columns: 3 of gutter, 8 of cover, a space, then 40
	want := []string{
		"   11111111 ♪ " + long[:37] + "…",
		"   22222222 " + long[:39] + "…",
		"   33333333 " + long[:39] + "…",
	}
	for i, w := range want {
		if got := ansi.Strip(b.lines[i]); got != w {
			t.Errorf("line %d\n got %q\nwant %q", i, got, w)
		}
	}
}

func TestAButtonTakesACellToEachSide(t *testing.T) {
	b := playing().layout(theme.Terminal, 56)
	for x, want := range map[int]MusicPart{b.prev - 1: MusicPrev, b.prev + 1: MusicPrev, b.play - 1: MusicPlay, b.play + 1: MusicPlay,
		b.next - 1: MusicNext, b.next + 1: MusicNext, b.prev - 2: NotMusic, b.next + 2: NotMusic} {
		if got, secs := b.hit(x, b.buttons); got != want || secs != 0 {
			t.Errorf("column %d: %v %d, want %v", x, got, secs, want)
		}
	}
}

func TestClicksOnTheShortBlock(t *testing.T) {
	mu := playing()
	mu.Cover = nil
	f := Build(fixture()).Frame(View{Width: 56, Height: 34, Music: mu}) // title 30, bar 31, buttons 32, menu 33
	b := mu.layout(theme.Terminal, 56)
	if part, secs := f.Music(b.barAt+b.barW/2, 31); part != MusicSeek || secs != 159 {
		t.Errorf("the bar's middle: %v %d", part, secs)
	}
	if part, _ := f.Music(b.play, 32); part != MusicPlay {
		t.Errorf("the play button: %v", part)
	}
	if part, secs := f.Music(b.play, 30); part != NotMusic || secs != 0 {
		t.Errorf("the title: %v %d", part, secs)
	}
	if part, _ := f.Music(b.barAt+b.barW-1, 32); part != NotMusic {
		t.Errorf("under the bar is no bar: %v", part)
	}
}
