package mascots

import (
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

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

func TestFullBlocksKeepEveryPixelAsItsOwnCell(t *testing.T) {
	var g Grid
	g[0][0] = color.NRGBA{R: 255, A: 255}
	g[0][1] = color.NRGBA{B: 255, A: 255}
	g[1][0] = color.NRGBA{G: 255, A: 255}
	lines := BlocksFull(g)
	if len(lines) != GridH/2 {
		t.Fatalf("%d lines, want %d", len(lines), GridH/2)
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w != GridW {
			t.Fatalf("a line is %d cells wide, want %d: one cell per pixel column", w, GridW)
		}
	}
	first := lines[0]
	if !strings.Contains(first, "38;2;255;0;0;48;2;0;255;0m▀") || !strings.Contains(first, "38;2;0;0;255m▀") {
		t.Fatalf("two neighbours must stay two colours, not their average: %q", first)
	}
}
