package profile

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Layout is the sidebar's arrangement (layout.conf): the profiles' order, the blank lines above each, where the pull
// requests start (PRGap blank lines above them), how many show (PRMax; 0 collapses them) and how many sessions show
// (SessMax; 0: all).
type Layout struct {
	Order   []string
	Gaps    map[string]int
	PRGap   int
	PRMax   int
	SessMax int
}

const (
	maxProfileGap = 8
	maxPRGapStep  = 10
	maxPRRows     = 20
)

// LoadLayout reads layout.conf; a missing file or a value out of range keeps the default.
func LoadLayout(path string) Layout {
	l := Layout{PRGap: 3, PRMax: 10}
	b, err := os.ReadFile(path)
	if err != nil {
		return l
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(line, "=")
		switch k {
		case "order":
			l.Order = splitList(v)
		case "gaps":
			l.Gaps = parseGaps(v)
		case "pr_gap":
			setUpTo(&l.PRGap, v, 12)
		case "pr_max":
			setUpTo(&l.PRMax, v, maxPRRows)
		case "sess_max":
			setUpTo(&l.SessMax, v, 30)
		}
	}
	return l
}

func splitList(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parseGaps(v string) map[string]int {
	var gaps map[string]int
	for _, kv := range splitList(v) {
		name, n, ok := strings.Cut(kv, ":")
		g, err := strconv.ParseUint(n, 10, 31)
		if !ok || name == "" || err != nil {
			continue
		}
		if gaps == nil {
			gaps = map[string]int{}
		}
		gaps[name] = int(g)
	}
	return gaps
}

func setUpTo(dst *int, v string, max int) {
	if n, err := strconv.ParseUint(v, 10, 31); err == nil && int(n) <= max {
		*dst = int(n)
	}
}

// Save writes layout.conf whole (a rename, so a reader never sees half of it).
func (l Layout) Save(path string) error {
	names := make([]string, 0, len(l.Gaps))
	for n := range l.Gaps {
		names = append(names, n)
	}
	sort.Strings(names)
	gaps := make([]string, len(names))
	for i, n := range names {
		gaps[i] = n + ":" + strconv.Itoa(l.Gaps[n])
	}
	body := fmt.Sprintf("order=%s\ngaps=%s\npr_gap=%d\npr_max=%d\nsess_max=%d\n",
		strings.Join(l.Order, ","), strings.Join(gaps, ","), l.PRGap, l.PRMax, l.SessMax)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Gap is the number of blank lines above a profile: what the layout says, else none above the first listed profile
// (idx 1) and one above each later one.
func (l Layout) Gap(name string, idx int) int {
	g, set := l.Gaps[name]
	if !set {
		if idx <= 1 {
			return 0
		}
		return 1
	}
	return min(g, maxProfileGap) // never negative: the file's are parsed unsigned, and a step stops at 0
}

// MoveProfile moves a profile one place up (delta -1) or down (+1) among names, the current order, and keeps the
// result as the layout's order. It reports whether anything moved.
func (l *Layout) MoveProfile(names []string, name string, delta int) bool {
	order := append([]string(nil), names...)
	i := indexOf(order, name)
	j := i + delta
	if i < 0 || j < 0 || j >= len(order) {
		return false
	}
	order[i], order[j] = order[j], order[i]
	l.Order = order
	return true
}

// StepProfileGap adds (delta +1) or removes (-1) a blank line above a profile, between 0 and 8.
func (l *Layout) StepProfileGap(names []string, name string, delta int) {
	g := l.Gap(name, indexOf(names, name)+1) + delta
	if l.Gaps == nil {
		l.Gaps = map[string]int{}
	}
	l.Gaps[name] = min(max(g, 0), maxProfileGap)
}

// MovePRs moves the pull requests section up (delta -1: one blank line less above it, one more row) or down (+1).
func (l *Layout) MovePRs(delta int) {
	switch {
	case delta < 0:
		l.PRGap = max(l.PRGap-1, 0)
		l.PRMax = min(l.PRMax+1, maxPRRows)
	case delta > 0:
		l.PRGap = min(l.PRGap+1, maxPRGapStep)
		l.PRMax = max(l.PRMax-1, 1)
	}
}

// StepPRMax shows one more (delta +1) or one fewer (-1) pull request, between 0 (collapsed) and 20.
func (l *Layout) StepPRMax(delta int) { l.PRMax = min(max(l.PRMax+delta, 0), maxPRRows) }

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}
