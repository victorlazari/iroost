package panel

import (
	"context"
	"sync"

	"github.com/victorlazari/iroost/internal/collect"
	"github.com/victorlazari/iroost/internal/render"
)

// ListOptions say what `iroost list` and `iroost prs` print.
type ListOptions struct {
	Width int
	PRs   bool // list the pull requests
	Fresh bool // ask GitHub now, not only when the list is due
}

// List asks every profile's machine once, in parallel, and lays out what the panel would list: every session and
// every pull request, whatever the panel's caps, with text tags for the Pokémon. A machine that does not answer
// keeps its last rows, stale.
func List(ctx context.Context, w World, o ListOptions) render.List {
	l := w.Load()
	board := collect.NewBoard()
	raws, errs := make([]string, len(l.Names)), make([]error, len(l.Names))
	var wg sync.WaitGroup
	for i, name := range l.Names {
		if raw, down, ok := w.Seed(name); ok {
			board.Seed(name, l.Profiles[name].Type, collect.ParseSessions(raw), down, w.Now())
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			raws[i], errs[i] = w.Scan(ctx, l.Profiles[name])
		}()
	}
	wg.Wait()
	for i, name := range l.Names {
		w.Keep(name, raws[i], errs[i] != nil)
		if errs[i] != nil {
			board.Failed(name, l.Profiles[name].Type, w.Now())
		} else {
			board.Landed(name, l.Profiles[name].Type, collect.ParseSessions(raws[i]))
		}
	}
	rows := board.Rows(l.Names)
	d := render.Data{Width: o.Width, Rows: rows, NoProfiles: len(l.Names) == 0, Layout: l.Layout, Unread: w.Unread(rows),
		Now: w.Now(), Web: l.Web}
	d.Layout.SessMax, d.Layout.PRMax = 0, 1<<30
	if o.PRs {
		d.PRs = w.PullRequests(ctx, o.Fresh)
	}
	m := Model{world: w, unread: d.Unread, pets: w.Pets(rows, d.Unread, false)}
	if d.Pets = m.petsData(rows); d.Pets.Mode == render.PetsSprite {
		d.Pets.Mode = render.PetsText
	}
	return render.Build(d)
}
