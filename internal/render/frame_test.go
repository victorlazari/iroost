package render

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
)

var update = flag.Bool("update", false, "rewrite the golden frames in testdata")

// golden compares a frame with testdata/NAME; go test ./internal/render -update rewrites the files.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := "testdata/" + name
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run: go test ./internal/render -update)", err)
	}
	if got != string(want) {
		t.Fatalf("%s differs.\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

// text is a frame without its colors, each line ending in | so trailing spaces show.
func text(f Frame) string {
	var b strings.Builder
	for _, l := range f.Lines {
		b.WriteString(ansi.Strip(l) + "|\n")
	}
	return b.String()
}

func index(l List, key string) int {
	for i, it := range l.Items {
		if it.Key == key {
			return i
		}
	}
	return -1
}

func TestFrameOfTheWholePanel(t *testing.T) {
	l := Build(fixture())
	f := l.Frame(View{Width: 56, Height: 40, Selected: index(l, "fx/atlas"), Status: "↻"})
	golden(t, "frame-default.txt", text(f))
	golden(t, "frame-default.ansi", strings.Join(f.Lines, "\n")+"\n")
}

func TestFrameHasExactlyTheWindowsLinesAndNeverALongerOne(t *testing.T) {
	l := Build(fixture())
	for _, size := range [][2]int{{56, 40}, {56, 12}, {30, 20}, {120, 50}, {56, 5}, {56, 3}, {10, 1}} {
		f := l.Frame(View{Width: size[0], Height: size[1], Selected: 1, Status: "↻"})
		if len(f.Lines) != size[1] {
			t.Fatalf("%v: %d lines", size, len(f.Lines))
		}
		for y, line := range f.Lines {
			if w := ansi.StringWidth(line); w > size[0] {
				t.Fatalf("%v: line %d is %d cells: %q", size, y, w, ansi.Strip(line))
			}
		}
	}
}

func TestFrameAfterAResizeUsesTheNewWidth(t *testing.T) {
	d := fixture()
	d.Width = 80
	l := Build(d)
	golden(t, "frame-wide.txt", text(l.Frame(View{Width: 80, Height: 24, Selected: index(l, "fx/billing-portal"), Status: "↻"})))
	d.Width = 44
	l = Build(d)
	golden(t, "frame-narrow.txt", text(l.Frame(View{Width: 44, Height: 16, Selected: index(l, "fx/billing-portal"), Status: "↻"})))
}

func TestFrameNamesTheMachinesThatDoNotAnswerOneNeverHeardFromIncluded(t *testing.T) {
	b := collect.NewBoard()
	b.Landed("fx", profile.Local, fixture().Rows[0].Sessions[:1])
	b.Landed("srv", profile.SSH, fixture().Rows[1].Sessions)
	b.Failed("srv", profile.SSH, now)
	b.Failed("never", profile.SSH, now)
	d := Data{Width: 56, Rows: b.Rows([]string{"never", "fx", "unasked", "srv"}), Layout: profile.Layout{PRGap: 3, PRMax: 10}, Now: now}
	golden(t, "frame-stale.txt", text(Build(d).Frame(View{Width: 56, Height: 14, Selected: 0, Status: "⠹ refreshing…"})))
}

func TestFrameWithNoProfiles(t *testing.T) {
	l := Build(Data{Width: 56, NoProfiles: true, Now: now})
	golden(t, "frame-empty.txt", text(l.Frame(View{Width: 56, Height: 8, Selected: 0, Status: "↻"})))
}

func TestFrameWithProfilesAndNoSessions(t *testing.T) {
	d := Data{Width: 56, Now: now, Rows: []collect.Rows{{Profile: "fx", Kind: profile.Local, Health: collect.Online}}}
	l := Build(d)
	golden(t, "frame-no-sessions.txt", text(l.Frame(View{Width: 56, Height: 8, Selected: -1, Status: "✓ refreshed"})))
}

func TestFrameScrolledShowsTheLinesFromTheOffset(t *testing.T) {
	l := Build(fixture())
	f := l.Frame(View{Width: 56, Height: 12, Selected: index(l, "fx/atlas"), Offset: 5, Status: "↻"})
	golden(t, "frame-offset.txt", text(f))
	if f.Offset != 5 {
		t.Fatalf("offset %d", f.Offset)
	}
	f = l.Frame(View{Width: 56, Height: 12, Offset: 999, Status: "↻"})
	if want := l.Height() - 8; f.Offset != want {
		t.Fatalf("an offset past the end stops at the last screenful: got %d want %d", f.Offset, want)
	}
	if f = l.Frame(View{Width: 56, Height: 200, Offset: 3}); f.Offset != 0 {
		t.Fatalf("a list that fits does not scroll: %d", f.Offset)
	}
}

func TestTheHighlightMarksEveryLineOfTheRowAndOnlyThose(t *testing.T) {
	l := Build(fixture())
	f := l.Frame(View{Width: 56, Height: 40, Selected: index(l, "fx/atlas"), Status: "↻"})
	var marked []int
	for y, line := range f.Lines {
		if strings.HasPrefix(ansi.Strip(line), "▌") {
			marked = append(marked, y)
		}
	}
	if len(marked) != 3 || marked[0] != 6 || marked[2] != 8 {
		t.Fatalf("atlas is the 2nd card: screen lines 6-8, got %v", marked)
	}
	for _, y := range marked {
		if w := ansi.StringWidth(f.Lines[y]); w != 56 {
			t.Fatalf("the highlight fills the row: line %d is %d cells", y, w)
		}
	}
}

func TestAClickLandsOnTheRowUnderIt(t *testing.T) {
	l := Build(fixture())
	f := l.Frame(View{Width: 56, Height: 46, Status: "↻"})
	at := func(y int) string {
		i, ok := f.ItemAt(y)
		if !ok {
			return ""
		}
		return l.Items[i].Key
	}
	bp, last := "fx/billing-portal", "+pr/https://github.com/o/api/pull/12"
	for y, want := range map[int]string{0: "", 1: "", 2: "fx/", 3: bp, 5: bp, 6: "fx/atlas", 17: "fx/bye", 18: "srv/", 19: "srv/", 20: "srv/garden",
		25: "+pr/", 26: "+pr/", 27: "+pr/https://github.com/o/billing-portal/pull/906", 31: "+pr/https://github.com/o/atlas/pull/1398", 40: last, 44: "", 45: "", 46: "", -1: ""} {
		if got := at(y); got != want {
			t.Errorf("line %d: got %q want %q", y, got, want)
		}
	}
	// Scrolled by 4 lines, the same screen line is another row.
	f = l.Frame(View{Width: 56, Height: 12, Offset: 4, Status: "↻"})
	if i, _ := f.ItemAt(2); l.Items[i].Key != "fx/atlas" {
		t.Fatalf("got %q", l.Items[i].Key)
	}
}

func TestAClickOnTheFooterIsTheMenuOrTheRefresh(t *testing.T) {
	l := Build(fixture())
	f := l.Frame(View{Width: 56, Height: 20, Status: "↻"})
	cases := map[[2]int]FooterPart{{3, 19}: FooterMenu, {10, 19}: FooterMenu, {0, 19}: FooterMenu, {12, 19}: FooterRefresh, {14, 19}: FooterRefresh,
		{40, 19}: FooterRefresh, {5, 18}: NotFooter, {5, 10}: NotFooter}
	for xy, want := range cases {
		if got := f.Footer(xy[0], xy[1]); got != want {
			t.Errorf("click at %v: got %v want %v", xy, got, want)
		}
	}
}

func TestSpanAndFitKeepARowInView(t *testing.T) {
	l := Build(fixture())
	top, bottom := l.Span(index(l, "srv/"))
	if top != 17 || bottom != 17 {
		t.Fatalf("srv's heading is line 17 (its blank line above is 16): %d-%d", top, bottom)
	}
	top, bottom = l.Span(index(l, "fx/atlas"))
	if top != 4 || bottom != 6 {
		t.Fatalf("%d-%d", top, bottom)
	}
	if got := Fit(0, 4, 6, 10); got != 0 {
		t.Fatalf("already in view: %d", got)
	}
	if got := Fit(0, 20, 22, 10); got != 13 {
		t.Fatalf("below the view: scroll until its last line shows: %d", got)
	}
	if got := Fit(9, 4, 6, 10); got != 4 {
		t.Fatalf("above the view: scroll until its first line shows: %d", got)
	}
}

func TestTheHeaderSaysWhenTheKeysAreLocked(t *testing.T) {
	l := Build(fixture())
	f := l.Frame(View{Width: 56, Height: 10, Locked: true})
	if !strings.Contains(ansi.Strip(f.Lines[1]), " iroost · 🔒 keys locked ") {
		t.Fatalf("%q", ansi.Strip(f.Lines[1]))
	}
}
