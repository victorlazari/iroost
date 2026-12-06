// Package render turns what the panel knows into text: first a List (the header and one Item per row, independent
// of the window), then a Frame (the lines of one screen, with the highlight, the scroll position and where a click
// lands). Both steps are pure functions, so a frame can be compared with a file. The row formats are the fzf
// panel's, and the tests compare them with what the zsh tool printed for the same data.
package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
)

// Style is how a span of text is drawn.
type Style uint8

const (
	Plain Style = iota
	Dim
	Bold
	Cyan
	Yellow
	Green
	Red
	White
	BoldYellow
)

// Span is text in one style.
type Span struct {
	Text  string
	Style Style
}

// Line is one row of cells.
type Line []Span

// Text is the line without its styles.
func (l Line) Text() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

// Width is the number of cells the line takes.
func (l Line) Width() int { return ansi.StringWidth(l.Text()) }

// Item is one row of the list that can hold the highlight: a profile's heading, a session's card, the pull
// requests' heading, a pull request, or a row that scrolls a section.
type Item struct {
	Key   string // PROFILE/, PROFILE/SESSION, +pr/, +pr/URL, +pr:up/, +pr:dn/, +sess:up/, +sess:dn/
	Gap   int    // blank lines above it
	Lines []Line
}

// List is the panel's content.
type List struct {
	Summary    string // the header: how many sessions, and what they are doing
	Items      []Item
	SessScroll int // the scroll positions, kept inside their ranges
	PRScroll   int
}

// Data is everything the list is made from.
type Data struct {
	Width      int // the panel's columns
	Rows       []collect.Rows
	NoProfiles bool
	Layout     profile.Layout
	PRs        *prs.List // nil: no list (yet), or turned off
	Unread     map[string]alert.Kind
	Tick       int // counts 300 ms steps while something moves; 0 holds the glyphs still
	Now        time.Time
	Web        bool // the panel is published to a browser
	SessScroll int
	PRScroll   int
}

// MinWidth is the narrowest the rows are laid out for: a narrower panel shows their left part.
const MinWidth = 40

func cut(s string, w int) string {
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// fit cuts s to w cells and pads it to exactly w.
func fit(s string, w int) string {
	s = cut(s, w)
	if n := w - ansi.StringWidth(s); n > 0 {
		s += strings.Repeat(" ", n)
	}
	return s
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// Ago is a duration as the panel writes it: 45s, 12m, 3h or 2d.
func Ago(secs int) string {
	switch {
	case secs < 60:
		return fmt.Sprintf("%ds", secs)
	case secs < 3600:
		return fmt.Sprintf("%dm", secs/60)
	case secs < 86400:
		return fmt.Sprintf("%dh", secs/3600)
	}
	return fmt.Sprintf("%dd", secs/86400)
}

// bar is a section's scrollbar: which of its lines the thumb covers.
type bar struct{ top, height int }

func newBar(visible, total, scroll, linesEach int) bar {
	lines := visible * linesEach
	h := (visible*lines + total/2) / total
	h = min(max(h, 2), lines-1)
	maxOff := total - visible
	return bar{top: (scroll*(lines-h) + maxOff/2) / maxOff, height: h}
}

func (b bar) at(line int) Span {
	if line >= b.top && line < b.top+b.height {
		return Span{"█", Cyan}
	}
	return Span{"░", Dim}
}

func clamp(v, lo, hi int) int { return min(max(v, lo), max(hi, lo)) }

func stepRow(key, arrow string, n int, what, how string) Item {
	return Item{Key: key, Lines: []Line{{{" ", Plain}, {arrow, Cyan}, {" ", Plain},
		{fmt.Sprintf("%d %s%s · %s", n, what, plural(n), how), Dim}}}}
}

// Build lays the list out for d.Width columns.
func Build(d Data) List {
	if d.NoProfiles {
		return List{Summary: "no profiles yet", Items: []Item{{Key: "-/", Lines: []Line{{{"run: iroost profile add", Dim}}}}}}
	}
	w := max(d.Width-2, MinWidth)
	l := List{}
	b := sessions{d: d, w: w}
	b.build(&l)
	l.Summary = fmt.Sprintf("%d sessions · %d▶ %d⧗ %d·", b.n, b.work, b.wait, b.idle)
	if b.unread > 0 {
		l.Summary += fmt.Sprintf(" · %d✱", b.unread)
	}
	if d.Web {
		l.Summary += " · ⇄ web"
	}
	buildPRs(&l, d, w)
	return l
}

// sessions builds the profiles' headings and their sessions' cards.
type sessions struct {
	d                           Data
	w                           int
	n, work, wait, idle, unread int
}

func (b *sessions) build(l *List) {
	total := 0
	for _, r := range b.d.Rows {
		total += len(r.Sessions)
	}
	if b.d.Layout.SessMax == 0 || total <= b.d.Layout.SessMax {
		b.all(l)
		return
	}
	b.window(l, total, b.d.Layout.SessMax)
}

// all lists every session under its profile's heading.
func (b *sessions) all(l *List) {
	d := b.d
	for i, r := range d.Rows {
		l.Items = append(l.Items, heading(r, d.Layout.Gap(r.Profile, i+1), i, b.w))
		for _, s := range r.Sessions {
			l.Items = append(l.Items, Item{Key: r.Profile + "/" + s.Name, Lines: card(s, b.note(r.Profile, s), d.Tick, b.w, false)})
		}
	}
}

// window lists visible of the sessions, from the scroll position: more than the layout's cap. Every heading
// stays; a scrollbar runs beside the cards, and a row to click sits above and below them.
func (b *sessions) window(l *List, total, visible int) {
	d := b.d
	l.SessScroll = clamp(d.SessScroll, 0, total-visible)
	sb := newBar(visible, total, l.SessScroll, 3)
	if l.SessScroll > 0 {
		l.Items = append(l.Items, stepRow("+sess:up/", "▲", l.SessScroll, "earlier session", "click or [ to scroll up"))
	}
	shown := 0
	for i, r := range d.Rows {
		l.Items = append(l.Items, heading(r, d.Layout.Gap(r.Profile, i+1), i, b.w))
		for _, s := range r.Sessions {
			mark := b.note(r.Profile, s)
			if b.n <= l.SessScroll || b.n > l.SessScroll+visible {
				continue
			}
			lines := card(s, mark, d.Tick, b.w-2, true)
			lines[0] = append(lines[0], Span{" ", Plain}, sb.at(shown*3))
			lines[1] = append(lines[1], Span{"  ", Plain}, sb.at(shown*3+1))
			lines[2] = append(lines[2], Span{"  ", Plain}, sb.at(shown*3+2))
			shown++
			l.Items = append(l.Items, Item{Key: r.Profile + "/" + s.Name, Lines: lines})
		}
	}
	if rest := total - l.SessScroll - visible; rest > 0 {
		l.Items = append(l.Items, stepRow("+sess:dn/", "▼", rest, "more session", "click or ] to scroll down"))
	}
}

// note counts a session for the summary, shown or scrolled away, and returns why it is unread, if it is.
func (b *sessions) note(profile string, s collect.Session) alert.Kind {
	b.n++
	b.count(s)
	mark := b.d.Unread[profile+"/"+s.Name]
	if mark != "" {
		b.unread++
	}
	return mark
}

func (b *sessions) count(s collect.Session) {
	switch s.State {
	case collect.Work:
		b.work++
	case collect.Wait:
		b.wait++
	default:
		b.idle++
	}
}

func heading(r collect.Rows, gap, idx, w int) Item {
	info := ""
	if (idx == 0 && gap > 0) || (idx > 0 && gap != 1) {
		info = fmt.Sprintf(" ↕%dL", gap)
	}
	count := fmt.Sprintf(" · %d ", len(r.Sessions))
	plain := fmt.Sprintf(" ⠿ %s %s · %s%s%s ", r.Profile, r.Kind, r.Health, strings.TrimSuffix(count, " "), info)
	rule := strings.Repeat("─", max(w-ansi.StringWidth(plain)-1, 0))
	health := Span{string(r.Health), Dim}
	if r.Health == collect.Stale {
		health.Style = Yellow
	}
	return Item{Key: r.Profile + "/", Gap: gap, Lines: []Line{{{" ", Plain}, {"⠿", Dim}, {" ", Plain}, {r.Profile, Bold}, {" ", Plain},
		{string(r.Kind) + " · ", Dim}, health, {count + rule + info, Dim}}}}
}

var chevrons = [3]string{"▸▹▹", "▹▸▹", "▹▹▸"}

// glyph is a session's status mark, always 3 cells. Working: a chevron runs across; waiting on you: ❯ blinks; the
// agent exited: ✕; answered and not looked at yet: ✓; idle: ·.
func glyph(s collect.Session, mark alert.Kind, tick int) Span {
	switch {
	case s.State == collect.Work:
		return Span{chevrons[tick%3], Cyan}
	case s.Exited():
		return Span{"✕  ", Red}
	case s.State == collect.Wait && tick/3%2 == 1:
		return Span{"   ", Plain}
	case s.State == collect.Wait:
		return Span{"❯  ", Yellow}
	case mark == alert.Done:
		return Span{"✓  ", Green}
	}
	return Span{"·  ", Dim}
}

// card is a session's three lines: its name with model and age; its task, or what it waits for; its branch and
// repository. padded keeps the last line as wide as the others, for a scrollbar beside it.
func card(s collect.Session, mark alert.Kind, tick, w int, padded bool) []Line {
	const indent = "     "
	where := cut(place(s), w-6)
	if padded {
		where = fit(where, w-6)
	}
	return []Line{cardHead(s, mark, tick, w), {{indent, Plain}, task(s, w-6)}, {{indent, Plain}, {where, Dim}}}
}

// cardHead is a card's first line: the state glyph, the unread mark, the name, then the model, the age and whether
// a terminal is attached, at the right edge.
func cardHead(s collect.Session, mark alert.Kind, tick, w int) Line {
	age := Ago(s.IdleSecs)
	right := Line{{age, Dim}, {" ", Plain}}
	if s.Model != "" {
		right = append(Line{{s.Model, Cyan}, {" · ", Dim}}, right...)
	}
	nameW := w - 7 - right.Width()
	l := Line{{" ", Plain}, glyph(s, mark, tick), {" ", Plain}}
	if mark != "" {
		nameW -= 2
		l = append(l, Span{"✱ ", BoldYellow})
	}
	l = append(append(l, Span{fit(s.Name, nameW) + " ", Plain}), right...)
	if s.Attached > 0 {
		return append(l, Span{"●", Green})
	}
	return append(l, Span{" ", Plain})
}

// task is a card's second line: the question it waits on, else what it is doing.
func task(s collect.Session, w int) Span {
	switch {
	case s.WaitFor != "":
		return Span{fit("⧗ "+s.WaitFor, w), Yellow}
	case s.Title != "":
		return Span{fit(s.Title, w), White}
	}
	return Span{fit("no task yet", w), Dim}
}

// place is a card's third line: the branch, the files changed, and the repository.
func place(s collect.Session) string {
	if s.Branch == "" {
		return s.Repo()
	}
	where := "⎇ " + s.Branch
	if s.Changed != "" && s.Changed != "0" {
		where += " +" + s.Changed
	}
	return where + " · " + s.Repo()
}

var toneStyle = map[prs.Tone]Style{prs.Dim: Dim, prs.Good: Green, prs.Pending: Yellow, prs.Bad: Red}

// buildPRs adds the pull requests' section after the sessions.
func buildPRs(l *List, d Data, w int) {
	if d.PRs == nil || len(d.PRs.PRs) == 0 {
		return
	}
	all := d.PRs.PRs
	total := len(all)
	visible := prsVisible(total, d.Layout.PRMax)
	l.PRScroll = clamp(d.PRScroll, 0, total-visible)
	who := fmt.Sprintf("%s · %s · %s ", d.PRs.Login, d.PRs.Source, prCount(total, visible, l.PRScroll))
	rule := strings.Repeat("─", max(w-ansi.StringWidth(" ↕ pull requests "+who)-1, 0))
	l.Items = append(l.Items, Item{Key: "+pr/", Gap: d.Layout.PRGap, Lines: []Line{{{" ", Plain}, {"↕", Cyan}, {" ", Plain},
		{"pull requests", Bold}, {" ", Plain}, {who + rule, Dim}}}})
	if visible == 0 {
		return
	}
	if total == visible {
		for _, p := range all {
			l.Items = append(l.Items, Item{Key: "+pr/" + p.URL, Lines: prLines(p, d.Now, w, false)})
		}
		return
	}
	// More than fit: a scrollbar beside them, and a row to click above and below.
	sb := newBar(visible, total, l.PRScroll, 2)
	if l.PRScroll > 0 {
		l.Items = append(l.Items, stepRow("+pr:up/", "▲", l.PRScroll, "earlier pull request", "click or [ to scroll up"))
	}
	for i, p := range all[l.PRScroll : l.PRScroll+visible] {
		lines := prLines(p, d.Now, w-2, true)
		lines[0] = append(lines[0], Span{" ", Plain}, sb.at(i*2))
		lines[1] = append(lines[1], Span{" ", Plain}, sb.at(i*2+1))
		l.Items = append(l.Items, Item{Key: "+pr/" + p.URL, Lines: lines})
	}
	if rest := total - l.PRScroll - visible; rest > 0 {
		l.Items = append(l.Items, stepRow("+pr:dn/", "▼", rest, "more pull request", "click or ] to scroll down"))
	}
}

// prsVisible is how many pull requests show: all of them up to the layout's cap; a cap of 0 collapses the section.
func prsVisible(total, cap int) int {
	if cap == 0 {
		return 0
	}
	return min(total, cap)
}

// prCount is the heading's count: 7, "7 · collapsed", or the window shown, 2-4/7.
func prCount(total, visible, scroll int) string {
	switch {
	case visible == 0:
		return fmt.Sprintf("%d · collapsed", total)
	case total > visible:
		return fmt.Sprintf("%d-%d/%d", scroll+1, scroll+visible, total)
	}
	return fmt.Sprintf("%d", total)
}

// prLines is a pull request's two lines: its mark, number, title and age; its repository, branch and status.
func prLines(p prs.PR, now time.Time, w int, padded bool) []Line {
	st := p.Status()
	color := toneStyle[st.Tone]
	age := Ago(int(p.Age(now) / time.Second))
	titleW := w - 6 - ansi.StringWidth(age)
	l1 := Line{{" ", Plain}, {st.Glyph, color}, {" ", Plain}, {fit("#"+p.Number+" "+p.Title, titleW), White}, {" ", Plain}, {age, Dim}}

	pre := p.RepoName()
	if p.Branch != "" {
		pre += " · ⎇ " + p.Branch
	}
	if st.Words != "" {
		pre += " · "
	}
	text := cut(pre+st.Words, w-4)
	l2 := Line{{"   ", Plain}}
	if rest, ok := strings.CutPrefix(text, pre); ok && rest != "" {
		if padded {
			rest = fit(rest, w-4-ansi.StringWidth(pre))
		}
		l2 = append(l2, Span{pre, Dim}, Span{rest, color})
	} else {
		if padded {
			text = fit(text, w-4)
		}
		l2 = append(l2, Span{text, Dim})
	}
	return []Line{l1, l2}
}

// Plain is the list as text, in the shape the zsh tool hands its rows to fzf (KEY, a tab, the lines): the first
// line is the summary.
func (l List) Plain() string {
	var b strings.Builder
	b.WriteString("\t" + l.Summary + "\n")
	for _, it := range l.Items {
		b.WriteString(it.Key + "\t" + strings.Repeat("\n", it.Gap))
		for _, ln := range it.Lines {
			b.WriteString(ln.Text() + "\n")
		}
	}
	return b.String()
}
