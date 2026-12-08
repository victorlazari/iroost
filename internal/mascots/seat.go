package mascots

import "slices"

// Seat is a session's mascot with everything needed to draw it: the saved or assigned choice, its pack and
// character, and the pack's place in the registry (the theme part of its image ids).
type Seat struct {
	Choice
	Pack  *Pack
	Char  Character
	Theme int
}

// Seat finds a session's mascot, assigning one of the active theme on first sight. A Pokémon (the saved choice, or
// the active theme) is no seat: internal/pokemon draws it.
func (s Store) Seat(reg *Registry, theme, profile, session string) (Seat, bool) {
	choice := s.Assign(reg, theme, profile, session)
	pack := reg.Pack(choice.Theme)
	if pack == nil {
		return Seat{}, false
	}
	char, ok := pack.CharacterByID(choice.ID)
	if !ok {
		return Seat{}, false
	}
	return Seat{Choice: choice, Pack: pack, Char: char, Theme: slices.Index(reg.IDs(), pack.ID)}, true
}
