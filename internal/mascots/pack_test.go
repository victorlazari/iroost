package mascots

import "testing"

func TestBuiltinCharacters(t *testing.T) {
	registry, err := LoadRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range BuiltinOrder {
		pack := registry.Pack(id)
		if len(pack.Characters) != 50 {
			t.Fatalf("%s contains %d characters", id, len(pack.Characters))
		}
		seen := map[Grid]string{}
		for _, c := range pack.Characters {
			grid := Render(pack, c, RenderOpts{State: StateWork})
			if grid == (Grid{}) {
				t.Fatalf("%s/%s is blank", id, c.Name)
			}
			if other, ok := seen[grid]; ok {
				t.Fatalf("%s/%s shares its sprite with %s", id, c.Name, other)
			}
			seen[grid] = c.Name
			if Render(pack, c, RenderOpts{State: StateWork, Frame: 1}) == grid {
				t.Fatalf("%s/%s has identical work frames", id, c.Name)
			}
		}
	}
}
