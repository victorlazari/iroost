package panel

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/mascots"
	"github.com/victorlazari/iroost/internal/pokemon"
	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/viewer"
)

// reaction is what a mascot does for a moment after something happened to it: a pet, a finished task.
type reaction struct {
	state mascots.State
	until time.Time
	seq   int // the reaction's own number: the timer that ends it must find it still there
}

// reactFor is how long a reaction lasts.
const reactFor = 3 * time.Second

type reactEndMsg struct {
	key string
	seq int
}

func (e reactEndMsg) on(m *Model) tea.Cmd {
	if r, ok := m.react[e.key]; ok && r.seq == e.seq {
		delete(m.react, e.key)
	}
	return m.rebuild()
}

// reacts shows session key's mascot in state for reactFor, and draws it now.
func (m *Model) reacts(key string, state mascots.State) tea.Cmd {
	if m.react == nil {
		m.react = map[string]reaction{}
	}
	m.reactSeq++
	m.react[key] = reaction{state: state, until: m.world.Now().Add(reactFor), seq: m.reactSeq}
	return tea.Batch(m.rebuild(), m.opts.After(reactFor, reactEndMsg{key, m.reactSeq}))
}

// reaction is the reaction in progress on a session, if any.
func (m *Model) reactionOf(key string) (mascots.State, bool) {
	r, ok := m.react[key]
	if !ok || !m.world.Now().Before(r.until) {
		return "", false
	}
	return r.state, true
}

// mascotFrame is the mascots' animation frame. They change every two steps of the clock, so a mascot moves calmly; with
// motion off they stay in the first.
func (m *Model) mascotFrame() int {
	if !m.opts.Motion {
		return 0
	}
	return m.tick / 2 & 1
}

var petModes = map[string]render.PetMode{"text": render.PetsText, "sprite": render.PetsSprite}

// petsData is the theme as the list draws it: every session's mascot as it looks now (what its session does, a
// reaction, its badge), a picture where the terminal has it, else the half blocks.
func (m *Model) petsData(rows []collect.Rows) render.Pets {
	mode := petModes[m.pets.Mode]
	p := render.Pets{Mode: mode, SleepAfter: m.pets.SleepAfter, Of: map[string]render.Pet{}}
	m.shown = map[int]bool{}
	for _, r := range rows {
		for _, s := range r.Sessions {
			key := r.Profile + "/" + s.Name
			offline := r.Health == collect.Stale
			if seat, ok := m.pets.Mascots[key]; ok {
				p.Of[key] = m.mascot(seat, key, s, offline, mode == render.PetsSprite)
			} else if n, ok := m.pets.Of[key]; ok {
				p.Of[key] = m.pokemon(n, key, offline)
			}
		}
	}
	return p
}

// mood adds what every theme shares to a card's pet: a reaction, the milestone badge, sleeping when offline.
// art says the mascot's own picture draws the badge.
func (m *Model) mood(pet render.Pet, theme string, key string, offline, art bool) (render.Pet, mascots.Milestone, mascots.State) {
	pet.Offline = offline
	st := m.pets.Stats[key]
	ms := mascots.MilestoneFor(st.Pets, st.Tasks)
	if !art {
		pet.Badge = mascots.MilestoneMark(ms)
	}
	state, reacting := m.reactionOf(key)
	if reacting {
		pet.Cue = mascots.ReactionMark(theme, state)
	}
	return pet, ms, state
}

// pokemon is a Pokémon's card art: its picture when the terminal has it, else its half blocks or a ball.
func (m *Model) pokemon(n int, key string, offline bool) render.Pet {
	pet := render.Pet{Number: n, Awake: m.pets.Blocks[n].Awake, Asleep: m.pets.Blocks[n].Asleep}
	if m.has(n) {
		pet.Awake = pokemon.Placeholder(n)
		pet.Asleep = pet.Awake
	}
	if m.has(n + pokemon.SleepIDs) {
		pet.Asleep = pokemon.Placeholder(n + pokemon.SleepIDs)
	}
	pet, _, _ = m.mood(pet, "pokemon", key, offline, false)
	return pet
}

// mascot is a pack mascot's card art in the look its session, a reaction and the pointer give it.
func (m *Model) mascot(seat mascots.Seat, key string, s collect.Session, offline, art bool) render.Pet {
	pet, ms, reacted := m.mood(render.Pet{Tag: seat.Char.Tag()}, seat.Pack.ID, key, offline, art)
	look := mascots.PoseFor(mascots.Situation{State: s.State, IdleSecs: s.IdleSecs, Exited: s.Exited(), Offline: offline,
		Unread: m.unread[key] == alert.Done, SleepAfter: m.pets.SleepAfter})
	if reacted != "" {
		look = mascots.RenderOpts{State: reacted}
	}
	look.Frame, look.Perk, look.Milestone = m.mascotFrame(), m.hover == key, ms
	pet.Number = mascots.ImageID(seat.Theme, seat.ID, look.Slot())
	grid := mascots.Render(seat.Pack, seat.Char, look)
	pet.Awake = mascots.Blocks(grid)
	pet.Asleep = pet.Awake
	if art && m.pets.Pictures != nil {
		if m.png == nil {
			m.png = map[int][]byte{}
		}
		if m.png[pet.Number] == nil {
			m.png[pet.Number] = mascots.PNG(grid)
		}
		m.shown[pet.Number] = true
		if m.has(pet.Number) {
			pet.Awake = pokemon.Placeholder(pet.Number)
			pet.Asleep = pet.Awake
		}
	}
	return pet
}

// transmit sends the mascot pictures the cards need and the terminal does not have: past the renderer, once each,
// and again after resendAfter. Their cells are drawn as placeholders once they are there.
func (m *Model) transmit() tea.Cmd {
	now := m.world.Now()
	var ids []int
	for id := range m.shown {
		if at, ok := m.sent[id]; (!ok || now.Sub(at) >= resendAfter) && !m.sending[id] {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	if m.sending == nil {
		m.sending = map[int]bool{}
	}
	var seq strings.Builder
	for _, id := range ids {
		m.sending[id] = true
		seq.WriteString(pokemon.Transmit(id, m.png[id]))
	}
	return tea.Sequence(tea.Raw(seq.String()), func() tea.Msg { return sentMsg{ids, now} })
}

// has reports whether the terminal has picture id, and the theme still draws pictures.
func (m *Model) has(id int) bool {
	_, sent := m.sent[id]
	return sent && m.pets.Pictures != nil && (m.pets.Pictures[id] != nil || m.png[id] != nil)
}

type petMsg struct {
	key   string
	stats mascots.Stats
}

func (e petMsg) on(m *Model) tea.Cmd {
	if m.pets.Stats == nil {
		m.pets.Stats = map[string]mascots.Stats{}
	}
	m.pets.Stats[e.key] = e.stats
	return m.rebuild()
}

// pet is a pet on a session's mascot: it reacts at once, and the count is kept by one small write off the event
// loop. A heading, a pull request, or a theme that shows no mascot has nothing to pet.
func (m *Model) pet(key string) tea.Cmd {
	prof, name, ok := viewer.SplitKey(key)
	if !ok || m.pets.Mode == "off" || !m.mascotKey(key) {
		return nil
	}
	w := m.world
	return tea.Batch(m.reacts(key, mascots.StateReact), func() tea.Msg { return petMsg{key, w.Pet(prof, name)} })
}

// mascotKey: the session has a mascot (a pack's, or a Pokémon).
func (m *Model) mascotKey(key string) bool {
	_, pack := m.pets.Mascots[key]
	_, pokemon := m.pets.Of[key]
	return pack || pokemon
}

// onMascot: column x of a click on item i is over the mascot's picture (only drawn in the sprite theme).
func (m *Model) onMascot(x, i int) bool {
	return len(m.list.Items[i].Art) > 0 && x >= render.ArtGutter && x < render.ArtGutter+pokemon.Cells
}

// pointer follows the pointer, where the terminal reports it: the mascot under it perks up. It redraws only when the
// pointer moves from one mascot to another.
func (m *Model) pointer(x, y int) tea.Cmd {
	if m.ov != nil {
		return nil
	}
	over := ""
	if i, ok := m.frame().ItemAt(y); ok && m.onMascot(x, i) {
		over = m.list.Items[i].Key
	}
	if over == m.hover {
		return nil
	}
	m.hover = over
	return m.rebuild()
}

// celebrate shows what happened to the sessions: a finished task or a merge is a win, a failing check a loss.
func (m *Model) celebrate(events []mascots.Event) tea.Cmd {
	var cmds []tea.Cmd
	for _, e := range events {
		if m.mascotKey(e.Key()) {
			cmds = append(cmds, m.reacts(e.Key(), e.State()))
		}
	}
	return tea.Batch(cmds...)
}
