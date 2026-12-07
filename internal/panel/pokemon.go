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
	}
	return m.rebuild()
}

var petModes = map[string]render.PetMode{"text": render.PetsText, "sprite": render.PetsSprite}

// petsData is the theme as the list draws it: a picture the terminal has, else the half blocks.
func (m *Model) petsData() render.Pets {
	p := render.Pets{Mode: petModes[m.pets.Mode], SleepAfter: m.pets.SleepAfter, Of: map[string]render.Pet{}}
	for key, n := range m.pets.Of {
		pet := render.Pet{Number: n, Awake: m.pets.Blocks[n].Awake, Asleep: m.pets.Blocks[n].Asleep}
		if m.has(n) {
			pet.Awake = pokemon.Placeholder(n)
			pet.Asleep = pet.Awake
		}
		if m.has(n + pokemon.SleepIDs) {
			pet.Asleep = pokemon.Placeholder(n + pokemon.SleepIDs)
		}
		p.Of[key] = pet
	}
	for key, pet := range m.pets.Themed {
		if m.has(pet.Number) {
			pet.Awake = pokemon.Placeholder(pet.Number)
			pet.Asleep = pet.Awake
		}
		p.Of[key] = pet
	}
	return p
}

// has reports whether the terminal has picture id, and the theme still draws pictures.
func (m *Model) has(id int) bool {
	_, sent := m.sent[id]
	return sent && m.pets.Pictures[id] != nil
}

// choosePokemon is p: the session's Pokémon from the 151. Typing a name or a number narrows them.
func (m *Model) choosePokemon(key string) tea.Cmd {
	prof, name, ok := viewer.SplitKey(key)
	if !ok {
		return nil
	}
	w := m.world
	return func() tea.Msg {
		if packs, ok := w.(interface {
			MascotPacks() *mascots.Registry
			SetMascot(string, string, string, int)
		}); ok {
			reg := packs.MascotPacks()
			return doMsg(func(m *Model) tea.Cmd {
				choices := []render.Choice{plain("pokemon", "Pokémon")}
				for _, id := range reg.IDs() {
					choices = append(choices, plain(id, reg.Pack(id).Title))
				}
				m.open(overlay{Overlay: render.Overlay{Input: true, Prompt: "Theme for " + name + " › ", Choices: choices}, done: func(m *Model, id string) tea.Cmd {
					if id == "pokemon" {
						return func() tea.Msg {
							sprites := w.Sprites()
							return doMsg(func(m *Model) tea.Cmd { m.pokemonMenu(prof, name, sprites); return nil })
						}
					}
					p := reg.Pack(id)
					characters := []render.Choice{plain("shuffle", "Shuffle")}
					for _, c := range p.Characters {
						characters = append(characters, plain(strconv.Itoa(c.ID), c.Name))
					}
					m.open(overlay{Overlay: render.Overlay{Input: true, Prompt: p.Title + " › ", Choices: characters}, preview: func(id string) []string {
						if id == "shuffle" {
							return []string{"Choose a random " + p.Title + " mascot"}
						}
						n, _ := strconv.Atoi(id)
						c, _ := p.CharacterByID(n)
						return mascots.BlocksFull(mascots.Render(p, c, mascots.RenderOpts{State: mascots.StateWork}))
					}, done: func(m *Model, id string) tea.Cmd {
						n, _ := strconv.Atoi(id)
						if id == "shuffle" {
							n = p.Characters[rand.IntN(len(p.Characters))].ID
						}
						return tea.Sequence(func() tea.Msg { packs.SetMascot(prof, name, p.ID, n); return nil }, m.retheme())
					}})
					return nil
				}})
				return nil
			})
		}
		sprites := w.Sprites()
		return doMsg(func(m *Model) tea.Cmd { m.pokemonMenu(prof, name, sprites); return nil })
	}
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
		preview: func(id string) []string {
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
	m.music = mu
	m.offset = min(m.offset, m.list.MaxOffset(m.room()))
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
