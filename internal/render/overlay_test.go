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

func TestOverlayCutsTheStartOfATypedLineOneCellTooLong(t *testing.T) {
	o := Overlay{Input: true, Prompt: "exactly 18 cells: "} // with the gutter and the cursor: 21
	if got := ansi.Strip(o.Frame(20, 3).Lines[0]); got != "…exactly 18 cells:  " {
		t.Fatalf("%q", got)
	}
}

func TestOverlayTextStartsAtItsFirstLineAndWrapsInTheNarrowestWindow(t *testing.T) {
	o := Overlay{Body: []string{"one", "two", "three"}}
	for _, scroll := range []int{0, -3} {
		o.Scroll = scroll
		if got := ansi.Strip(o.Frame(20, 4).Lines[1]); got != "  one" {
			t.Errorf("scroll %d: the first line is %q", scroll, got)
		}
	}
	if got := (Overlay{Body: []string{"ab"}}).body(1); len(got) != 2 {
		t.Errorf("a window one cell wide still wraps: %q", got)
	}
}

func TestOverlayMaxScroll(t *testing.T) {
	o := Overlay{Body: []string{"one", "two", "three"}}
	if got := o.MaxScroll(20, 4); got != 0 {
		t.Errorf("text that fits does not scroll: %d", got)
	}
	if got := o.MaxScroll(20, 3); got != 1 {
		t.Errorf("three lines in two: %d", got)
	}
	if got := o.MaxScroll(20, 0); got != 3 {
		t.Errorf("no room at all: every line is out of sight, got %d", got)
	}
}

func TestOverlayOnlyAChoicesLineIsAChoice(t *testing.T) {
	o := Overlay{Body: []string{"text"}, Choices: []Choice{{ID: "a", Line: Line{{"a", Plain}}}, {ID: "b", Line: Line{{"b", Plain}}}},
		Preview: []string{"p1", "p2"}}
	f := o.Frame(20, 8) // rule, text, a, b, 1 blank, rule, p1, p2
	for y, want := range []int{-1, -1, 0, 1, -1, -1, -1, -1} {
		i, ok := f.ChoiceAt(y)
		if ok != (want >= 0) || (ok && i != want) {
			t.Errorf("line %d (%q): choice %d %v, want %d", y, ansi.Strip(f.Lines[y]), i, ok, want)
		}
	}
}

func TestOverlayAFullListLeavesThePreviewItsLines(t *testing.T) {
	var o Overlay
	for i := range 9 {
		o.Choices = append(o.Choices, Choice{ID: string(rune('a' + i)), Line: Line{{string(rune('a' + i)), Plain}}})
	}
	o.Preview = []string{"p1", "p2"}
	f := o.Frame(20, 6) // rule, 2 choices, rule, p1, p2
	if got := otext(f); !strings.HasSuffix(got, "  p1|\n  p2|\n") || strings.Count(got, strings.Repeat("─", 20)) != 2 {
		t.Errorf("%q", got)
	}
}

func TestAtReadsALinesRecord(t *testing.T) {
	rows := []int{3, -1, 0}
	for y, want := range map[int]int{0: 3, 2: 0} {
		if i, ok := at(rows, y); !ok || i != want {
			t.Errorf("line %d: %d %v, want %d", y, i, ok, want)
		}
	}
	for _, y := range []int{-1, 1, 3} {
		if i, ok := at(rows, y); ok || i != 0 {
			t.Errorf("line %d draws nothing to click: %d %v", y, i, ok)
		}
	}
}

func TestOverlayATallPreviewNeverTakesTheChoicesAway(t *testing.T) {
	art := []string{"a1", "a2", "a3", "a4", "a5", "a6"}
	o := Overlay{Input: true, Prompt: "theme › ", Selected: 1, Preview: art,
		Choices: []Choice{{ID: "x", Line: Line{{"one", Plain}}}, {ID: "y", Line: Line{{"two", Plain}}}, {ID: "z", Line: Line{{"three", Plain}}}}}
	f := o.Frame(40, 8)
	text := otext(f)
	if len(f.Lines) != 8 || !strings.Contains(text, "two") {
		t.Fatalf("the highlighted choice must stay in sight in a short window:\n%s", text)
	}
	if !strings.Contains(otext(o.Frame(40, 20)), "a6") {
		t.Fatal("a tall window shows the whole preview")
	}
}

func TestOverlayAPreviewIsDrawnWhenTheChoicesKeepTwoLinesAndDroppedWhenOne(t *testing.T) {
	o := Overlay{Selected: 0, Preview: []string{"p1", "p2"},
		Choices: []Choice{{ID: "x", Line: Line{{"one", Plain}}}, {ID: "y", Line: Line{{"two", Plain}}}, {ID: "z", Line: Line{{"three", Plain}}}}}
	// rule on top, 2 choices, rule, p1, p2: the smallest window that keeps both.
	if text := otext(o.Frame(20, 6)); !strings.Contains(text, "p2") || !strings.Contains(text, "two") {
		t.Fatalf("two choice lines and the whole preview:\n%s", text)
	}
	if text := otext(o.Frame(20, 5)); strings.Contains(text, "p1") || strings.Contains(text, "p2") || !strings.Contains(text, "two") {
		t.Fatalf("one line short: no preview at all, the choices stay:\n%s", text)
	}
}
