package panel

import (
	"context"
	"fmt"
	"github.com/victorlazari/iroost/internal/mascots"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/victorlazari/iroost/internal/pokemon"
	"github.com/victorlazari/iroost/internal/render"
	"github.com/victorlazari/iroost/internal/viewer"
)

type (
	petsMsg struct{ pets Pets }
	// sentMsg says the terminal has these pictures since at.
	sentMsg struct {
		ids []int
		at  time.Time
	}
	musicMsg    struct{ music *render.Music }
	askMusicMsg struct{}
)

const (
	resendAfter = 10 * time.Minute // a picture is sent again then: the terminal may have been reset
	musicEvery  = 2                // in polls
	afterButton = 300 * time.Millisecond
)

// petsCmd asks which Pokémon the listed sessions have.
func (m *Model) petsCmd(fresh bool) tea.Cmd {
	w, rows, unread := m.world, m.rows(), m.unread
	return func() tea.Msg { return petsMsg{w.Pets(rows, unread, fresh)} }
}

// retheme draws the cards again after the theme or a session's Pokémon changed.
func (m *Model) retheme() tea.Cmd { return m.petsCmd(false) }

// themed takes the theme in. A picture the terminal does not have yet is sent first, past the renderer and in one
// write; its cells are drawn once it is there.
func (m *Model) themed(p Pets) tea.Cmd {
	m.pets = p
	var ids []int
	now := m.world.Now()
	for id := range p.Pictures {
		if at, ok := m.sent[id]; !ok || now.Sub(at) >= resendAfter {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return m.rebuild()
	}
	slices.Sort(ids)
	var seq strings.Builder
	for _, id := range ids {
		seq.WriteString(pokemon.Transmit(id, p.Pictures[id]))
	}
	return tea.Batch(m.rebuild(), tea.Sequence(tea.Raw(seq.String()), func() tea.Msg { return sentMsg{ids, now} }))
}

func (m *Model) sentPictures(msg sentMsg) tea.Cmd {
	if m.sent == nil {
		m.sent = map[int]time.Time{}
	}
	for _, id := range msg.ids {
		m.sent[id] = msg.at
		delete(m.sending, id)
	}
	return m.rebuild()
}

// choosePokemon is p: the session's theme (Pokémon, or a mascot pack), then its character. Typing narrows each list.
func (m *Model) choosePokemon(key string) tea.Cmd {
	prof, name, ok := viewer.SplitKey(key)
	if !ok {
		return nil
	}
	w := m.world
	return func() tea.Msg {
		reg := w.MascotPacks()
		return doMsg(func(m *Model) tea.Cmd { return m.themePicker(prof, name, reg) })
	}
}

// themePicker is the first menu of p: Pokémon, then each pack.
func (m *Model) themePicker(prof, name string, reg *mascots.Registry) tea.Cmd {
	w := m.world
	choices := []render.Choice{plain("pokemon", "Pokémon")}
	for _, id := range reg.IDs() {
		choices = append(choices, plain(id, reg.Pack(id).Title))
	}
	m.open(overlay{Overlay: render.Overlay{Input: true, Prompt: "Theme for " + name + " › ", Choices: choices}, done: func(m *Model, id string) tea.Cmd {
		if id != "pokemon" {
			return m.characterPicker(prof, name, reg.Pack(id))
		}
		return func() tea.Msg {
			sprites := w.Sprites()
			return doMsg(func(m *Model) tea.Cmd { m.pokemonMenu(prof, name, sprites); return nil })
		}
	}})
	return nil
}

// previewEvery is how often a mascot's preview moves on to its next look.
const previewEvery = 700 * time.Millisecond

type previewMsg struct{ seq int }

// on moves the preview of the overlay that asked (a newer overlay has another number) to its next look.
func (e previewMsg) on(m *Model) tea.Cmd {
	if m.ov == nil || m.ovSeq != e.seq || m.ov.preview == nil {
		return nil
	}
	m.ov.step++
	m.ov.show()
	return m.opts.After(previewEvery, e)
}

// characterPicker is the second menu: Shuffle, then the pack's characters, each previewed walking through the
// states a mascot has (work, waiting, asleep, the reactions). With motion off the preview holds its first look.
func (m *Model) characterPicker(prof, name string, p *mascots.Pack) tea.Cmd {
	key := prof + "/" + name
	now, here := m.pets.Mascots[key]
	here = here && now.Pack.ID == p.ID
	choices := []render.Choice{plain("shuffle", "Shuffle")}
	for _, c := range p.Characters {
		choices = append(choices, plain(strconv.Itoa(c.ID), c.Name))
	}
	var title []string
	if here {
		title = []string{" now " + now.Char.Tag()}
	}
	ov := overlay{Overlay: render.Overlay{Title: title, Input: true, Prompt: p.Title + " › ", Choices: choices},
		preview: func(id string, step int) []string { return characterPreview(p, id, step) },
		done: func(m *Model, id string) tea.Cmd {
			n, _ := strconv.Atoi(id)
			if id == "shuffle" {
				n = shuffled(p, now.ID, here)
			}
			w := m.world
			return tea.Sequence(func() tea.Msg { w.SetMascot(prof, name, p.ID, n); return nil }, m.retheme())
		}}
	m.open(ov)
	if here {
		m.ov.highlight(strconv.Itoa(now.ID))
	}
	if !m.opts.Motion {
		return nil
	}
	return m.opts.After(previewEvery, previewMsg{m.ovSeq})
}

// shuffled is a random character of p, never the one the session has (a shuffle that lands on it shows nothing).
func shuffled(p *mascots.Pack, current int, has bool) int {
	pool := make([]int, 0, len(p.Characters))
	for _, c := range p.Characters {
		if !has || c.ID != current || len(p.Characters) == 1 {
			pool = append(pool, c.ID)
		}
	}
	return pool[rand.IntN(len(pool))]
}

// characterPreview is the highlighted choice's preview: the character at its step of the tour, in words under it.
func characterPreview(p *mascots.Pack, id string, step int) []string {
	if id == "shuffle" {
		return []string{"Choose a random " + p.Title + " mascot"}
	}
	n, _ := strconv.Atoi(id)
	c, ok := p.CharacterByID(n)
	if !ok {
		return nil
	}
	tour := mascots.Tour()
	look := tour[step%len(tour)]
	caption := mascots.Caption(look)
	if look.State == mascots.StateReact {
		caption += " · " + c.Name + " " + p.ReactionVerb
	}
	return append(mascots.BlocksFull(mascots.Render(p, c, look)), "\x1b[90m"+caption+"\x1b[m")
}

func (m *Model) pokemonMenu(prof, name string, sprites map[int][]string) {
	choices := make([]render.Choice, pokemon.Count)
	for i := range choices {
		choices[i] = plain(strconv.Itoa(i+1), fmt.Sprintf("%03d %s", i+1, pokemon.Name(i+1)))
	}
	var title []string
	now := m.pets.Of[prof+"/"+name]
	if now != 0 {
		title = []string{" now " + pokemon.Tag(now)}
	}
	m.open(overlay{
		Overlay: render.Overlay{Title: title, Input: true, Prompt: "Pokémon for " + name + " › ", Choices: choices},
		preview: func(id string, _ int) []string {
			n, _ := strconv.Atoi(id)
			if art := sprites[n]; len(art) == pokemon.Lines {
				return art
			}
			return append(pokemon.Ball(), "\x1b[90mits sprite is cut when it is chosen\x1b[m")
		},
		done: func(m *Model, id string) tea.Cmd {
			n, _ := strconv.Atoi(id)
			w := m.world
			return tea.Sequence(func() tea.Msg { w.SetPokemon(prof, name, n); return nil }, m.retheme())
		},
	})
	m.ov.highlight(strconv.Itoa(now))
}

// askMusic asks Spotify what plays.
func (m *Model) askMusic() tea.Cmd {
	if !m.opts.Music {
		return nil
	}
	w := m.world
	return func() tea.Msg { return musicMsg{w.Music(context.Background())} }
}

// playing takes in what Spotify plays. The block's lines are the list's when it goes, so the highlight is kept in
// sight either way.
func (m *Model) playing(mu *render.Music) tea.Cmd {
	room := m.room()
	m.music = mu
	if m.room() != room {
		return m.rebuild() // the pinned pull requests are sized to the list's lines
	}
	return nil
}

// room is the window's height without the music's block: what the header, the list and the footer share.
func (m Model) room() int { return m.height - render.MusicLines(m.width, m.music) }

// musicClick is a click on the music's block: a button, or a place on the bar.
func (m *Model) musicClick(part render.MusicPart, secs int) tea.Cmd {
	action := map[render.MusicPart]string{render.MusicPrev: "prev", render.MusicPlay: "playpause", render.MusicNext: "next",
		render.MusicSeek: "seek"}[part]
	w := m.world
	return tea.Sequence(func() tea.Msg { w.Play(context.Background(), action, secs); return nil },
		m.opts.After(afterButton, askMusicMsg{}))
}
