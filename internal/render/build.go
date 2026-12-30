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
	"github.com/victorlazari/iroost/internal/pokemon"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/theme"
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
	Key     string // PROFILE/, PROFILE/SESSION, +pr/, +pr/URL, +pr:up/, +pr:dn/, +sess:up/, +sess:dn/
	Gap     int    // lines above it
	GapLine Line   // what each of them shows: nil is blank, else a scrollbar passing by
	Lines   []Line
	Art     []string // a session's Pokémon: one string of ArtWidth cells for each line, drawn before it as it is
}

// ArtGutter is the columns before a card's art: the pointer and a blank cell.
const ArtGutter = 2

// ArtWidth is the room a card's art takes: the sprite and a blank cell.
const ArtWidth = pokemon.Cells + 1

// PetMode is how the Pokémon theme shows.
type PetMode int

const (
	PetsOff    PetMode = iota
	PetsText           // a mood and the Pokémon's name on each card
	PetsSprite         // a mood, and the Pokémon's sprite beside each card
)

// Pet is a session's Pokémon.
type Pet struct {
	Tag           string
	Number        int
	Awake, Asleep []string // its sprite's three lines; nil: not cut yet, a ball stands in
	Offline       bool     // its machine does not answer: it sleeps
	Cue           string   // what it reacts with, in place of its mood, for a moment
	Badge         string   // the milestone it has earned, before its mood
}

// Pets is the Pokémon theme for a list.
type Pets struct {
	Mode       PetMode
	SleepAfter int            // seconds idle before a Pokémon sleeps
	Of         map[string]Pet // by session key; a session not in it has none yet
}

// List is the panel's content.
type List struct {
	Summary    string // the header: how many sessions, and what they are doing
	Items      []Item
	SessScroll int // the scroll positions, kept inside their ranges
	PRScroll   int
	// When not all fits, the pull requests stay at the bottom: the items from Pin on take PinHeight lines that the
	// sidebar's offset does not move. PinHeight 0: nothing is pinned.
	Pin, PinHeight int
	PRWindowed     bool // some pull requests are scrolled out: the section has its scrollbar
}

// Data is everything the list is made from.
type Data struct {
	Width      int // the panel's columns
	Height     int // the lines the list is shown in; 0: no limit (printed, not drawn)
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
	Pets       Pets
}

// MinWidth is the narrowest the rows are laid out for: a narrower panel shows their left part.
const MinWidth = 40

// cut shortens s to w cells, ending in … when it had to.
func cut(s string, w int) string { return ansi.Truncate(s, w, "…") }

// fit cuts s to w cells and pads it to exactly w.
func fit(s string, w int) string {
	s = cut(s, w)
	return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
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

// newBar is the scrollbar of a window of visible out of total, drawn over lines screen lines.
func newBar(visible, total, scroll, lines int) bar {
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
	b := sessions{d: d, w: w, cw: w, mode: d.Pets.Mode}
	// A sprite needs its 11 columns and 36 for the card beside it; a narrower panel shows the tags.
	if b.mode == PetsSprite {
		if b.cw = w - ArtWidth; b.cw < minSpriteCard {
			b.cw, b.mode = w, PetsText
		}
	}
	b.build(&l)
	l.Summary = fmt.Sprintf("%d sessions · %d▶ %d⧗ %d·", b.n, b.work, b.wait, b.idle)
	if b.unread > 0 {
		l.Summary += fmt.Sprintf(" · %d✱", b.unread)
	}
	if d.Web {
		l.Summary += " · ⇄ web"
	}
	sessions, at := l.Height(), len(l.Items)
	buildPRs(&l, d, w, 0)
	if d.Height > 0 && l.Height() > d.Height && len(l.Items) > at {
		l.pin(d, w, at, sessions)
	}
	return l
}

// minAboveThePin is the fewest lines the sessions keep above the pinned pull requests.
const minAboveThePin = 4

// pin rebuilds the pull requests' section, from item at on, to stay at the bottom of the list: it takes what the
// sessions leave, or half the list when they leave less, and shows as many pull requests as that holds (at least
// one, at most the layout's cap). A list too short for that scrolls as a whole.
func (l *List) pin(d Data, w, at, sessions int) {
	gap := min(d.Layout.PRGap, 1)
	height, budget := gap+1, 0
	if d.Layout.PRMax > 0 {
		room := max(d.Height-sessions, d.Height/2)
		all, _ := spread(prBlocks(d, w, false))
		if len(d.PRs.PRs) <= d.Layout.PRMax && height+all <= room {
			budget = all
			height += all
		} else {
			// Windowed, the heading and both step rows are taken too; the tallest pull request always fits.
			_, tallest := spread(prBlocks(d, w-2, true))
			budget = max(room-height-2, tallest)
			height += budget + 2
		}
	}
	if d.Height-height < min(sessions, minAboveThePin) {
		return
	}
	d.Layout.PRGap = gap
	l.Items = l.Items[:at]
	buildPRs(l, d, w, budget)
	l.Pin, l.PinHeight = at, height
}

// spread is the lines the blocks take with a blank one between them, and the tallest block's.
func spread(blocks [][]Line) (all, tallest int) {
	for i, b := range blocks {
		all += len(b) + min(i, 1)
		tallest = max(tallest, len(b))
	}
	return all, tallest
}

const minSpriteCard = 36

// sessions builds the profiles' headings and their sessions' cards.
type sessions struct {
	d                           Data
	w                           int     // the columns a heading takes
	cw                          int     // the columns a card takes: fewer beside a sprite
	mode                        PetMode // the theme as this width allows it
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
			l.Items = append(l.Items, b.card(r.Profile, s, b.note(r.Profile, s), b.cw, false))
		}
	}
}

// window lists visible of the sessions, from the scroll position: more than the layout's cap. Every heading
// stays; a scrollbar runs beside the cards, and a row to click sits above and below them.
func (b *sessions) window(l *List, total, visible int) {
	d := b.d
	l.SessScroll = clamp(d.SessScroll, 0, total-visible)
	sb := newBar(visible, total, l.SessScroll, visible*3)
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
			it := b.card(r.Profile, s, mark, b.cw-2, true)
			it.Lines[0] = append(it.Lines[0], Span{" ", Plain}, sb.at(shown*3))
			it.Lines[1] = append(it.Lines[1], Span{"  ", Plain}, sb.at(shown*3+1))
			it.Lines[2] = append(it.Lines[2], Span{"  ", Plain}, sb.at(shown*3+2))
			shown++
			l.Items = append(l.Items, it)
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

// healthWords is what a heading says of a machine's health.
var healthWords = map[collect.Health]string{collect.Online: "online", collect.Stale: "not answering"}

func heading(r collect.Rows, gap, idx, w int) Item {
	info := ""
	if (idx == 0 && gap > 0) || (idx > 0 && gap != 1) {
		info = fmt.Sprintf(" ↕%dL", gap)
	}
	count := fmt.Sprintf(" · %d ", len(r.Sessions))
	word := healthWords[r.Health]
	plain := fmt.Sprintf(" ⠿ %s %s · %s%s%s ", r.Profile, r.Kind, word, strings.TrimSuffix(count, " "), info)
	rule := strings.Repeat("─", max(w-ansi.StringWidth(plain)-1, 0))
	health := Span{word, Dim}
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

// card is a session's row: three lines (its name with model and age; its task, or what it waits for; its branch
// and repository) and, with the Pokémon theme, its Pokémon's mood, tag or sprite. padded keeps the last line as
// wide as the others, for a scrollbar beside it.
func (b *sessions) card(profile string, s collect.Session, mark alert.Kind, w int, padded bool) Item {
	const indent = "     "
	it := Item{Key: profile + "/" + s.Name}
	pet, has := b.d.Pets.Of[it.Key]
	mood := pokemon.MoodOf(s.State, s.IdleSecs, mark == alert.Done, b.d.Pets.SleepAfter)
	if has && pet.Offline {
		mood = pokemon.Sleeps
	}
	second := Line{{indent, Plain}, task(s, w-6)}
	tag := ""
	if b.mode != PetsOff {
		style := moodStyle[mood]
		if pet.Cue != "" {
			style = BoldYellow
		}
		second = Line{{indent, Plain}, task(s, w-6-5), {" ", Plain}, {fmt.Sprintf("%4s", pet.Badge+moodText(mood, pet.Cue)), style}}
		if has && b.mode == PetsText {
			tag = pet.Tag
			if tag == "" {
				tag = pokemon.Tag(pet.Number)
			}
		}
	}
	if b.mode == PetsSprite {
		it.Art = pet.art(mood == pokemon.Sleeps)
	}
	third := Line{{indent, Plain}}
	switch where := place(s); {
	case tag != "":
		third = append(third, Span{fit(where, w-7-len(tag)), Dim}, Span{" ", Plain}, Span{tag, White})
	case padded:
		third = append(third, Span{fit(where, w-6), Dim})
	default:
		third = append(third, Span{cut(where, w-6), Dim})
	}
	it.Lines = []Line{cardHead(s, mark, b.d.Tick, w), second, third}
	return it
}

// moodText is what shows of the mood: the reaction in its place, for as long as it lasts.
func moodText(mood pokemon.Mood, cue string) string {
	if cue != "" {
		return cue
	}
	return string(mood)
}

var moodStyle = map[pokemon.Mood]Style{pokemon.Asks: BoldYellow, pokemon.Done: Green, pokemon.Sleeps: Dim}

// art is the sprite's lines: asleep when it sleeps, and a ball while there is none.
func (p Pet) art(sleeping bool) []string {
	lines := p.Awake
	if sleeping && len(p.Asleep) == pokemon.Lines {
		lines = p.Asleep
	}
	if len(lines) != pokemon.Lines {
		return pokemon.Ball()
	}
	return lines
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

// buildPRs adds the pull requests' section after the sessions. budget is the lines the pull requests and the blank
// ones between them may take; 0: no limit but the layout's cap.
func buildPRs(l *List, d Data, w, budget int) {
	if d.PRs == nil || len(d.PRs.PRs) == 0 {
		return
	}
	all := d.PRs.PRs
	total := len(all)
	blocks, windowed := prBlocks(d, w, false), false
	height, _ := spread(blocks)
	if d.Layout.PRMax > 0 && (total > d.Layout.PRMax || (budget > 0 && height > budget)) {
		blocks, windowed = prBlocks(d, w-2, true), true
	}
	visible, maxScroll := 0, 0
	if d.Layout.PRMax > 0 {
		for maxScroll+fitting(blocks[maxScroll:], d.Layout.PRMax, budget) < total {
			maxScroll++
		}
		l.PRScroll = clamp(d.PRScroll, 0, maxScroll)
		visible = fitting(blocks[l.PRScroll:], d.Layout.PRMax, budget)
	}
	l.PRWindowed = windowed
	who := fmt.Sprintf("%s · %s · %s ", d.PRs.Login, d.PRs.Source, prCount(total, visible, l.PRScroll))
	rule := strings.Repeat("─", max(w-ansi.StringWidth(" ↕ pull requests "+who)-1, 0))
	l.Items = append(l.Items, Item{Key: "+pr/", Gap: d.Layout.PRGap, Lines: []Line{{{" ", Plain}, {"↕", Cyan}, {" ", Plain},
		{"pull requests", Bold}, {" ", Plain}, {who + rule, Dim}}}})
	if visible == 0 {
		return
	}
	if !windowed {
		for i, p := range all {
			l.Items = append(l.Items, Item{Key: "+pr/" + p.URL, Gap: min(i, 1), Lines: blocks[i]})
		}
		return
	}
	// More than fit: a scrollbar beside them, the blank lines included, and a row to click above and below.
	shown := blocks[l.PRScroll : l.PRScroll+visible]
	lines, _ := spread(shown)
	sb := newBar(visible, maxScroll+visible, l.PRScroll, lines)
	if l.PRScroll > 0 {
		l.Items = append(l.Items, stepRow("+pr:up/", "▲", l.PRScroll, "earlier pull request", "click or [ to scroll up"))
	}
	line := 0
	for i, block := range shown {
		it := Item{Key: "+pr/" + all[l.PRScroll+i].URL, Lines: block}
		if i > 0 {
			it.Gap = 1
			it.GapLine = Line{{strings.Repeat(" ", w-1), Plain}, sb.at(line)}
			line++
		}
		for j := range block {
			block[j] = append(block[j], Span{" ", Plain}, sb.at(line))
			line++
		}
		l.Items = append(l.Items, it)
	}
	if rest := total - l.PRScroll - visible; rest > 0 {
		l.Items = append(l.Items, stepRow("+pr:dn/", "▼", rest, "more pull request", "click or ] to scroll down"))
	}
}

// prBlocks is every pull request's lines.
func prBlocks(d Data, w int, padded bool) [][]Line {
	blocks := make([][]Line, len(d.PRs.PRs))
	for i, p := range d.PRs.PRs {
		blocks[i] = prLines(p, d.Now, w, padded)
	}
	return blocks
}

// fitting is how many of the blocks, from the first, a window holds: at least one, at most cap, and no more lines
// than budget (0: no limit).
func fitting(blocks [][]Line, cap, budget int) int {
	n := 1
	for n < min(len(blocks), cap) {
		if lines, _ := spread(blocks[:n+1]); budget > 0 && lines > budget {
			break
		}
		n++
	}
	return n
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

// prRowWidth is the most a title's row takes, its indent included: a narrower panel wraps sooner.
const prRowWidth = 70

// wrap breaks text into rows of at most w cells, between words; a word longer than a row is cut across rows.
func wrap(words []string, w int) []string {
	var rows []string
	row := ""
	for _, word := range words {
		if row != "" && ansi.StringWidth(row+" "+word) <= w {
			row += " " + word
			continue
		}
		if row != "" {
			rows = append(rows, row)
		}
		for ansi.StringWidth(word) > w {
			head := ansi.Truncate(word, w, "")
			if head == "" { // a character wider than the row
				break
			}
			rows, word = append(rows, head), word[len(head):]
		}
		row = word
	}
	return append(rows, row)
}

// prLines is a pull request's lines: its number, title and age, wrapped; its branch and repository; its status.
// padded keeps them all the same width, for a scrollbar beside them.
func prLines(p prs.PR, now time.Time, w int, padded bool) []Line {
	st := p.Status()
	words := st.Words
	if words == "" {
		words = "open"
	}
	where := p.RepoName()
	if p.Branch != "" {
		where = "⎇ " + p.Branch + " · " + where
	}
	size := func(s string, w int) string {
		if padded {
			return fit(s, w)
		}
		return cut(s, w)
	}
	// The age never breaks away from its dash.
	age := "- " + Ago(int(p.Age(now)/time.Second))
	title := append(append([]string{"#" + p.Number, "-"}, strings.Fields(p.Title)...), age)
	var out []Line
	// The first row is indented by one, the rest by three.
	rows := wrap(title, min(w, prRowWidth)-3)
	for i, row := range rows {
		indent := " "
		if i > 0 {
			indent = "   "
		}
		l := Line{{indent, Plain}, {row, White}}
		if i == len(rows)-1 && strings.HasSuffix(row, age) {
			l = Line{{indent, Plain}, {strings.TrimSuffix(row, age), White}, {age, Dim}}
		}
		if padded {
			l = append(l, Span{strings.Repeat(" ", max(w-l.Width(), 0)), Plain})
		}
		out = append(out, l)
	}
	return append(out,
		Line{{"   ", Plain}, {size(where, w-3), Dim}},
		Line{{"   ", Plain}, {size(st.Glyph+" "+words, w-3), toneStyle[st.Tone]}})
}

// Plain is the list as text, in the shape the zsh tool hands its rows to fzf (KEY, a tab, the lines): the first
// line is the summary.
func (l List) Plain() string {
	var b strings.Builder
	b.WriteString("\t" + l.Summary + "\n")
	for _, it := range l.Items {
		b.WriteString(it.Key + "\t")
		for range it.Gap {
			b.WriteString(it.GapLine.Text() + "\n")
		}
		for _, ln := range it.Lines {
			b.WriteString(ln.Text() + "\n")
		}
	}
	return b.String()
}

// Print is the list for a terminal, in color: what `iroost list` prints, or with prsOnly the pull requests alone
// (`iroost prs`). The art beside the cards is the panel's.
func (l List) Print(prsOnly bool) string {
	var b strings.Builder
	if !prsOnly {
		b.WriteString(l.Summary + "\n")
	}
	first := true
	for _, it := range l.Items {
		if prsOnly && !strings.HasPrefix(it.Key, "+pr") {
			continue
		}
		if !prsOnly || !first {
			for range it.Gap {
				b.WriteString(spans(theme.Terminal, it.GapLine, "") + "\n")
			}
		}
		first = false
		for _, ln := range it.Lines {
			b.WriteString(spans(theme.Terminal, ln, "") + "\n") // printed in a shell: its own colors
		}
	}
	return b.String()
}
