package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func otext(f OverlayFrame) string {
	var b strings.Builder
	for _, l := range f.Lines {
		b.WriteString(ansi.Strip(l) + "|\n")
	}
	return b.String()
}

func menuFixture() Overlay {
	return Overlay{Title: []string{" iroost menu"}, Selected: 1, Choices: []Choice{
		{ID: "opus", Line: Line{{"+ new Opus session          (n)", Plain}}},
		{ID: "layout", Line: Line{{"⇅ layout: sections & gaps   (l)", Plain}}},
		{ID: "quit", Line: Line{{"✕ quit panel                (q)", Red}}},
		{ID: "cancel", Line: Line{{"cancel", Dim}}},
	}}
}

func TestOverlayFrameOfAMenu(t *testing.T) {
	f := menuFixture().Frame(40, 8)
	golden(t, "overlay-menu.txt", otext(f))
	golden(t, "overlay-menu.ansi", strings.Join(f.Lines, "\n")+"\n")
}

func TestOverlayFrameOfAPromptWithChoicesAndAPreview(t *testing.T) {
	o := Overlay{Input: true, Prompt: "new opus on fx › ", Query: "bil", Title: []string{"type a name ↵ or click a repo", "repos open in their own folder"},
		Choices: []Choice{{ID: "billing", Line: Line{{"billing", Plain}}}, {ID: "mobile-billing", Line: Line{{"mobile-billing", Plain}}}},
		Preview: []string{"art 1", "art 2", "art 3"}}
	golden(t, "overlay-prompt.txt", otext(o.Frame(40, 12)))
}

func TestOverlayFrameOfAMessageScrollsItsText(t *testing.T) {
	o := Overlay{Title: []string{" keys"}, Body: []string{"one", "two", "three", "a line that is much longer than the window is wide", "five", "six"}, Scroll: 1}
	f := o.Frame(20, 6)
	golden(t, "overlay-message.txt", otext(f))
	if o.MaxScroll(20, 6) != 4 {
		t.Fatalf("8 wrapped lines in 4: the last scroll position is 4, got %d", o.MaxScroll(20, 6))
	}
}

func TestOverlayFrameHasExactlyTheWindowsLinesAndNeverALongerOne(t *testing.T) {
	for _, size := range [][2]int{{40, 8}, {12, 5}, {80, 30}, {40, 2}, {5, 1}, {40, 0}} {
		o := menuFixture()
		o.Preview = []string{"p"}
		f := o.Frame(size[0], size[1])
		if len(f.Lines) != size[1] {
			t.Fatalf("%v: %d lines", size, len(f.Lines))
		}
		for y, line := range f.Lines {
			if w := ansi.StringWidth(line); w > size[0] {
				t.Fatalf("%v: line %d is %d cells", size, y, w)
			}
		}
	}
}

func TestOverlayAClickLandsOnTheChoiceDrawnThere(t *testing.T) {
	f := menuFixture().Frame(40, 8)
	for y, want := range map[int]int{2: 0, 3: 1, 5: 3} {
		if i, ok := f.ChoiceAt(y); !ok || i != want {
			t.Fatalf("line %d: choice %d %v, want %d", y, i, ok, want)
		}
	}
	for _, y := range []int{-1, 0, 1, 6, 7, 99} {
		if _, ok := f.ChoiceAt(y); ok {
			t.Fatalf("line %d is no choice", y)
		}
	}
}

func TestOverlayKeepsTheHighlightedChoiceInALongList(t *testing.T) {
	var o Overlay
	for i := 0; i < 30; i++ {
		o.Choices = append(o.Choices, Choice{ID: string(rune('a' + i)), Line: Line{{strings.Repeat(string(rune('a'+i)), 3), Plain}}})
	}
	o.Title = []string{"t"}
	o.Selected = 20
	f := o.Frame(20, 7) // 5 lines of choices: 16 to 20
	if i, ok := f.ChoiceAt(6); !ok || i != 20 {
		t.Fatalf("the last line shows choice %d %v", i, ok)
	}
	if i, _ := f.ChoiceAt(2); i != 16 {
		t.Fatalf("the first line shows choice %d", i)
	}
	if !strings.HasPrefix(ansi.Strip(f.Lines[6]), "▌ uuu") {
		t.Fatalf("%q", ansi.Strip(f.Lines[6]))
	}
}

func TestOverlayKeepsWhatIsTypedInSightWhenTheLineIsLongerThanTheWindow(t *testing.T) {
	o := Overlay{Input: true, Prompt: "Rename a-very-long-session-name to: ", Query: "short"}
	got := ansi.Strip(o.Frame(20, 3).Lines[0])
	if got != "…ion-name to: short " || ansi.StringWidth(o.Frame(20, 3).Lines[0]) != 20 {
		t.Fatalf("%q (%d cells)", got, ansi.StringWidth(o.Frame(20, 3).Lines[0]))
	}
	o.Query = ""
	o.Prompt = "exactly 17 cells:" // two of gutter, the text and the cursor: 20
	if got := ansi.Strip(o.Frame(20, 3).Lines[0]); got != "  exactly 17 cells: " {
		t.Fatalf("a line that fits is not cut: %q", got)
	}
}
