package mascots

import (
	"slices"
	"testing"

	"github.com/victorlazari/iroost/internal/collect"
)

func TestAPoseFollowsWhatTheSessionDoes(t *testing.T) {
	for _, c := range []struct {
		name string
		in   Situation
		want RenderOpts
	}{
		{"working", Situation{State: collect.Work}, RenderOpts{State: StateWork}},
		{"just asked", Situation{State: collect.Wait}, RenderOpts{State: StateWait, WaitLevel: 1}},
		{"asking for a minute", Situation{State: collect.Wait, IdleSecs: 60}, RenderOpts{State: StateWait, WaitLevel: 2}},
		{"asking for ten minutes", Situation{State: collect.Wait, IdleSecs: 600}, RenderOpts{State: StateWait, WaitLevel: 3}},
		{"its agent left", Situation{State: collect.Wait, Exited: true}, RenderOpts{State: StateSad}},
		{"answered, not looked at", Situation{State: collect.Idle, Unread: true}, RenderOpts{State: StateCelebrate}},
		{"idle a moment", Situation{State: collect.Idle, IdleSecs: 30, SleepAfter: 180}, RenderOpts{State: StatePerk}},
		{"idle past the sleep limit", Situation{State: collect.Idle, IdleSecs: 180, SleepAfter: 180}, RenderOpts{State: StateIdle}},
		{"its machine is offline", Situation{State: collect.Work, Offline: true}, RenderOpts{State: StateIdle}},
		{"offline and asking", Situation{State: collect.Wait, Offline: true}, RenderOpts{State: StateIdle}},
	} {
		if got := PoseFor(c.in); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// A waiting mascot asks harder as the minutes pass, but never past a third level, and the third is the same
// picture however long it goes on: nothing flashes faster or louder.
func TestTheWaitingCueGrowsStrongerThenStaysCalm(t *testing.T) {
	var levels []int
	for _, secs := range []int{0, 30, 60, 119, 120, 600, 36000} {
		levels = append(levels, PoseFor(Situation{State: collect.Wait, IdleSecs: secs}).WaitLevel)
	}
	if !slices.Equal(levels, []int{1, 1, 2, 2, 3, 3, 3}) {
		t.Fatalf("%v", levels)
	}
	reg := Default()
	p := reg.Pack("cats")
	c := p.Characters[0]
	plain := Render(p, c, RenderOpts{State: StatePerk})
	cue := func(level int) (n int) {
		g := Render(p, c, RenderOpts{State: StateWait, WaitLevel: level})
		for y := range GridH {
			for x := range GridW {
				if g[y][x] != plain[y][x] {
					n++
				}
			}
		}
		return n
	}
	if !(cue(1) < cue(2) && cue(2) <= cue(3)) {
		t.Fatalf("the cue grows: %d %d %d pixels", cue(1), cue(2), cue(3))
	}
	if Render(p, c, RenderOpts{State: StateWait, WaitLevel: 3}) != Render(p, c, RenderOpts{State: StateWait, WaitLevel: 9}) {
		t.Fatal("past the third level the picture does not change")
	}
}

// What a reaction draws: the pixels that differ from the resting mascot, at the reaction's first frame.
func reactionPixels(p *Pack) map[[2]int]bool {
	c := p.Characters[0]
	rest, react := Render(p, c, RenderOpts{State: StatePerk}), Render(p, c, RenderOpts{State: StateReact})
	set := map[[2]int]bool{}
	for y := range GridH {
		for x := range GridW {
			if rest[y][x] != react[y][x] {
				set[[2]int{y, x}] = true
			}
		}
	}
	return set
}

func TestEveryPackReactsInItsOwnWay(t *testing.T) {
	reg := Default()
	seen := map[string]string{}
	for _, id := range reg.IDs() {
		p := reg.Pack(id)
		px := reactionPixels(p)
		if len(px) == 0 {
			t.Fatalf("%s does not react", id)
		}
		key := ""
		for y := range GridH {
			for x := range GridW {
				if px[[2]int{y, x}] {
					key += string(rune('A'+y)) + string(rune('a'+x))
				}
			}
		}
		if other, dup := seen[key]; dup {
			t.Errorf("%s reacts as %s does", id, other)
		}
		seen[key] = id
		g0, g1 := Render(p, p.Characters[0], RenderOpts{State: StateReact}), Render(p, p.Characters[0], RenderOpts{State: StateReact, Frame: 1})
		if g0 == g1 {
			t.Errorf("%s's reaction does not move", id)
		}
	}
}

func TestEveryThemeHasATextReactionToo(t *testing.T) {
	seen := map[string]string{}
	themes := append([]string{"pokemon"}, Default().IDs()...)
	for _, id := range themes {
		mark := ReactionMark(id, StateReact)
		if mark == "" {
			t.Fatalf("%s has no mark for a pet", id)
		}
		if other, dup := seen[mark]; dup {
			t.Errorf("%s and %s show the same mark %q", id, other, mark)
		}
		seen[mark] = id
		if ReactionMark(id, StateCelebrate) == "" || ReactionMark(id, StateSad) == "" {
			t.Errorf("%s has no mark for a win or a loss", id)
		}
	}
	if ReactionMark("a-user-pack", StateReact) == "" {
		t.Fatal("a pack of the person's own reacts too")
	}
	if ReactionMark("cats", StateWork) != "" {
		t.Fatal("working is no reaction")
	}
}

func TestTheTourShowsEveryStateAndEveryWaitLevel(t *testing.T) {
	states, levels := map[State]bool{}, map[int]bool{}
	frames := map[int]bool{}
	for _, o := range Tour() {
		states[o.State] = true
		frames[o.Frame] = true
		if o.State == StateWait {
			levels[o.WaitLevel] = true
		}
	}
	for _, st := range []State{StateWork, StateWait, StateIdle, StateReact, StateCelebrate, StateSad} {
		if !states[st] {
			t.Errorf("the tour skips %s", st)
		}
	}
	if len(levels) != 3 || len(frames) != 2 {
		t.Fatalf("levels %v frames %v", levels, frames)
	}
	if Tour()[0].State != StateWork {
		t.Fatal("it starts on the mascot at work")
	}
}

func TestEveryTourStepHasACaption(t *testing.T) {
	seen := map[string]bool{}
	for _, o := range Tour() {
		c := Caption(o)
		if c == "" {
			t.Fatalf("%+v", o)
		}
		seen[c] = true
	}
	if len(seen) < 7 {
		t.Fatalf("%v", seen)
	}
}
