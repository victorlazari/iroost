package mascots

import (
	"strconv"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/pokemon"
)

// Every picture a panel can show has its own Kitty image id, above the 255 a single colour channel holds and clear
// of Pokémon's: two pictures sharing an id would show one in the other's place.
func TestEveryPictureHasItsOwnImageIDAbove255(t *testing.T) {
	reg := Default()
	seen := map[int]string{}
	for themeIdx, id := range reg.IDs() {
		for _, c := range reg.Pack(id).Characters {
			for _, o := range AllLooks() {
				got := ImageID(themeIdx, c.ID, o.Slot())
				if got <= 0xFFFF || got > 0xFFFFFF {
					t.Fatalf("%s/%d id %#x is outside the 24 bits a placeholder colours carry, or in Pokémon's range", id, c.ID, got)
				}
				who := id + "/" + c.Name
				if other, dup := seen[got]; dup {
					t.Fatalf("%s %+v and %s share id %#x", who, o, other, got)
				}
				seen[got] = who
			}
		}
	}
	if len(seen) < 350*32 {
		t.Fatalf("only %d pictures counted", len(seen))
	}
}

func TestAnImageIDAbove255IsCarriedWholeByTheCellsAndTheTransmit(t *testing.T) {
	id := ImageID(6, 50, RenderOpts{State: StateWait, WaitLevel: 3, Frame: 1, Milestone: MilestoneCrown}.Slot())
	if id <= 255 {
		t.Fatal(id)
	}
	cells := pokemon.Placeholder(id)[0]
	want := "\x1b[38;2;" + strconv.Itoa(id>>16&0xFF) + ";" + strconv.Itoa(id>>8&0xFF) + ";" + strconv.Itoa(id&0xFF) + "m"
	if !strings.HasPrefix(cells, want) {
		t.Fatalf("the cells' colour is the id's three bytes: want %q in %q", want, cells)
	}
	if send := pokemon.Transmit(id, []byte("x")); !strings.Contains(send, ",i="+strconv.Itoa(id)+",") {
		t.Fatalf("%q", send)
	}
}

func TestLooksThatDrawDifferentlyHaveDifferentSlots(t *testing.T) {
	slots := map[int]RenderOpts{}
	for _, o := range AllLooks() {
		if other, dup := slots[o.Slot()]; dup {
			t.Fatalf("%+v and %+v share slot %d", o, other, o.Slot())
		}
		slots[o.Slot()] = o
	}
	// Wait level and frame only matter where they draw something.
	a := RenderOpts{State: StateWork, WaitLevel: 3}
	b := RenderOpts{State: StateWork, WaitLevel: 1}
	if a.Slot() != b.Slot() {
		t.Fatal("a working mascot has no wait level: same picture, same slot")
	}
}
