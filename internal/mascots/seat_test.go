package mascots

import (
	"slices"
	"testing"
)

func TestASessionGetsAMascotOfTheActiveThemeAndKeepsIt(t *testing.T) {
	s := Store{ConfigDir: t.TempDir(), StateDir: t.TempDir()}
	reg := Default()
	seat, ok := s.Seat(reg, "ocean", "fx", "api")
	if !ok || seat.Pack.ID != "ocean" || seat.Char.ID != seat.ID || seat.Theme != slices.Index(reg.IDs(), "ocean") {
		t.Fatalf("%+v %v", seat, ok)
	}
	again, _ := s.Seat(reg, "cats", "fx", "api")
	if again.Pack.ID != "ocean" || again.ID != seat.ID {
		t.Fatalf("it was given an ocean mascot: the theme changing later does not take it away: %+v", again)
	}
}

func TestAPokemonChoiceIsNoSeat(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	s.Set("fx", "api", "pokemon", 25)
	if _, ok := s.Seat(Default(), "birds", "fx", "api"); ok {
		t.Fatal("the session's saved choice is a Pokémon: internal/pokemon draws it")
	}
	if _, ok := s.Seat(Default(), "pokemon", "fx", "web"); ok {
		t.Fatal("and with the Pokémon theme nothing is assigned here")
	}
}

func TestAChoiceOfAPackThatIsGoneFallsBackToTheActiveTheme(t *testing.T) {
	s := Store{StateDir: t.TempDir()}
	s.Set("fx", "api", "my-own-pack", 3)
	seat, ok := s.Seat(Default(), "plants", "fx", "api")
	if !ok || seat.Pack.ID != "plants" {
		t.Fatalf("%+v %v", seat, ok)
	}
}
