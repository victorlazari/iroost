package render

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
)

// screen is a frame's lines, without colors.
func screen(f Frame) string { return ansi.Strip(strings.Join(f.Lines, "\n")) }

func TestPullRequestsStayPutWhileTheSessionsScroll(t *testing.T) {
	d := fixture()
	d.Height = ListHeight(30)
	l := Build(d)
	if l.PinHeight == 0 || !l.PRWindowed {
		t.Fatalf("pinned with its own scrollbar: %d %v", l.PinHeight, l.PRWindowed)
	}
	view := func(l List, offset int) Frame {
		return l.Frame(View{Width: 56, Height: 30, Offset: offset, Status: "↻"})
	}
	top, end := view(l, 0), view(l, 99)
	if end.Offset != l.MaxOffset(30) || end.Offset == 0 {
		t.Fatalf("the sessions scroll: %d, at most %d", end.Offset, l.MaxOffset(30))
	}
	from := func(f Frame) string { return screen(f)[strings.Index(screen(f), "↕ pull requests"):] }
	if from(top) != from(end) {
		t.Fatalf("the pull requests moved with the sessions:\n%s\n---\n%s", screen(top), screen(end))
	}
	// Scrolling the pull requests leaves their heading, and all above it, where they were.
	d.PRScroll = 1
	other := view(Build(d), 0)
	head := func(f Frame) string { return screen(f)[:strings.Index(screen(f), "↕ pull requests")] }
	if head(top) != head(other) || from(top) == from(other) {
		t.Fatalf("only the pull requests scroll:\n%s\n---\n%s", screen(top), screen(other))
	}
	heading := strings.Count(head(top), "\n")
	if top.OverPRs(heading-2) || !top.OverPRs(heading) || top.OverPRs(28) {
		t.Fatalf("the wheel's part starts at the heading, line %d, and ends with the list", heading)
	}
}

func TestAListThatFitsOrIsTooShortPinsNothing(t *testing.T) {
	for _, h := range []int{0, 6, 500} {
		d := fixture()
		d.Height = h
		if l := Build(d); l.PinHeight != 0 {
			t.Errorf("height %d: pinned %d lines", h, l.PinHeight)
		}
	}
}

func TestALongTitleWrapsAtSeventyCellsAndKeepsEveryWord(t *testing.T) {
	title := strings.Repeat("several words of a title ", 6) + strings.Repeat("x", 70)
	for _, w := range []int{54, 90} {
		lines := prLines(prs.PR{Repo: "o/api", Number: "12", Title: title, Updated: "1970-01-01T00:00:00Z"}, time.Unix(7200, 0), w, true)
		rows := lines[:len(lines)-2]
		var text strings.Builder
		for _, ln := range rows {
			if got := len([]rune(strings.TrimRight(ln.Text(), " "))); got > prRowWidth {
				t.Errorf("%d cells in %q", got, ln.Text())
			}
			if ln.Width() != w {
				t.Errorf("padded to %d, got %d", w, ln.Width())
			}
			text.WriteString(strings.TrimSpace(ln.Text()))
		}
		got := strings.ReplaceAll(text.String(), " ", "")
		if want := strings.ReplaceAll("#12 - "+title+" - 2h", " ", ""); got != want {
			t.Errorf("lost text: %q", got)
		}
	}
}

func TestScrollingToTheEndShowsTheLastPullRequestHoweverTall(t *testing.T) {
	list := prList(8)
	for i := range list.PRs {
		list.PRs[i].Title = strings.Repeat("word ", i*5)
	}
	d := Data{Width: 56, Height: 30, PRs: list, PRScroll: 99, Layout: profile.Layout{PRMax: 10}, Now: time.Unix(0, 0),
		Rows: []collect.Rows{{Profile: "fx", Kind: profile.Local, Health: collect.Online}}}
	l := Build(d)
	index(l, "+pr/u8")
	if got := l.Height(); got > 30 {
		t.Fatalf("%d lines in a list of 30", got)
	}
}
