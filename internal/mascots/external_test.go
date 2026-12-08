package mascots

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writePack(t *testing.T, dir, name, json string) {
	t.Helper()
	d := filepath.Join(dir, name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "pack.json"), []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
}

const blob = `{"id":"blobs","title":"Blobs","reaction_name":"jiggles","reaction_verb":"jiggles",
 "templates":{"body":["","","....pppppp","....pppppp","....ppeepp","....pppppp"]},
 "characters":[{"id":1,"name":"Plain Blob","species":"Blob","body":"body","palette":{"p":"#336699","e":"#ffffff"}},
  {"id":2,"name":"Drawn Blob","species":"Blob","palette":{"p":"#aa3355"},
   "frames":{"work":[["pppp","pppp"],["....pppp","....pppp"]]}}]}`

func TestAPackInTheConfigFolderJoinsTheBuiltInOnesAndDrawsInEveryState(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "blobs", blob)
	writePack(t, dir, "broken", `{"id":"broken"}`)    // no characters: left out
	writePack(t, dir, "garbage", `this is not json`) // left out
	if err := os.MkdirAll(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	reg, err := LoadRegistry(dir)
	if err != nil {
		t.Fatal(err)
	}
	if ids := reg.IDs(); !slices.Equal(ids, append(slices.Clone(BuiltinOrder), "blobs")) {
		t.Fatalf("the seven, then the person's own: %v", ids)
	}
	p := reg.Pack("blobs")
	plain, _ := p.CharacterByID(1)
	drawn, _ := p.CharacterByID(2)
	for _, o := range Tour() {
		if Render(p, plain, o) == (Grid{}) || Render(p, drawn, o) == (Grid{}) {
			t.Fatalf("a blank picture for %+v", o)
		}
	}
	if Render(p, drawn, RenderOpts{State: StateWork}) == Render(p, drawn, RenderOpts{State: StateWork, Frame: 1}) {
		t.Fatal("its own two frames are its two frames")
	}
	if Render(p, plain, RenderOpts{State: StateReact}) == Render(p, plain, RenderOpts{State: StatePerk}) {
		t.Fatal("a pack of its own reacts too (the default star)")
	}
	if ImageID(slices.Index(reg.IDs(), "blobs"), 2, RenderOpts{State: StateWork}.Slot()) <= 0xFFFF {
		t.Fatal("its pictures have ids of their own")
	}
}

func TestAPackWithABuiltInIDReplacesItWithoutMovingIt(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "my-cats", `{"id":"cats","title":"My Cats","templates":{"body":["pp"]},
	  "characters":[{"id":1,"name":"Mine","body":"body","palette":{"p":"#112233"}}]}`)
	reg, _ := LoadRegistry(dir)
	if reg.Pack("cats").Title != "My Cats" || len(reg.Pack("cats").Characters) != 1 {
		t.Fatal("the person's pack wins")
	}
	if i := slices.Index(reg.IDs(), "cats"); i != 1 || len(reg.IDs()) != 7 {
		t.Fatalf("it keeps its place, so its pictures keep their ids: %v", reg.IDs())
	}
}
