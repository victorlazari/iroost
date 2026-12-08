package render

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/victorlazari/iroost/internal/theme"
)

// Music is what Spotify plays: the block above the footer's menu line.
type Music struct {
	Playing             bool
	Name, Artist, Album string
	Pos, Dur            int      // seconds
	Volume              int      // percent; negative: not known
	Cover               []string // 8 cells by 4 lines, drawn as it is; nil: none
}

// MusicPart is what a click on the block hits.
type MusicPart int

const (
	NotMusic MusicPart = iota
	MusicPrev
	MusicPlay
	MusicNext
	MusicSeek
)

const (
	spotifyGreen = "38;2;30;215;96"
	coverLines   = 4
	minCoverRoom = 36
)

// block is the music's lines and where its buttons and its bar are in them.
type block struct {
	lines             []string
	buttons, bar      int // the lines they are on
	prev, play, next  int // the buttons' columns
	barAt, barW, secs int
}

func (mu *Music) covered(width int) bool {
	return width-4 >= minCoverRoom && len(mu.Cover) == coverLines
}

// MusicLines is how many lines the block takes in a panel width columns wide.
func MusicLines(width int, mu *Music) int {
	switch {
	case mu == nil:
		return 0
	case mu.covered(width):
		return 5
	}
	return 3
}

func clock(secs int) string { return fmt.Sprintf("%d:%02d", secs/60, secs%60) }

// layout draws the block for a panel width columns wide: the cover with the track beside it when there is room,
// else the track on one line.
func (mu *Music) layout(t theme.Theme, width int) block {
	dim := sgr(t.Dim.FG())
	w := width - 4
	dur := max(mu.Dur, 1)
	pos := min(max(mu.Pos, 0), dur)
	t1, t2 := clock(pos), clock(dur)
	b := block{secs: dur, barAt: 3 + len(t1) + 1}
	b.barW = max(w-4-len(t1)-len(t2), 6)
	fill := min(b.barW*pos/dur, b.barW)
	bar := "   " + paint(t1, dim) + " " + paint(strings.Repeat("━", fill), spotifyGreen) +
		paint(strings.Repeat("─", b.barW-fill), sgr(t.Track.FG())) + " " + paint(t2, dim)
	pp := "⏸"
	if !mu.Playing {
		pp = "▶"
	}
	vol := ""
	if mu.Volume >= 0 {
		vol = paint(fmt.Sprintf(" vol %d%%", mu.Volume), dim)
	}
	note := paint("♪", spotifyGreen, "1") + " "
	buttons := func(lead string) string {
		b.prev = ansi.StringWidth(lead) + 2
		b.play = b.prev + ansi.StringWidth("⏮") + 2
		b.next = b.play + ansi.StringWidth(pp) + 2
		return lead + "  ⏮  " + paint(pp, spotifyGreen) + "  ⏭  " + vol
	}
	if !mu.covered(width) {
		b.lines = []string{"   " + note + paint(cut(mu.Name+" · "+mu.Artist, w-5), "1"), bar, buttons("  ")}
		b.bar, b.buttons = 1, 2
		return b
	}
	n := w - 12
	cover := func(i int) string { return "   " + mu.Cover[i] + reset }
	b.lines = []string{
		cover(0) + " " + note + paint(cut(mu.Name, n-2), "1"),
		cover(1) + " " + paint(cut(mu.Artist, n), dim),
		cover(2) + " " + paint(cut(mu.Album, n), dim),
		buttons(cover(3)),
		bar,
	}
	b.buttons, b.bar = 3, 4
	return b
}

// hit says what a click at column x of the block's line hits.
func (b block) hit(x, line int) (MusicPart, int) {
	switch line {
	case b.bar:
		if x >= b.barAt && x < b.barAt+b.barW {
			return MusicSeek, (x - b.barAt) * b.secs / b.barW
		}
	case b.buttons:
		// A cell to each side counts: terminals disagree on how wide these signs are.
		for part, at := range map[MusicPart]int{MusicPrev: b.prev, MusicPlay: b.play, MusicNext: b.next} {
			if x >= at-1 && x <= at+1 {
				return part, 0
			}
		}
	}
	return NotMusic, 0
}
