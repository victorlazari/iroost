package render

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"

	"github.com/victorlazari/iroost/internal/theme"
)

// The tests here pin the edges mutation testing found unguarded.

func TestFitCutsAndPadsToExactlyTheWidth(t *testing.T) {
	for in, want := range map[string]string{"ab": "ab ", "abc": "abc", "abcd": "ab…", "": "   "} {
		if got := fit(in, 3); got != want {
			t.Errorf("fit(%q, 3) = %q, want %q", in, got, want)
		}
	}
	if got := fit("abc", -2); got != "" {
		t.Errorf("no room: %q", got)
	}
}

func TestAgoChangesUnitAtTheMinuteTheHourAndTheDay(t *testing.T) {
	for secs, want := range map[int]string{0: "0s", 59: "59s", 60: "1m", 3599: "59m", 3600: "1h", 86399: "23h", 86400: "1d", 200000: "2d"} {
		if got := Ago(secs); got != want {
			t.Errorf("Ago(%d) = %q, want %q", secs, got, want)
		}
	}
}

func TestAScrollbarsThumbNeverCoversTheWholeBar(t *testing.T) {
	// One of two pull requests shows, two lines each: the thumb is one line of the two, top or bottom.
	if b := newBar(1, 2, 0, 2); b != (bar{top: 0, height: 1}) {
		t.Fatalf("at the top: %+v", b)
	}
	if b := newBar(1, 2, 1, 2); b != (bar{top: 1, height: 1}) {
		t.Fatalf("at the bottom: %+v", b)
	}
}

func idle(names ...string) []collect.Session {
	var out []collect.Session
	for _, n := range names {
		out = append(out, collect.Session{Name: n, State: collect.Idle, Dir: "/r/" + n})
	}
	return out
}

func keys(l List) string {
	var k []string
	for _, it := range l.Items {
		k = append(k, it.Key)
	}
	return strings.Join(k, " ")
}

func TestOneUnreadSessionShowsInTheSummary(t *testing.T) {
	d := Data{Width: 56, Rows: []collect.Rows{{Profile: "fx", Kind: profile.Local, Health: collect.Online, Sessions: idle("a", "b")}},
		Unread: map[string]alert.Kind{"fx/a": alert.Done}}
	if got := Build(d).Summary; got != "2 sessions · 0▶ 0⧗ 2· · 1✱" {
		t.Fatalf("summary = %q", got)
	}
	d.Unread = nil
	if got := Build(d).Summary; got != "2 sessions · 0▶ 0⧗ 2·" {
		t.Fatalf("summary = %q", got)
	}
}

func capped(max, scroll int) List {
	return Build(Data{Width: 56, SessScroll: scroll, Layout: profile.Layout{SessMax: max}, Rows: []collect.Rows{
		{Profile: "fx", Kind: profile.Local, Health: collect.Online, Sessions: idle("a", "b")},
		{Profile: "gx", Kind: profile.Local, Health: collect.Online, Sessions: idle("c")},
	}})
}

func TestAsManySessionsAsTheCapNeedNoScrollbar(t *testing.T) {
	l := capped(3, 0)
	if got := keys(l); got != "fx/ fx/a fx/b gx/ gx/c" {
		t.Fatalf("keys = %q", got)
	}
	if strings.ContainsAny(l.Plain(), "┃│") {
		t.Fatalf("a scrollbar beside sessions that all fit:\n%s", l.Plain())
	}
}

func TestTheSessionsStepRowsShowOnlyWhereThereIsMore(t *testing.T) {
	for scroll, want := range map[int]string{
		0: "fx/ fx/a gx/ +sess:dn/",
		1: "+sess:up/ fx/ fx/b gx/ +sess:dn/",
		2: "+sess:up/ fx/ gx/ gx/c",
	} {
		if got := keys(capped(1, scroll)); got != want {
			t.Errorf("scroll %d: keys = %q, want %q", scroll, got, want)
		}
	}
	if l := capped(1, 1); !strings.Contains(l.Plain(), "1 more session ") || !strings.Contains(l.Plain(), "1 earlier session ") {
		t.Fatalf("one above, one below:\n%s", l.Plain())
	}
}

func TestBelowACapTheSecondProfileStillHasItsBlankLine(t *testing.T) {
	l := capped(1, 0)
	if fx, gx := l.Items[index(l, "fx/")], l.Items[index(l, "gx/")]; fx.Gap != 0 || gx.Gap != 1 {
		t.Fatalf("gaps: fx %d, gx %d", fx.Gap, gx.Gap)
	}
}

func prList(n int) *prs.List {
	l := &prs.List{Login: "me", Source: "gh"}
	for i := 0; i < n; i++ {
		l.PRs = append(l.PRs, prs.PR{Repo: "o/api", Number: string(rune('1' + i)), Title: "t", URL: "u" + string(rune('1'+i))})
	}
	return l
}

func TestThePullRequestsStepRowsShowOnlyWhereThereIsMore(t *testing.T) {
	for scroll, want := range map[int]string{
		0: "+pr/ +pr/u1 +pr:dn/",
		1: "+pr/ +pr:up/ +pr/u2 +pr:dn/",
		2: "+pr/ +pr:up/ +pr/u3",
	} {
		l := Build(Data{Width: 56, PRs: prList(3), PRScroll: scroll, Layout: profile.Layout{PRMax: 1}})
		if got := keys(l); got != want {
			t.Errorf("scroll %d: keys = %q, want %q", scroll, got, want)
		}
	}
}

func TestAScrolledPullRequestIsPaddedForItsScrollbarWithOrWithoutStatusWords(t *testing.T) {
	plain, checked := prList(2), prList(2)
	checked.PRs[0].Checks = "SUCCESS"
	var widths [2][2]int
	for i, list := range []*prs.List{plain, checked} {
		l := Build(Data{Width: 56, PRs: list, Layout: profile.Layout{PRMax: 1}, Now: time.Unix(0, 0)})
		pr := l.Items[index(l, "+pr/u1")]
		widths[i] = [2]int{pr.Lines[0].Width(), pr.Lines[1].Width()}
	}
	// The widths the zsh panel gives a scrolled pull request (testdata/zsh-scrolled.txt): the bar ends both lines.
	if widths[0] != widths[1] || widths[0] != [2]int{52, 53} {
		t.Fatalf("widths without and with status words: %v", widths)
	}
}

func TestAHeadingLongerThanThePanelHasNoRuleAndDoesNotPanic(t *testing.T) {
	name := strings.Repeat("n", 60)
	l := Build(Data{Width: 40, Rows: []collect.Rows{{Profile: name, Kind: profile.Local, Health: collect.Online}}})
	if got := l.Items[0].Lines[0].Text(); strings.Contains(got, "─") {
		t.Fatalf("no room for a rule: %q", got)
	}
}

func TestListHeightIsTheWindowWithoutHeaderAndFooter(t *testing.T) {
	for h, want := range map[int]int{0: 0, 3: 0, 4: 0, 5: 1, 24: 20} {
		if got := ListHeight(h); got != want {
			t.Errorf("ListHeight(%d) = %d, want %d", h, got, want)
		}
	}
}

func TestHeightCountsGapsAndLines(t *testing.T) {
	l := List{Items: []Item{{Lines: make([]Line, 1)}, {Gap: 2, Lines: make([]Line, 3)}}}
	if l.Height() != 6 || (List{}).Height() != 0 {
		t.Fatalf("heights: %d and %d", l.Height(), (List{}).Height())
	}
	if top, bottom := l.Span(1); top != 3 || bottom != 5 {
		t.Fatalf("span of the second item: %d-%d", top, bottom)
	}
	if top, bottom := l.Span(9); top != 0 || bottom != 0 {
		t.Fatalf("no such item: %d-%d", top, bottom)
	}
}

func TestFitMovesOnlyWhenTheRowIsOutOfView(t *testing.T) {
	cases := []struct{ offset, top, bottom, height, want int }{
		{0, 7, 9, 10, 0},  // the last line that shows is 9
		{0, 8, 10, 10, 1}, // one line below the window
		{5, 5, 7, 10, 5},  // on the first line
		{5, 4, 6, 10, 4},  // one line above
	}
	for _, c := range cases {
		if got := Fit(c.offset, c.top, c.bottom, c.height); got != c.want {
			t.Errorf("Fit(%d, %d, %d, %d) = %d, want %d", c.offset, c.top, c.bottom, c.height, got, c.want)
		}
	}
}

func TestClipAndRuleAtTheNarrowestWidths(t *testing.T) {
	if clip("abc", 0) != "" || clip("abc", -3) != "" || clip("abc", 2) != "ab" {
		t.Fatalf("clip: %q %q %q", clip("abc", 0), clip("abc", -3), clip("abc", 2))
	}
	if got := ansi.Strip(rule(theme.Terminal, 0, "")); got != "" {
		t.Fatalf("a rule of no width: %q", got)
	}
	if got := ansi.Strip(rule(theme.Terminal, 8, " iroost ")); got != " iroost " {
		t.Fatalf("the label alone when it is as wide as the panel: %q", got)
	}
	if got := ansi.Strip(rule(theme.Terminal, 7, " iroost ")); got != "───────" {
		t.Fatalf("no label when it does not fit: %q", got)
	}
}

func TestAClickOnTheFirstItemAndOutsideTheFrame(t *testing.T) {
	l := Build(Data{Width: 56, Rows: []collect.Rows{{Profile: "fx", Kind: profile.Local, Health: collect.Online, Sessions: idle("a")}}})
	f := l.Frame(View{Width: 56, Height: 12})
	if i, ok := f.ItemAt(2); !ok || i != 0 {
		t.Fatalf("the first list line is item 0: %d %v", i, ok)
	}
	for _, y := range []int{-1, 0, 1, 11, 12, 99} {
		if i, ok := f.ItemAt(y); ok || i != 0 {
			t.Errorf("line %d is no item: %d %v", y, i, ok)
		}
	}
}

func TestAWindowTooShortForAFooterHasNone(t *testing.T) {
	l := Build(Data{Width: 56})
	if f := l.Frame(View{Width: 56, Height: 4}); f.Footer(0, 3) != FooterMenu || len(f.Lines) != 4 {
		t.Fatalf("four lines: header and footer, no list: %v, %d lines", f.Footer(0, 3), len(f.Lines))
	}
	if f := l.Frame(View{Width: 56, Height: 3}); f.Footer(0, 2) != NotFooter || len(f.Lines) != 3 {
		t.Fatalf("three lines: the footer's own line is cut off: %v, %d lines", f.Footer(0, 2), len(f.Lines))
	}
}
