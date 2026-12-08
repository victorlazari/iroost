package legacy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPetsHandsThePanelEachSessionsMascotAndItsCounts(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"IROOST_MASCOT_THEME": "cats", "IROOST_POKEMON": "text"})
	p := f.Pets(petRows(), nil, false)
	if len(p.Mascots) != 2 || p.Mascots["fx/api"].Pack.ID != "cats" || p.Mascots["fx/web"].Pack.ID != "cats" {
		t.Fatalf("%+v", p.Mascots)
	}
	if len(p.Of) != 0 {
		t.Fatalf("they have no Pokémon: %v", p.Of)
	}
	if p.Mascots["fx/api"].ID == p.Mascots["fx/web"].ID {
		t.Fatal("two sessions, two characters")
	}
	if st := f.Pet("fx", "api"); st.Pets != 1 {
		t.Fatalf("%+v", st)
	}
	f.Pet("fx", "api")
	if st := f.Pets(petRows(), nil, false).Stats["fx/api"]; st.Pets != 2 || st.Tasks != 0 {
		t.Fatalf("the counts come with the sessions, and are kept: %+v", st)
	}
}

func TestAChosenMascotAndAPokemonChoiceAreKept(t *testing.T) {
	f := newFixture(t)
	f.env(map[string]string{"IROOST_MASCOT_THEME": "cats", "IROOST_POKEMON": "text"})
	f.SetMascot("fx", "api", "ocean", 9)
	p := f.Pets(petRows(), nil, false)
	if seat := p.Mascots["fx/api"]; seat.Pack.ID != "ocean" || seat.ID != 9 {
		t.Fatalf("%+v", seat.Choice)
	}
	f.SetPokemon("fx", "api", 25)
	p = f.Pets(petRows(), nil, false)
	if _, ok := p.Mascots["fx/api"]; ok || p.Of["fx/api"] != 25 {
		t.Fatalf("back to Pokémon: %v %v", p.Mascots, p.Of)
	}
}

func TestAPackOfThePersonsOwnIsLoadedFromTheConfigFolder(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.Paths.Config, "mascots", "mine")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	pack := `{"id":"mine","title":"Mine","reaction_name":"waves","reaction_verb":"waves",
	  "templates":{"body":["....................","....pppp","....pppp","....pppp","....pppp"]},
	  "characters":[{"id":1,"name":"Only One","species":"Blob","body":"body","palette":{"p":"#336699"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "pack.json"), []byte(pack), 0o644); err != nil {
		t.Fatal(err)
	}
	f.env(map[string]string{"IROOST_MASCOT_THEME": "mine", "IROOST_POKEMON": "text"})
	p := f.Pets(petRows(), nil, false)
	seat, ok := p.Mascots["fx/api"]
	if !ok || seat.Pack.ID != "mine" || seat.Char.Name != "Only One" {
		t.Fatalf("%+v", p.Mascots)
	}
	if seat.Theme < 7 {
		t.Fatalf("a pack of the person's own comes after the seven built in: theme %d", seat.Theme)
	}
	if _, ok := p.Mascots["fx/web"]; !ok {
		t.Fatal("one character is enough: the second session shares it when none is left")
	}
}
