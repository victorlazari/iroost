// Package splash is iroost's opening animation, "BIOS boot": a retro boot log that checks your real machines (each
// profile turns [ OK ] with its sessions and repositories as it answers), then the 3D IROOST logo slams in with a
// screen shake, its second word switching between STACK and NEST. A status line and a progress bar sit at the
// bottom. Sized to the terminal on every frame; a small terminal gets a short log and a one-line logo. About 5 s;
// any key skips. IROOST_SPLASH=0 skips it everywhere, IROOST_SPLASH_SECONDS changes its length.
package splash

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var glyphs = map[rune][6]string{
	'I': {"██╗", "██║", "██║", "██║", "██║", "╚═╝"},
	'R': {"██████╗ ", "██╔══██╗", "██████╔╝", "██╔══██╗", "██║  ██║", "╚═╝  ╚═╝"},
	'O': {" ██████╗ ", "██╔═══██╗", "██║   ██║", "██║   ██║", "╚██████╔╝", " ╚═════╝ "},
	'S': {"███████╗", "██╔════╝", "███████╗", "╚════██║", "███████║", "╚══════╝"},
	'T': {"████████╗", "╚══██╔══╝", "   ██║   ", "   ██║   ", "   ██║   ", "   ╚═╝   "},
	'A': {" █████╗ ", "██╔══██╗", "███████║", "██╔══██║", "██║  ██║", "╚═╝  ╚═╝"},
	'C': {" ██████╗", "██╔════╝", "██║     ", "██║     ", "╚██████╗", " ╚═════╝"},
	'K': {"██╗  ██╗", "██║ ██╔╝", "█████╔╝ ", "██╔═██╗ ", "██║  ██╗", "╚═╝  ╚═╝"},
	'E': {"███████╗", "██╔════╝", "█████╗  ", "██╔══╝  ", "███████╗", "╚══════╝"},
	'N': {"███╗   ██╗", "████╗  ██║", "██╔██╗ ██║", "██║╚██╗██║", "██║ ╚████║", "╚═╝  ╚═══╝"},
}

func spaces(n int) string { return strings.Repeat(" ", max(n, 0)) }

func length(s string) int { return len([]rune(s)) }

// word is the word's 6 rows, centered in width.
func word(text string, width int) []string {
	rows := make([]string, 6)
	for _, c := range text {
		for r, part := range glyphs[c] {
			rows[r] += part
		}
	}
	w := length(rows[0])
	pad := (width - w) / 2
	for r := range rows {
		rows[r] = spaces(pad) + rows[r] + spaces(width-pad-w)
	}
	return rows
}

// dots is "LABEL ........ VALUE", width wide, with never fewer than three dots.
func dots(label, value string, width int) string {
	return label + " " + strings.Repeat(".", max(width-length(label)-length(value)-2, 3)) + " " + value
}

// short is s in at most width characters, the last an ellipsis when some were dropped.
func short(s string, width int) string {
	if r := []rune(s); len(r) > width {
		return string(r[:max(width-1, 0)]) + "…"
	}
	return s
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// reach is what a profile's machine answered: nothing (ok false), or its sessions and repositories.
type reach struct {
	ok              bool
	sessions, repos int
}

const (
	logoWidth = 46
	tag       = "▸ claude code sessions, on every machine you own ◂"
)

var (
	spin = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	grad = []int{51, 45, 39, 33, 63, 99, 135, 171, 207, 213, 219, 225}
	fun  = []string{"reticulating tmux splines", "teaching Claude where your code lives", "polishing the 3D pixels",
		"compiling codes (in spirit)", "brewing fresh tokens", "aligning panes to the golden ratio",
		"convincing ssh to stay awake", "defragmenting the vibes", "warming up the viewer"}
)

// view is one frame's worth of facts.
type view struct {
	t, dur                       float64 // seconds since the start, and the splash's length
	rows, cols, frame            int
	mode                         string // open, or install
	names                        []string
	res                          map[string]reach // the machines that answered so far
	done                         bool             // every machine answered
	version, host, arch, runtime string
	picks                        [2]string
	random                       func(n int) int // a number from 0 to n-1
}

func (v view) boot() float64 { return v.dur * 0.48 }

// totals: the machines that answered, and the sessions and repositories they hold.
func (v view) totals() (machines, sessions, repos int) {
	for _, r := range v.res {
		if r.ok {
			machines, sessions, repos = machines+1, sessions+r.sessions, repos+r.repos
		}
	}
	return
}

// progress follows time, but waits (up to 3 s more) for the machines to answer.
func (v view) progress() float64 {
	frac := v.t / v.dur
	if !v.done && v.t < v.dur+3 {
		return math.Min(frac, 0.97)
	}
	return frac
}

type stage struct {
	until float64
	text  func(v view) string
}

var stages = []stage{
	{0.12, func(view) string { return "POST: power-on self test" }},
	{0.30, func(v view) string { return fmt.Sprintf("loading your profiles… %d found", len(v.names)) }},
	{0.48, func(v view) string {
		m, _, _ := v.totals()
		return fmt.Sprintf("dialing your machines… %d of %d answered", m, len(v.names))
	}},
	{0.60, func(v view) string {
		m, s, _ := v.totals()
		return fmt.Sprintf("counting your sessions… %d live on %d machine%s", s, m, plural(m))
	}},
	{0.72, func(v view) string {
		_, _, r := v.totals()
		return fmt.Sprintf("indexing your projects… %d repositories", r)
	}},
	{0.82, func(v view) string { return v.picks[0] }},
	{0.92, func(v view) string { return v.picks[1] }},
}

// status is the line above the bar.
func (v view) status(frac float64) string {
	if v.mode == "install" && frac >= 0.30 && frac < 0.72 {
		return "installed: command, Claude skill, shell hook"
	}
	for _, s := range stages {
		if frac < s.until {
			return s.text(v)
		}
	}
	if !v.done {
		return "still waiting on a machine…"
	}
	return "ready. go build something."
}

// entry is a line of the boot log and how it is colored: head, ok, fail, or a 256-color number.
type entry struct{ text, color string }

func (v view) log(width int) []entry {
	plain := func(label, value string) entry { return entry{dots(label, value, width), plainText} }
	log := []entry{{"IROOST BIOS v" + v.version + "  (c) iroost", "head"},
		{"CPU: " + v.arch + " · host: " + v.host + " · " + v.runtime, plainText}}
	mem, tested := 640, " OK"
	if v.t < 0.6 {
		mem, tested = int(v.t/0.6*640), ""
	}
	log = append(log, plain("Memory test", strconv.Itoa(mem)+"K"+tested), plain("Detecting profiles", strconv.Itoa(len(v.names))))
	if v.mode == "open" {
		for _, p := range v.names {
			log = append(log, v.machine(p, width))
		}
		_, _, repos := v.totals()
		log = append(log, plain("Mounting repositories", strconv.Itoa(repos)))
	} else {
		for _, what := range []string{"the iroost command", "the Claude Code skill", "the shell hook"} {
			log = append(log, entry{dots("Installing "+what, "[ OK ]", width), "ok"})
		}
	}
	return append(log, plain("Starting tmux", "ok"), entry{"Press any key to skip", dimText})
}

// machine is a profile's line: spinning until it answers, then its sessions and repositories, or skipped.
func (v view) machine(name string, width int) entry {
	r, answered := v.res[name]
	switch {
	case !answered:
		return entry{dots("  "+name, "[ "+string(spin[v.frame%10])+string(spin[(v.frame+5)%10])+" ]", width), plainText}
	case r.ok:
		return entry{dots("  "+name, fmt.Sprintf("%d session%s · %d repos  [ OK ]", r.sessions, plural(r.sessions), r.repos), width), "ok"}
	}
	return entry{dots("  "+name, "offline, skipped  [SKIP]", width), "fail"}
}

// The text is in the terminal's own colors, so it reads on a light theme as on a dark one: its text color, and its
// dim one (palette 8). Only the logo, the marks and the bar have colors of their own.
const (
	plainText = "39"
	dimText   = "90"
)

// paint colors a log line: its heading bold, its [ OK ] green, its [SKIP] red.
func paint(e entry) string {
	mark := strings.LastIndex(e.text, "[")
	switch {
	case e.color == "head":
		return "\x1b[1m" + e.text + "\x1b[0m"
	case e.color == "ok" && mark >= 0:
		return "\x1b[" + plainText + "m" + e.text[:mark] + "\x1b[1;38;5;46m" + e.text[mark:] + "\x1b[0m"
	case e.color == "fail" && mark >= 0:
		return "\x1b[" + plainText + "m" + e.text[:mark] + "\x1b[1;38;5;196m" + e.text[mark:] + "\x1b[0m"
	case e.color == "ok" || e.color == "fail": // cut before its mark
		return "\x1b[" + plainText + "m" + e.text + "\x1b[0m"
	}
	return "\x1b[" + e.color + "m" + e.text + "\x1b[0m"
}

// bootLog draws the log: its lines appear one by one, only as many as fit above the status area.
func (v view) bootLog(scr map[int]string) {
	log := v.log(min(v.cols-6, 64))
	shown := min(int(v.t/(v.boot()*0.85)*float64(len(log))+1), len(log))
	first := max(shown-max(v.rows-6, 1)+1, 1)
	for i := first; i <= shown; i++ {
		e := log[i-1]
		e.text = short(e.text, v.cols-4)
		cursor := ""
		if i == shown && v.frame%6 < 3 {
			cursor = " \x1b[" + plainText + "m█\x1b[0m"
		}
		scr[2+i-first] = "  " + paint(e) + cursor
	}
}

// logo draws IROOST over STACK or NEST: it slams in with a decaying shake, then the word switches every 1.6 s.
func (v view) logo(scr map[int]string) {
	s := v.t - v.boot()
	shake := int(float64(v.random(5)-2) * math.Max(1-s/0.6, 0))
	second := "STACK"
	if int(s/1.6)%2 == 1 {
		second = "NEST"
	}
	top := (v.rows - 4 - 15) / 2
	if s < 0.3 {
		top += shake
	}
	top = max(top, 1)
	pad := spaces((v.cols-logoWidth)/2 + shake)
	flash := s < 0.08
	for r, line := range word("IROOST", logoWidth) {
		scr[top+1+r] = pad + colored(line, r, flash) + "\x1b[0m"
	}
	for r, line := range word(second, logoWidth) { // after a line's gap, on down the gradient
		scr[top+8+r] = pad + colored(line, 6+r, flash) + "\x1b[0m"
	}
	n := min(int(float64(length(tag))*s/0.8), length(tag))
	scr[top+15] = spaces((v.cols-length(tag))/2) + "\x1b[" + dimText + "m" + string([]rune(tag)[:n]) + "\x1b[0m"
}

// colored is one row of the logo: its blocks in the gradient's color for the row, its ╔═╝ edges dark (the 3D
// shadow), everything white in the flash as it lands.
func colored(line string, step int, flash bool) string {
	var b strings.Builder
	last := ""
	set := func(code, seq string) {
		if last != code {
			b.WriteString(seq)
			last = code
		}
	}
	for _, ch := range line {
		col := "60"
		switch {
		case ch == ' ':
			set("sp", "\x1b[0m")
			b.WriteRune(ch)
			continue
		case flash:
			col = "231"
		case ch == '█':
			col = strconv.Itoa(grad[step])
		}
		set(col, "\x1b[38;5;"+col+"m")
		b.WriteRune(ch)
	}
	return b.String()
}

// small draws one line of logo, for a terminal the big one does not fit.
func (v view) small(scr map[int]string) {
	text := "▟ IROOST ▸ STACK ▙"
	if int((v.t-v.boot())/1.6)%2 == 1 {
		text = "▟ IROOST ▸ NEST ▙"
	}
	scr[max(v.rows/2-2, 1)] = spaces((v.cols-length(text))/2) + fmt.Sprintf("\x1b[1;38;5;%dm", grad[v.frame/3%12]) + text + "\x1b[0m"
}

// footer draws the status line, the bar and the counts, pinned to the bottom.
func (v view) footer(scr map[int]string, frac float64) {
	bw := max(min(v.cols-16, 56), 10)
	x0 := max((v.cols-bw-6)/2, 0)
	msg := short(string(spin[v.frame%10])+" "+v.status(frac), v.cols-x0-1)
	scr[v.rows-3] = spaces(x0) + "\x1b[" + plainText + "m" + msg + "\x1b[0m"
	fill := int(float64(bw) * frac)
	scr[v.rows-2] = spaces(x0) + "\x1b[38;5;51m" + strings.Repeat("━", fill) + "\x1b[38;5;201m╸\x1b[" + dimText + "m" +
		strings.Repeat("─", bw-fill) + "\x1b[0m" + fmt.Sprintf(" \x1b[1m%3d%%\x1b[0m", int(frac*100))
	_, sessions, repos := v.totals()
	line := fmt.Sprintf("0x%04x · %d profiles · %d sessions · %d repos · any key skips", v.random(32768), len(v.names), sessions, repos)
	if length(line) > v.cols-2 {
		line = "any key skips"
	}
	scr[v.rows-1] = spaces((v.cols-length(line))/2) + "\x1b[" + dimText + "m" + line + "\x1b[0m"
}

// screen is the frame: its lines by row, from 1, and how far the splash is (1 and more: over, and no frame).
func (v view) screen() (map[int]string, float64) {
	scr := map[int]string{}
	frac := v.progress()
	switch {
	case frac >= 1:
		return nil, frac
	case v.t < v.boot():
		v.bootLog(scr)
	case v.cols >= logoWidth+4 && v.rows >= 22:
		v.logo(scr)
	default:
		v.small(scr)
	}
	v.footer(scr, frac)
	return scr, frac
}

// terminal is where the splash plays.
type terminal interface {
	Size() (rows, cols int)
	Key() bool // waits a frame's time (45 ms) for a key
	Write(text string)
}

// loop plays the splash on its alternate screen until its time is up or a key is pressed. Each frame is one
// synchronized update (mode 2026) and writes each line once with an erase to its end, never clearing the screen
// first, so the terminal never shows a blank or scrolled frame in between.
func loop(v view, tm terminal, now func() float64, results func() (map[string]reach, bool)) {
	tm.Write("\x1b[?1049h\x1b[?25l")
	defer tm.Write("\x1b[?2026l\x1b[?25h\x1b[?1049l")
	for !tm.Key() {
		v.t = now()
		v.rows, v.cols = tm.Size()
		v.frame++
		v.res, v.done = results()
		scr, _ := v.screen()
		if scr == nil {
			return
		}
		var out strings.Builder
		out.WriteString("\x1b[?2026h\x1b[0m")
		for y := 1; y <= v.rows; y++ {
			fmt.Fprintf(&out, "\x1b[%d;1H%s\x1b[K", y, scr[y])
		}
		out.WriteString("\x1b[?2026l")
		tm.Write(out.String())
	}
}
