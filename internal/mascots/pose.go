package mascots

import "github.com/victorlazari/iroost/internal/collect"

// Situation is what the panel knows of a session that decides how its mascot looks.
type Situation struct {
	State      collect.State
	IdleSecs   int
	Exited     bool // its agent left; the session waits for Enter
	Offline    bool // its machine did not answer: these are the rows from the last time it did
	Unread     bool // it finished and nobody has looked yet
	SleepAfter int  // seconds idle before the mascot sleeps
}

// waitMinutes is how long a question goes unanswered before each stronger cue; the third is the last.
const (
	waitStep  = 60
	waitLevel = 3
)

// PoseFor is the state a mascot shows for a session: asleep when its machine is gone, sad when its agent left,
// working, asking (harder for each minute, up to the third level and no further), celebrating a reply nobody has
// seen, asleep after a long idle, else awake and at rest.
func PoseFor(s Situation) RenderOpts {
	switch {
	case s.Offline:
		return RenderOpts{State: StateIdle}
	case s.Exited:
		return RenderOpts{State: StateSad}
	case s.State == collect.Work:
		return RenderOpts{State: StateWork}
	case s.State == collect.Wait:
		return RenderOpts{State: StateWait, WaitLevel: min(waitLevel, 1+s.IdleSecs/waitStep)}
	case s.Unread:
		return RenderOpts{State: StateCelebrate}
	case s.IdleSecs >= s.SleepAfter:
		return RenderOpts{State: StateIdle}
	}
	return RenderOpts{State: StatePerk}
}

// marks are the text a reaction leaves on a card where the art cannot show it (Pokémon's cut sprites, the text
// theme): one for each theme, so a cat purrs ♥ and a bird chirps ♪.
var marks = map[string]string{
	"pokemon": "◓", "birds": "♪", "cats": "♥", "space": "✦", "plants": "✿", "weather": "☼", "monsters": "☻", "ocean": "°",
}

const defaultMark = "♥"

// ReactionMark is the short text for a mascot of theme that reacts in state; empty when state is no reaction.
// Winning and losing read the same in every theme.
func ReactionMark(theme string, state State) string {
	switch state {
	case StateReact:
		if m, ok := marks[theme]; ok {
			return m
		}
		return defaultMark
	case StateCelebrate:
		return "★"
	case StateSad:
		return "…"
	}
	return ""
}

// Tour is the states a preview walks through, a frame at a time: working, asking at each strength, asleep, then the
// reactions. Each state shows both frames, so it moves.
func Tour() []RenderOpts {
	var tour []RenderOpts
	for _, step := range []RenderOpts{{State: StateWork}, {State: StateWait, WaitLevel: 1}, {State: StateWait, WaitLevel: 2},
		{State: StateWait, WaitLevel: 3}, {State: StateIdle}, {State: StateReact}, {State: StateCelebrate}, {State: StateSad}} {
		for frame := range 2 {
			step.Frame = frame
			tour = append(tour, step)
		}
	}
	return tour
}

// Caption says what a look is, in words.
func Caption(o RenderOpts) string {
	switch o.State {
	case StateWork:
		return "working"
	case StateWait:
		return [...]string{"", "waiting on you", "waiting on you, a while now", "still waiting on you"}[max(1, min(3, o.WaitLevel))]
	case StateIdle:
		return "asleep"
	case StateReact:
		return "petted"
	case StateCelebrate:
		return "celebrating"
	case StateSad:
		return "sad"
	}
	return "resting"
}
