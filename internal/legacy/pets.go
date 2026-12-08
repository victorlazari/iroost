package legacy

import (
	"context"
	"github.com/victorlazari/iroost/internal/mascots"
	"path/filepath"
	"strconv"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/panel"
	"github.com/victorlazari/iroost/internal/pokemon"
	"github.com/victorlazari/iroost/internal/prs"
	"github.com/victorlazari/iroost/internal/render"
)

func (b *Bridge) art() pokemon.Art { return pokemon.Art{Dir: b.state("pokemon-art")} }

// Pictures reports whether the terminal draws pictures (the Kitty graphics protocol): Ghostty and kitty, not
// through tmux. IROOST_POKEMON_IMAGES=0 never, 1 always.
func (b *Bridge) Pictures() bool {
	switch b.Getenv("IROOST_POKEMON_IMAGES") {
	case "0", "halfblocks":
		return false
	case "1":
		return true
	}
	return b.Getenv("TMUX") == "" &&
		(b.Getenv("TERM_PROGRAM") == "ghostty" || b.Getenv("GHOSTTY_RESOURCES_DIR") != "" || b.Getenv("KITTY_WINDOW_ID") != "")
}

// petMode is the theme as it can show here: sprites need either pictures or a person who asked for half blocks
// (they are coarse); otherwise the cards carry text tags. Cutting them needs nothing: `iroost _art` does it itself.
func (b *Bridge) petMode() string {
	mode := b.Theme().Mode
	images := b.Getenv("IROOST_POKEMON_IMAGES")
	if mode == "sprite" && !b.Pictures() && images != "0" && images != "halfblocks" {
		return "text"
	}
	return mode
}

// maxCuts is how many sprites one refresh starts cutting.
const maxCuts = 3

// Pets gives every session its Pokémon, with the art its card needs. A refresh also writes the browser strip's
// file when a browser is connected, and has missing art cut in the background.
func (b *Bridge) Pets(rows []collect.Rows, unread map[string]alert.Kind, fresh bool) panel.Pets {
	b.pets.Lock()
	defer b.pets.Unlock()
	p := panel.Pets{Mode: b.petMode(), SleepAfter: pokemon.SleepAfter(b.Getenv("IROOST_POKEMON_SLEEP")),
		Of: map[string]int{}, Blocks: map[int]panel.Sprite{}}
	if p.Mode == "off" {
		return p
	}
	if p.Mode == "sprite" && b.Pictures() {
		p.Pictures = map[int][]byte{}
	}
	store, art := pokemon.Store{Dir: b.Paths.State}, b.art()
	ms := mascots.Store{ConfigDir: b.Paths.Config, StateDir: b.Paths.State}
	registry := b.MascotPacks()
	theme := ms.ActiveTheme(b.Getenv("IROOST_MASCOT_THEME"))
	p.Mascots, p.Stats = map[string]mascots.Seat{}, map[string]mascots.Stats{}
	var seen []pokemon.Seen
	var missing []int
	for _, r := range rows {
		for _, s := range r.Sessions {
			key := r.Profile + "/" + s.Name
			if seat, ok := ms.Seat(registry, theme, r.Profile, s.Name); ok {
				p.Mascots[key] = seat
				p.Stats[key] = ms.StatsOf(r.Profile, s.Name)
				continue
			}
			p.Stats[key] = ms.StatsOf(r.Profile, s.Name)
			n := store.Number(r.Profile, s.Name)
			p.Of[key] = n
			seen = append(seen, pokemon.Seen{Key: key, State: s.State, Idle: s.IdleSecs, Dex: n, Done: finished(s, unread[key])})
			switch {
			case !art.Cut(n):
				missing = append(missing, n)
			case p.Mode == "sprite":
				b.sprite(&p, art, n)
			}
		}
	}
	if fresh {
		b.publish(p.Mode, seen, missing)
	}
	return p
}

// finished: the session ended a turn nobody has looked at yet.
func finished(s collect.Session, unread alert.Kind) bool {
	return s.State != collect.Work && unread == alert.Done
}

// publish is what a refresh adds: the browser strip's file when a browser is connected, and the missing art a
// card or the strip would show, cut in the background, a few at a time.
func (b *Bridge) publish(mode string, seen []pokemon.Seen, missing []int) {
	web := b.web()
	if web {
		_ = pokemon.WriteSnapshot(b.state("web-sessions.json"), b.Now(), seen)
	}
	if mode == "sprite" || web {
		for _, n := range missing[:min(len(missing), maxCuts)] {
			b.cut(n)
		}
	}
}

// sprite adds Pokémon n's art: the half blocks, and the pictures when the terminal draws them.
func (b *Bridge) sprite(p *panel.Pets, art pokemon.Art, n int) {
	var s panel.Sprite
	s.Awake, _ = art.Blocks(n, false)
	s.Asleep, _ = art.Blocks(n, true)
	p.Blocks[n] = s
	if p.Pictures == nil {
		return
	}
	for _, sleeping := range []bool{false, true} { // it is cut: both are there, the sleeping one maybe the awake one
		id, png := art.Picture(n, sleeping)
		p.Pictures[id] = png
	}
}

// cut has `iroost _art` cut Pokémon n's art, in its own session: it outlives a panel that closes, and takes its
// own lock, so asking twice cuts once.
func (b *Bridge) cut(n int) {
	c := b.verb("_art", strconv.Itoa(n))
	detach(c)
	go func() { _ = c.Run() }()
}

func (b *Bridge) MascotPacks() *mascots.Registry {
	b.packOnce.Do(func() {
		b.packs, _ = mascots.LoadRegistry(filepath.Join(b.Paths.Config, "mascots"))
		if b.packs == nil {
			b.packs = mascots.Default()
		}
	})
	return b.packs
}

// Count counts the tasks that ended, once each: see mascots.Store.CountTask.
func (b *Bridge) Count(events []mascots.Event) []mascots.Event {
	return mascots.Store{StateDir: b.Paths.State}.CountTasks(events)
}

// Watch compares the pull requests with the last ones seen. A merge is confirmed with gh, once, when a pull request
// leaves the open list.
func (b *Bridge) Watch(l *prs.List, rows []collect.Rows) []mascots.Event {
	if l == nil {
		return nil
	}
	open := make([]mascots.PR, len(l.PRs))
	for i, p := range l.PRs {
		open[i] = mascots.PR{URL: p.URL, Repo: p.RepoName(), Branch: p.Branch, Checks: p.Checks}
	}
	return mascots.Store{StateDir: b.Paths.State}.WatchPRs(open, mascots.Refs(rows), func(url string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return b.PRState(ctx, url)
	})
}

// Pet counts a pet on a session's mascot.
func (b *Bridge) Pet(profile, session string) mascots.Stats {
	return mascots.Store{StateDir: b.Paths.State}.RecordPet(profile, session)
}

func (b *Bridge) SetMascot(profile, session, theme string, id int) {
	mascots.Store{StateDir: b.Paths.State}.Set(profile, session, theme, id)
}

// SetPokemon gives a session the Pokémon chosen for it.
func (b *Bridge) SetPokemon(profile, session string, n int) {
	if pokemon.Name(n) == "" {
		return
	}
	b.SetMascot(profile, session, "pokemon", n)
	pokemon.Store{Dir: b.Paths.State}.Set(profile, session, n)
	if !b.art().Cut(n) {
		b.cut(n)
	}
}

// Sprites are the half-block sprites cut so far, by number.
func (b *Bridge) Sprites() map[int][]string {
	art, all := b.art(), map[int][]string{}
	dirs, _ := filepath.Glob(filepath.Join(art.Dir, "[0-9][0-9][0-9][0-9]"))
	for _, d := range dirs {
		n, _ := strconv.Atoi(filepath.Base(d))
		if lines, ok := art.Blocks(n, false); ok {
			all[n] = lines
		}
	}
	return all
}

// Music is what Spotify plays, with its cover; nil when nothing plays or there is no Spotify here.
func (b *Bridge) Music(ctx context.Context) *render.Music {
	if b.Player.Run == nil {
		return nil
	}
	t, ok := b.Player.Now(ctx)
	if !ok {
		return nil
	}
	return &render.Music{Playing: t.Playing, Name: t.Name, Artist: t.Artist, Album: t.Album, Pos: t.Pos, Dur: t.Dur,
		Volume: t.Volume, Cover: b.Player.Cover(ctx, t.Art)}
}

// Play presses a button of Spotify.
func (b *Bridge) Play(ctx context.Context, action string, secs int) {
	if b.Player.Run != nil {
		b.Player.Do(ctx, action, secs)
	}
}
