package art

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/pokemon"
	"github.com/victorlazari/iroost/internal/profile"
)

var (
	red   = color.NRGBA{255, 0, 0, 255}
	green = color.NRGBA{0, 255, 0, 255}
	blue  = color.NRGBA{0, 0, 255, 255}
	white = color.NRGBA{255, 255, 255, 255}
	none  = color.NRGBA{}
)

func encode(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func fill(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

// walkSheet is 8 rows of 2 frames, 4x4 each. In row r, frame f holds one 2x1 mark at (1, 1+f) whose red is 10r+f+1:
// a frame says which row and frame it is, and its visible box moves down a pixel in the second frame.
func walkSheet(rows int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 4*rows))
	for r := range rows {
		for f := range 2 {
			fill(img, image.Rect(f*4+1, r*4+1+f, f*4+3, r*4+2+f), color.NRGBA{uint8(10*r + f + 1), 100, 200, 255})
		}
	}
	return img
}

// idleSheet is 8 rows of 1 frame, 12x8. Row 0's frame holds a sprite exactly 10x6 at (1,1): a red line, a blue
// line, a green line, two clear lines and a white line, with one clear cell and one faint (alpha 127) pixel.
func idleSheet() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 12, 64))
	for r := range 8 {
		fill(img, image.Rect(1, r*8+1, 11, r*8+2), red)
		fill(img, image.Rect(1, r*8+2, 11, r*8+3), blue)
		fill(img, image.Rect(1, r*8+3, 11, r*8+4), green)
		fill(img, image.Rect(1, r*8+6, 11, r*8+7), white)
	}
	fill(img, image.Rect(5, 1, 6, 3), none)         // cell 4: clear, top and bottom
	img.SetNRGBA(6, 1, color.NRGBA{255, 0, 0, 127}) // cell 5: its top is too faint to show
	return img
}

const sheetXML = `<?xml version="1.0" ?>
<AnimData>
	<ShadowSize>1</ShadowSize>
	<Anims>
		<Anim>
			<Name>Walk</Name>
			<Index>0</Index>
			<FrameWidth>4</FrameWidth>
			<FrameHeight>4</FrameHeight>
			<Durations>
				<Duration>6</Duration>
				<Duration>40</Duration>
			</Durations>
		</Anim>
		<Anim>
			<Name>Sleep</Name>
			<CopyOf>Nap</CopyOf>
		</Anim>
		<Anim>
			<Name>Nap</Name>
			<FrameWidth>4</FrameWidth>
			<FrameHeight>4</FrameHeight>
			<Durations><Duration>30</Duration><Duration>30</Duration></Durations>
		</Anim>
		<Anim>
			<Name>Idle</Name>
			<FrameWidth>12</FrameWidth>
			<FrameHeight>8</FrameHeight>
			<Durations><Duration>60</Duration></Durations>
		</Anim>
	</Anims>
</AnimData>`

// site is SpriteCollab for a test: the files of one Pokémon, and what was asked of it.
type site struct {
	files map[string][]byte
	asked []string
}

func (s *site) get(_ context.Context, url string) ([]byte, error) {
	s.asked = append(s.asked, url)
	if b, ok := s.files[url]; ok {
		return b, nil
	}
	return nil, errors.New("404 " + url)
}

func pikachu(t *testing.T) *site {
	base := Base + "/0025/"
	return &site{files: map[string][]byte{
		base + "AnimData.xml":  []byte(sheetXML),
		base + "Walk-Anim.png": encode(t, walkSheet(8)),
		base + "Idle-Anim.png": encode(t, idleSheet()),
		base + "Nap-Anim.png":  encode(t, walkSheet(1)),
	}}
}

func cutPikachu(t *testing.T) (dir string, s *site) {
	t.Helper()
	dir, s = t.TempDir(), pikachu(t)
	if err := Cut(context.Background(), dir, 25, s.get); err != nil {
		t.Fatal(err)
	}
	return dir, s
}

func decodeGIF(t *testing.T, path string) *gif.GIF {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestTheWalkIsALoopingGifOfItsRowAtTwiceTheSize(t *testing.T) {
	dir, _ := cutPikachu(t)
	for name, row := range map[string]int{"walkR": 2, "walkL": 6} {
		g := decodeGIF(t, filepath.Join(dir, "0025", name+".gif"))
		if len(g.Image) != 2 || g.Config.Width != 8 || g.Config.Height != 8 || g.LoopCount != 0 {
			t.Fatalf("%s: %d frames, %dx%d, loop %d", name, len(g.Image), g.Config.Width, g.Config.Height, g.LoopCount)
		}
		// 6 and 40 sixtieths of a second, in hundredths.
		if g.Delay[0] != 10 || g.Delay[1] != 66 {
			t.Errorf("%s: delays %v, want [10 66]", name, g.Delay)
		}
		for f, frame := range g.Image {
			if g.Disposal[f] != gif.DisposalBackground || frame.Bounds() != image.Rect(0, 0, 8, 8) {
				t.Errorf("%s frame %d: disposal %d, bounds %v", name, f, g.Disposal[f], frame.Bounds())
			}
			// The 2x1 mark at (1, 1+f) is 4x2 at (2, 2+2f); around it, nothing.
			want := color.NRGBA{uint8(10*row + f + 1), 100, 200, 255}
			for _, p := range []image.Point{{2, 2 + 2*f}, {5, 3 + 2*f}} {
				if got := color.NRGBAModel.Convert(frame.At(p.X, p.Y)); got != want {
					t.Errorf("%s frame %d at %v: %v, want %v", name, f, p, got, want)
				}
			}
			for _, p := range []image.Point{{1, 2 + 2*f}, {6, 2 + 2*f}, {2, 1 + 2*f}, {2, 4 + 2*f}, {0, 0}, {7, 7}} {
				if _, _, _, a := frame.At(p.X, p.Y).RGBA(); a != 0 {
					t.Errorf("%s frame %d at %v is not clear", name, f, p)
				}
			}
		}
	}
}

func TestIdleAndSleepComeFromTheirOwnSheetsAndRows(t *testing.T) {
	dir, s := cutPikachu(t)
	idle := decodeGIF(t, filepath.Join(dir, "0025", "idleR.gif"))
	if len(idle.Image) != 1 || idle.Config.Width != 24 || idle.Config.Height != 16 || idle.Delay[0] != 100 {
		t.Fatalf("idleR: %d frames, %dx%d, delay %v", len(idle.Image), idle.Config.Width, idle.Config.Height, idle.Delay)
	}
	if got := color.NRGBAModel.Convert(idle.Image[0].At(2, 2)); got != red {
		t.Errorf("idleR's sprite starts at (2,2): %v", got)
	}
	// Sleep is a copy of Nap, whose sheet has one row: row 0.
	sleep := decodeGIF(t, filepath.Join(dir, "0025", "sleep.gif"))
	if len(sleep.Image) != 2 || sleep.Delay[0] != 50 || color.NRGBAModel.Convert(sleep.Image[1].At(2, 4)) != (color.NRGBA{2, 100, 200, 255}) {
		t.Fatalf("sleep: %d frames, delays %v", len(sleep.Image), sleep.Delay)
	}
	want := []string{"AnimData.xml", "Walk-Anim.png", "Idle-Anim.png", "Nap-Anim.png"}
	if len(s.asked) != len(want) {
		t.Fatalf("asked %v", s.asked)
	}
	for i, w := range want {
		if s.asked[i] != Base+"/0025/"+w {
			t.Errorf("download %d: %s, want %s", i, s.asked[i], w)
		}
	}
}

func TestASheetWithFewerRowsUsesItsLast(t *testing.T) {
	dir, s := t.TempDir(), pikachu(t)
	s.files[Base+"/0025/Walk-Anim.png"] = encode(t, walkSheet(4)) // rows 0 to 3: walkL's row 6 is not there
	if err := Cut(context.Background(), dir, 25, s.get); err != nil {
		t.Fatal(err)
	}
	g := decodeGIF(t, filepath.Join(dir, "0025", "walkL.gif"))
	if got := color.NRGBAModel.Convert(g.Image[0].At(2, 2)); got != (color.NRGBA{31, 100, 200, 255}) {
		t.Fatalf("walkL from row 3: %v", got)
	}
}

func TestMetaSaysEachAnimationsSizeAndVisibleBox(t *testing.T) {
	dir, _ := cutPikachu(t)
	b, err := os.ReadFile(filepath.Join(dir, "0025", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The walk's mark is 4x2 at (2,2), then at (2,4): together 4x4 at (2,2). The idle sprite is 20x12 at (2,2).
	want := `{"walkR":{"w":8,"h":8,"x":2,"y":2,"bw":4,"bh":4},"walkL":{"w":8,"h":8,"x":2,"y":2,"bw":4,"bh":4},` +
		`"idleR":{"w":24,"h":16,"x":2,"y":2,"bw":20,"bh":12},"idleL":{"w":24,"h":16,"x":2,"y":2,"bw":20,"bh":12},` +
		`"sleep":{"w":8,"h":8,"x":2,"y":2,"bw":4,"bh":4}}` + "\n"
	if string(b) != want {
		t.Fatalf("meta.json:\n%s\nwant:\n%s", b, want)
	}
	var m map[string]map[string]int
	if json.Unmarshal(b, &m) != nil || m["walkR"]["h"] != 8 {
		t.Fatal("the browser strip reads it as JSON")
	}
}

func cells(n int, cell string) string { return strings.Repeat(cell, n) }

func TestTheCardsHalfBlocksByteForByte(t *testing.T) {
	dir, _ := cutPikachu(t)
	both := "\x1b[38;2;255;0;0;48;2;0;0;255m▀"
	want := cells(4, both) + "\x1b[0m " + "\x1b[0m\x1b[38;2;0;0;255m▄" + cells(4, both) + "\x1b[0m\n" +
		cells(10, "\x1b[0m\x1b[38;2;0;255;0m▀") + "\x1b[0m\n" +
		cells(10, "\x1b[0m\x1b[38;2;255;255;255m▄") + "\x1b[0m\n"
	b, _ := os.ReadFile(filepath.Join(dir, "0025", "term.ans"))
	if string(b) != want {
		t.Fatalf("term.ans:\n%q\nwant:\n%q", b, want)
	}
	// The panel reads three lines of it.
	if lines, ok := (pokemon.Art{Dir: dir}).Blocks(25, false); !ok || len(lines) != 3 {
		t.Fatalf("the panel reads %d lines", len(lines))
	}
	// Asleep: the nap's first frame, a 2x1 mark, grows five times to 10x5: the last half line stays clear.
	sleep, _ := os.ReadFile(filepath.Join(dir, "0025", "term-sleep.ans"))
	full := cells(10, "\x1b[38;2;1;100;200;48;2;1;100;200m▀") + "\x1b[0m\n"
	wantSleep := full + full + cells(10, "\x1b[0m\x1b[38;2;1;100;200m▀") + "\x1b[0m\n"
	if string(sleep) != wantSleep {
		t.Fatalf("term-sleep.ans:\n%q\nwant:\n%q", sleep, wantSleep)
	}
}

func decodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestThePictureStandsAtTheBottomScaledByAWholeNumber(t *testing.T) {
	dir, _ := cutPikachu(t)
	img := decodePNG(t, filepath.Join(dir, "0025", "term.png"))
	if img.Bounds() != image.Rect(0, 0, 240, 144) {
		t.Fatalf("bounds %v", img.Bounds())
	}
	// 10x6 fits 22 times in 220x132: at (10, 12), down to the last row.
	at := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) }
	for _, c := range []struct {
		x, y int
		want color.NRGBA
	}{{10, 12, red}, {229, 12, red}, {9, 12, none}, {230, 12, none}, {10, 11, none}, {10, 33, red}, {10, 34, blue},
		{10, 143, white}, {229, 143, white}, {10, 100, none}, {4*22 + 10, 12, none}, {5*22 + 10, 12, color.NRGBA{255, 0, 0, 127}}} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("(%d,%d): %v, want %v", c.x, c.y, got, c.want)
		}
	}
	// Asleep: 2x1 fits 110 times across (220/2), less than 132 down.
	sleep := decodePNG(t, filepath.Join(dir, "0025", "term-sleep.png"))
	s := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(sleep.At(x, y)).(color.NRGBA) }
	mark := color.NRGBA{1, 100, 200, 255}
	if s(10, 34) != mark || s(229, 143) != mark || s(10, 33) != none || s(9, 143) != none {
		t.Errorf("the sleeping picture is not 220x110 at the bottom")
	}
	if id, b := (pokemon.Art{Dir: dir}).Picture(25, true); id != 225 || len(b) == 0 {
		t.Errorf("the panel reads the sleeping picture as id %d", id)
	}
}

func TestFitKeepsTheShapeInsideTenBySix(t *testing.T) {
	big := image.NewNRGBA(image.Rect(0, 0, 20, 12))
	fill(big, big.Bounds(), green)
	fill(big, image.Rect(0, 0, 2, 2), red)
	small := fit(big)
	if small.Bounds() != image.Rect(0, 0, 10, 6) || small.NRGBAAt(0, 0) != red || small.NRGBAAt(1, 0) != green || small.NRGBAAt(9, 5) != green {
		t.Fatalf("20x12 halves to 10x6, each cell the average of its pixels: %v %v", small.Bounds(), small.NRGBAAt(0, 0))
	}
	tall := image.NewNRGBA(image.Rect(0, 0, 5, 12))
	fill(tall, tall.Bounds(), blue)
	got := fit(tall) // 2.5 columns round to 3, centered: columns 3 to 5
	for x, want := range []color.NRGBA{none, none, none, blue, blue, blue, none, none, none, none} {
		if got.NRGBAAt(x, 3) != want {
			t.Errorf("column %d: %v, want %v", x, got.NRGBAAt(x, 3), want)
		}
	}
	half := image.NewNRGBA(image.Rect(0, 0, 20, 12)) // a cell half clear averages its color, not black
	fill(half, half.Bounds(), white)
	fill(half, image.Rect(0, 0, 1, 2), none)
	if c := fit(half).NRGBAAt(0, 0); c != (color.NRGBA{255, 255, 255, 128}) {
		t.Errorf("half a cell: %v", c)
	}
	dot := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	fill(dot, dot.Bounds(), red)
	if got := fit(dot); got.NRGBAAt(2, 0) != red || got.NRGBAAt(7, 5) != red || got.NRGBAAt(1, 0) != none || got.NRGBAAt(8, 0) != none {
		t.Errorf("one pixel grows to 6x6 in the middle")
	}
}

func TestWithoutASleepAnimationItSleepsAsItIdles(t *testing.T) {
	dir, s := t.TempDir(), pikachu(t)
	s.files[Base+"/0025/AnimData.xml"] = []byte(strings.Replace(sheetXML, "<Name>Sleep</Name>", "<Name>Snore</Name>", 1))
	if err := Cut(context.Background(), dir, 25, s.get); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, "0025", name)); return string(b) }
	if read("term-sleep.ans") != read("term.ans") || read("term-sleep.png") != read("term.png") || read("term.png") == "" {
		t.Fatal("asleep it shows the idle art")
	}
	if g := decodeGIF(t, filepath.Join(dir, "0025", "sleep.gif")); g.Config.Width != 24 || color.NRGBAModel.Convert(g.Image[0].At(2, 2)) != red {
		t.Fatal("sleep.gif is the idle sheet's row 0")
	}
	if !strings.Contains(read("meta.json"), `"sleep":{"w":24,"h":16,`) {
		t.Fatalf("meta: %s", read("meta.json"))
	}
}

func entries(t *testing.T, dir string) string {
	t.Helper()
	es, _ := os.ReadDir(dir)
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

func TestOnlyTheArtIsLeftAndASecondCutAsksNothing(t *testing.T) {
	dir, s := cutPikachu(t)
	if got := entries(t, dir); got != "0025" {
		t.Fatalf("the art folder holds %q", got)
	}
	want := "idleL.gif idleR.gif meta.json sleep.gif term-sleep.ans term-sleep.png term.ans term.png walkL.gif walkR.gif"
	if got := entries(t, filepath.Join(dir, "0025")); got != want {
		t.Fatalf("0025 holds %q", got)
	}
	n := len(s.asked)
	if err := Cut(context.Background(), dir, 25, s.get); err != nil || len(s.asked) != n {
		t.Fatalf("already cut: err %v, %d more downloads", err, len(s.asked)-n)
	}
}

func TestOnlyTheFirst151(t *testing.T) {
	s := pikachu(t)
	for _, n := range []int{0, 152, -1} {
		if err := Cut(context.Background(), t.TempDir(), n, s.get); err == nil {
			t.Errorf("%d was cut", n)
		}
	}
	if len(s.asked) != 0 {
		t.Errorf("asked %v", s.asked)
	}
}

func TestAFailureLeavesNothingHalfDoneAndWaitsAMinute(t *testing.T) {
	for name, breakIt := range map[string]func(s *site){
		"no such sprite": func(s *site) { delete(s.files, Base+"/0025/AnimData.xml") },
		"no walk sheet":  func(s *site) { delete(s.files, Base+"/0025/Walk-Anim.png") },
		"no sleep sheet": func(s *site) { delete(s.files, Base+"/0025/Nap-Anim.png") },
		"not a picture":  func(s *site) { s.files[Base+"/0025/Idle-Anim.png"] = []byte("<html>") },
		"not xml":        func(s *site) { s.files[Base+"/0025/AnimData.xml"] = []byte("<html") },
		"no idle": func(s *site) {
			s.files[Base+"/0025/AnimData.xml"] = []byte(strings.Replace(sheetXML, "<Name>Idle</Name>", "<Name>Pose</Name>", 1))
		},
		"no durations": func(s *site) {
			s.files[Base+"/0025/AnimData.xml"] = []byte(strings.Replace(sheetXML, "<Duration>60</Duration>", "", 1))
		},
		"a size of zero": func(s *site) {
			s.files[Base+"/0025/AnimData.xml"] = []byte(strings.Replace(sheetXML, "<FrameWidth>12</FrameWidth>", "<FrameWidth>0</FrameWidth>", 1))
		},
		"a sheet too short": func(s *site) {
			s.files[Base+"/0025/Idle-Anim.png"] = encode(t, image.NewNRGBA(image.Rect(0, 0, 12, 7)))
		},
		"a walk sheet too short": func(s *site) { s.files[Base+"/0025/Walk-Anim.png"] = encode(t, image.NewNRGBA(image.Rect(0, 0, 8, 3))) },
		"an empty sprite": func(s *site) {
			s.files[Base+"/0025/Idle-Anim.png"] = encode(t, image.NewNRGBA(image.Rect(0, 0, 12, 64)))
		},
	} {
		dir, s := t.TempDir(), pikachu(t)
		breakIt(s)
		if err := Cut(context.Background(), dir, 25, s.get); err == nil {
			t.Errorf("%s: no error", name)
		}
		if got := entries(t, dir); got != "0025.fail" {
			t.Errorf("%s: left %q, want only the mark of a failure", name, got)
		}
		// Within a minute: no new try. After it: one.
		good := pikachu(t)
		if err := Cut(context.Background(), dir, 25, good.get); err == nil || len(good.asked) != 0 {
			t.Errorf("%s: tried again within a minute", name)
		}
		old := time.Now().Add(-61 * time.Second)
		os.Chtimes(filepath.Join(dir, "0025.fail"), old, old)
		if err := Cut(context.Background(), dir, 25, good.get); err != nil {
			t.Errorf("%s: a minute later: %v", name, err)
		}
	}
}

func TestACopyOfACopyIsFollowedThreeNamesDeep(t *testing.T) {
	chain := func(names ...string) string {
		var b strings.Builder
		for i := 0; i+1 < len(names); i++ {
			fmt.Fprintf(&b, "<Anim><Name>%s</Name><CopyOf>%s</CopyOf></Anim>", names[i], names[i+1])
		}
		return strings.Replace(sheetXML, "<Anim>\n\t\t\t<Name>Sleep</Name>\n\t\t\t<CopyOf>Nap</CopyOf>\n\t\t</Anim>", b.String(), 1)
	}
	s := pikachu(t)
	s.files[Base+"/0025/AnimData.xml"] = []byte(chain("Sleep", "Doze", "Nap"))
	if err := Cut(context.Background(), t.TempDir(), 25, s.get); err != nil {
		t.Fatalf("Sleep, Doze, Nap: %v", err)
	}
	// One name more is not followed: no sleep animation, so it sleeps as it idles, and Nap's sheet is never asked for.
	dir, s := t.TempDir(), pikachu(t)
	s.files[Base+"/0025/AnimData.xml"] = []byte(chain("Sleep", "Doze", "Rest", "Nap"))
	if err := Cut(context.Background(), dir, 25, s.get); err != nil {
		t.Fatal(err)
	}
	if g := decodeGIF(t, filepath.Join(dir, "0025", "sleep.gif")); g.Config.Width != 24 || len(s.asked) != 3 {
		t.Fatalf("sleep.gif is %d wide after %v", g.Config.Width, s.asked)
	}
}

func TestOneCutAtATimeAndAStaleLockIsBroken(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "0025.lock")
	os.Mkdir(lock, 0o755)
	s := pikachu(t)
	if err := Cut(context.Background(), dir, 25, s.get); err == nil || len(s.asked) != 0 {
		t.Fatal("cut while another cut holds the lock")
	}
	if _, err := os.Stat(filepath.Join(dir, "0025.fail")); err == nil {
		t.Fatal("a busy lock is not a failure of the art")
	}
	old := time.Now().Add(-181 * time.Second)
	os.Chtimes(lock, old, old)
	if err := Cut(context.Background(), dir, 25, s.get); err != nil {
		t.Fatalf("a lock three minutes old: %v", err)
	}
	if got := entries(t, dir); got != "0025" {
		t.Fatalf("left %q", got)
	}
}

func TestAHalfCutFolderIsCutAgain(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "0025"), 0o755)
	os.WriteFile(filepath.Join(dir, "0025", "meta.json"), []byte("{}"), 0o644) // no term.png
	os.WriteFile(filepath.Join(dir, "0025", "stray"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(dir, ".tmp-0025"), 0o755) // a cut that was killed
	s := pikachu(t)
	if err := Cut(context.Background(), dir, 25, s.get); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, filepath.Join(dir, "0025")); strings.Contains(got, "stray") || !strings.Contains(got, "term.png") {
		t.Fatalf("0025 holds %q", got)
	}
}

func TestManyColorsStillMakeAGif(t *testing.T) {
	sheet := image.NewNRGBA(image.Rect(0, 0, 12, 64))
	for y := range 64 {
		for x := range 12 {
			sheet.SetNRGBA(x, y, color.NRGBA{uint8(x * 21), uint8(y * 4), uint8(x*y + 1), 255})
		}
	}
	dir, s := t.TempDir(), pikachu(t)
	s.files[Base+"/0025/Idle-Anim.png"] = encode(t, sheet)
	if err := Cut(context.Background(), dir, 25, s.get); err != nil {
		t.Fatal(err)
	}
	g := decodeGIF(t, filepath.Join(dir, "0025", "idleR.gif"))
	r, gr, b, a := g.Image[0].At(22, 14).RGBA() // sheet (11, 15): 231, 60, 166
	if a != 0xffff || abs(int(r>>8)-231) > 8 || abs(int(gr>>8)-60) > 8 || abs(int(b>>8)-166) > 8 {
		t.Fatalf("more colors than a GIF holds: (%d,%d,%d,%d), want about (231,60,166)", r>>8, gr>>8, b>>8, a>>8)
	}
}

func abs(n int) int { return max(n, -n) }

func TestTheVerbCutsIntoTheStateFolderQuietly(t *testing.T) {
	old := download
	s := pikachu(t)
	download = s.get
	t.Cleanup(func() { download = old })
	state := t.TempDir()
	var out, errs bytes.Buffer
	e := &cli.Env{Stdout: &out, Stderr: &errs, Paths: profile.Paths{State: state}}
	verb := Verbs()["_art"]
	if code := verb(e, []string{"25"}); code != 0 {
		t.Fatalf("code %d", code)
	}
	if !(pokemon.Art{Dir: filepath.Join(state, "pokemon-art")}).Cut(25) {
		t.Fatal("the panel does not see the art")
	}
	for _, args := range [][]string{nil, {"pikachu"}, {"152"}} {
		if code := verb(e, args); code != 1 {
			t.Errorf("%v: code %d, want 1", args, code)
		}
	}
	if out.Len()+errs.Len() != 0 {
		t.Errorf("it printed %q %q", out.String(), errs.String())
	}
}

func TestADownloadIsTheFileOrAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/0025/AnimData.xml" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, "<AnimData/>")
	}))
	defer srv.Close()
	if b, err := httpGet(context.Background(), srv.URL+"/0025/AnimData.xml"); err != nil || string(b) != "<AnimData/>" {
		t.Fatalf("%q, %v", b, err)
	}
	if _, err := httpGet(context.Background(), srv.URL+"/0152/AnimData.xml"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("a missing file: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := httpGet(ctx, srv.URL+"/0025/AnimData.xml"); err == nil {
		t.Fatal("a download that was called off answered")
	}
	if _, err := httpGet(context.Background(), "://nowhere"); err == nil {
		t.Fatal("no URL, no file")
	}
}

func TestAnAnimNeedsASizeAndATimeForEachFrame(t *testing.T) {
	for _, c := range []struct {
		name string
		e    entry
		ok   bool
	}{
		{"a frame of one pixel", entry{FrameWidth: "1", FrameHeight: "1", Durations: []string{"0"}}, true},
		{"spaces around the numbers", entry{FrameWidth: " 4 ", FrameHeight: "4\n", Durations: []string{" 6 ", "40"}}, true},
		{"no width", entry{FrameHeight: "4", Durations: []string{"6"}}, false},
		{"no height", entry{FrameWidth: "4", Durations: []string{"6"}}, false},
		{"a width of zero", entry{FrameWidth: "0", FrameHeight: "4", Durations: []string{"6"}}, false},
		{"a height of zero", entry{FrameWidth: "4", FrameHeight: "0", Durations: []string{"6"}}, false},
		{"a negative width", entry{FrameWidth: "-4", FrameHeight: "4", Durations: []string{"6"}}, false},
		{"no frame", entry{FrameWidth: "4", FrameHeight: "4"}, false},
		{"a time that is no number", entry{FrameWidth: "4", FrameHeight: "4", Durations: []string{"6", "soon"}}, false},
		{"a negative time", entry{FrameWidth: "4", FrameHeight: "4", Durations: []string{"-6"}}, false},
	} {
		a, ok := c.e.anim("Walk")
		if ok != c.ok {
			t.Errorf("%s: ok %v, want %v", c.name, ok, c.ok)
		}
		if ok && (a.sheet != "Walk" || a.fw < 1 || len(a.durations) != len(c.e.Durations)) {
			t.Errorf("%s: %+v", c.name, a)
		}
	}
}

func TestAStillIsTheFirstFrameFromItsVeryCorner(t *testing.T) {
	sheet := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	sheet.SetNRGBA(0, 0, red)
	sheet.SetNRGBA(3, 3, blue)
	sheet.SetNRGBA(4, 0, green) // the next frame's
	s := &source{sheets: map[string]image.Image{"Idle": sheet}}
	img, ok := s.still(anim{sheet: "Idle", fw: 4, fh: 4})
	if !ok || img.Bounds() != image.Rect(0, 0, 4, 4) || img.NRGBAAt(0, 0) != red || img.NRGBAAt(3, 3) != blue {
		t.Fatalf("ok %v, %v", ok, img.Bounds())
	}
}

func TestWhatCountsAsCutAlready(t *testing.T) {
	for _, c := range []struct {
		meta, png string
		again     bool
	}{{"{", "x", false}, {"", "x", true}, {"{", "", true}} {
		dir, s := t.TempDir(), pikachu(t)
		os.MkdirAll(filepath.Join(dir, "0025"), 0o755)
		os.WriteFile(filepath.Join(dir, "0025", "meta.json"), []byte(c.meta), 0o644)
		os.WriteFile(filepath.Join(dir, "0025", "term.png"), []byte(c.png), 0o644)
		if err := Cut(context.Background(), dir, 25, s.get); err != nil || (len(s.asked) > 0) != c.again {
			t.Errorf("meta %q, picture %q: cut again %v, want %v (%v)", c.meta, c.png, len(s.asked) > 0, c.again, err)
		}
	}
}

func half(a uint8) color.NRGBA { return color.NRGBA{9, 9, 9, a} }

func TestAPixelHalfOpaqueShows(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 6))
	img.SetNRGBA(0, 0, half(128))
	img.SetNRGBA(1, 1, half(128))
	img.SetNRGBA(2, 0, half(127))
	if got := strings.SplitN(blocks(img), "\n", 2)[0]; !strings.HasPrefix(got, "\x1b[0m\x1b[38;2;9;9;9m▀\x1b[0m\x1b[38;2;9;9;9m▄\x1b[0m \x1b[0m ") {
		t.Errorf("half blocks: %q", got)
	}
	p := paletted(img)
	if p.ColorIndexAt(0, 0) == 0 || p.ColorIndexAt(2, 0) != 0 || p.ColorIndexAt(5, 5) != 0 {
		t.Errorf("in a GIF: %d %d", p.ColorIndexAt(0, 0), p.ColorIndexAt(2, 0))
	}
	if got := visible(128, img); got != image.Rect(0, 0, 2, 2) {
		t.Errorf("what shows: %v", got)
	}
	if got := visible(127, img); got != image.Rect(0, 0, 3, 2) {
		t.Errorf("what shows from 127: %v", got)
	}
}

// shades is a picture of n colors, all different.
func shades(n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, 1))
	for x := range n {
		img.SetNRGBA(x, 0, color.NRGBA{uint8(x), uint8(x / 2), 255 - uint8(x), 255})
	}
	return img
}

func TestAGifFrameHolds255ColorsAndTheClearOne(t *testing.T) {
	exact := paletted(shades(255))
	if len(exact.Palette) != 256 {
		t.Fatalf("255 colors: a palette of %d", len(exact.Palette))
	}
	for x := range 255 {
		if got := color.NRGBAModel.Convert(exact.At(x, 0)); got != shades(255).NRGBAAt(x, 0) {
			t.Fatalf("color %d changed to %v", x, got)
		}
	}
	more := paletted(shades(256)) // one too many: the last bit goes, and nothing turns clear
	if len(more.Palette) > 256 {
		t.Fatalf("256 colors: a palette of %d", len(more.Palette))
	}
	for x := range 256 {
		if more.ColorIndexAt(x, 0) == 0 {
			t.Fatalf("color %d turned clear", x)
		}
	}
	if got := color.NRGBAModel.Convert(more.At(255, 0)).(color.NRGBA); got != (color.NRGBA{254, 126, 0, 255}) {
		t.Fatalf("the last color: %v", got)
	}
}

func TestAThinSpriteKeepsOneCellAndATallOneItsFeet(t *testing.T) {
	thin := image.NewNRGBA(image.Rect(0, 0, 1, 30))
	fill(thin, thin.Bounds(), red)
	if got := fit(thin); got.NRGBAAt(4, 0) != red || got.NRGBAAt(4, 5) != red || got.NRGBAAt(3, 0) != none || got.NRGBAAt(5, 0) != none {
		t.Errorf("1x30 is one column, in the middle")
	}
	flat := image.NewNRGBA(image.Rect(0, 0, 100, 1))
	fill(flat, flat.Bounds(), blue)
	if got := fit(flat); got.NRGBAAt(0, 2) != blue || got.NRGBAAt(9, 2) != blue || got.NRGBAAt(0, 1) != none || got.NRGBAAt(0, 3) != none {
		t.Errorf("100x1 is one line, in the middle")
	}
	tall := image.NewNRGBA(image.Rect(0, 0, 10, 200))
	fill(tall, tall.Bounds(), green)
	fill(tall, image.Rect(0, 199, 10, 200), white)
	if got := picture(tall); got.Bounds() != image.Rect(0, 0, 240, 144) || got.NRGBAAt(115, 143) != white || got.NRGBAAt(115, 0) != green || got.NRGBAAt(114, 143) != none {
		t.Errorf("a sprite taller than the picture stands on its last row, at its own size")
	}
}

func TestResizeAveragesOnlyWhatACellCovers(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1)) // three pixels into two: each takes one and half of the middle
	img.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	img.SetNRGBA(1, 0, color.NRGBA{0, 0, 0, 255})
	img.SetNRGBA(2, 0, color.NRGBA{0, 0, 255, 255})
	got := resize(img, 2, 1)
	if got.NRGBAAt(0, 0) != (color.NRGBA{170, 0, 0, 255}) || got.NRGBAAt(1, 0) != (color.NRGBA{0, 0, 170, 255}) {
		t.Errorf("3 into 2: %v %v", got.NRGBAAt(0, 0), got.NRGBAAt(1, 0))
	}
	grown := resize(img, 6, 2) // twice the size: each pixel twice, untouched
	for x, want := range []color.NRGBA{{255, 0, 0, 255}, {255, 0, 0, 255}, {0, 0, 0, 255}, {0, 0, 0, 255}, {0, 0, 255, 255}, {0, 0, 255, 255}} {
		if grown.NRGBAAt(x, 1) != want {
			t.Errorf("grown, column %d: %v", x, grown.NRGBAAt(x, 1))
		}
	}
	clear := resize(image.NewNRGBA(image.Rect(0, 0, 4, 4)), 2, 2)
	if clear.NRGBAAt(0, 0) != none {
		t.Errorf("nothing stays nothing: %v", clear.NRGBAAt(0, 0))
	}
}
