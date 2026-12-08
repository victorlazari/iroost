package mascots

// A look is one picture a mascot can show: a state, which of its two frames, how strong a waiting cue, whether the
// pointer is over it, and the milestone badge it wears. Normalising folds the looks that draw the same into one, so
// a picture is sent to the terminal once however it was asked for.

var statesWithPerk = map[State]bool{StateWork: true, StateWait: true, StateReact: true, StateCelebrate: true, StatePerk: true}

// normal is opts reduced to what changes the picture.
func (o RenderOpts) normal() RenderOpts {
	n := RenderOpts{State: o.State, Frame: o.Frame & 1, Milestone: o.Milestone}
	if o.State == StateWait {
		n.WaitLevel = max(1, min(3, o.WaitLevel))
	}
	n.Perk = o.Perk && statesWithPerk[o.State]
	return n
}

var (
	looks  []RenderOpts
	slotOf = map[RenderOpts]int{}
)

func init() {
	for _, st := range []State{StateWork, StateWait, StateIdle, StateReact, StateCelebrate, StateSad, StatePerk} {
		for _, level := range []int{0, 1, 2, 3} {
			if (st == StateWait) == (level == 0) {
				continue
			}
			for frame := range 2 {
				for _, perk := range []bool{false, true} {
					for m := MilestoneNone; m <= MilestoneCrown; m++ {
						o := RenderOpts{State: st, Frame: frame, WaitLevel: level, Perk: perk, Milestone: m}.normal()
						if _, dup := slotOf[o]; !dup {
							slotOf[o] = len(looks)
							looks = append(looks, o)
						}
					}
				}
			}
		}
	}
}

// AllLooks lists every distinct look, in slot order.
func AllLooks() []RenderOpts { return append([]RenderOpts(nil), looks...) }

// Slot numbers the look (0..255) for ImageID: equal pictures share a slot, different ones never do.
func (o RenderOpts) Slot() int { return slotOf[o.normal()] }
