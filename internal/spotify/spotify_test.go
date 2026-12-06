package spotify

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type calls struct {
	ran     []string
	out     map[string]string
	fail    map[string]bool
	fetched []string
	body    []byte
}

func (c *calls) run(_ context.Context, name string, args ...string) (string, error) {
	c.ran = append(c.ran, name+" "+strings.Join(args, " "))
	if c.fail[name] {
		return "", errors.New("exit 1")
	}
	return c.out[name], nil
}

func (c *calls) get(_ context.Context, url string) ([]byte, error) {
	c.fetched = append(c.fetched, url)
	if c.body == nil {
		return nil, errors.New("no network")
	}
	return c.body, nil
}

func player(t *testing.T) (Player, *calls) {
	c := &calls{out: map[string]string{}, fail: map[string]bool{}}
	return Player{Dir: filepath.Join(t.TempDir(), "spotify"), Run: c.run, Get: c.get}, c
}

const answer = "playing\x1fWeird Fishes\x1fRadiohead\x1fIn Rainbows\x1f65,3\x1f318000\x1fhttps://i.scdn.co/image/ab\x1f80\n"

func TestParse(t *testing.T) {
	tr, ok := Parse(answer)
	want := Track{Playing: true, Name: "Weird Fishes", Artist: "Radiohead", Album: "In Rainbows", Pos: 65, Dur: 318,
		Art: "https://i.scdn.co/image/ab", Volume: 80}
	if !ok || tr != want {
		t.Fatalf("%+v", tr)
	}
	tr, ok = Parse("paused\x1fA\x1fB\x1fC\x1f1.9\x1fx\x1f\x1f")
	if !ok || tr.Playing || tr.Pos != 1 || tr.Dur != 1 || tr.Volume != -1 {
		t.Fatalf("a length that is no number is one second, a volume that is none is unknown: %+v", tr)
	}
	for _, out := range []string{"", "stopped", "stopped\n", "playing", "error\x1fa\x1fb\x1fc\x1f1\x1f2\x1f\x1f3"} {
		if _, ok := Parse(out); ok {
			t.Errorf("%q is no track", out)
		}
	}
}

func TestNowAsksOnlyARunningSpotify(t *testing.T) {
	p, c := player(t)
	c.fail["pgrep"] = true
	if _, ok := p.Now(context.Background()); ok || len(c.ran) != 1 || c.ran[0] != "pgrep -x Spotify" {
		t.Fatalf("asking AppleScript would start it: %v", c.ran)
	}
	c.fail["pgrep"], c.out["osascript"] = false, answer
	tr, ok := p.Now(context.Background())
	if !ok || tr.Name != "Weird Fishes" || !strings.HasPrefix(c.ran[2], `osascript -e tell application "Spotify"`) {
		t.Fatalf("%+v %v", tr, c.ran)
	}
	c.fail["osascript"] = true
	if _, ok := p.Now(context.Background()); ok {
		t.Fatal("no answer is no track")
	}
}

func TestDoPressesTheButton(t *testing.T) {
	for action, want := range map[string]string{
		"prev":      `osascript -e tell application "Spotify" to previous track`,
		"next":      `osascript -e tell application "Spotify" to next track`,
		"playpause": `osascript -e tell application "Spotify" to playpause`,
		"seek":      `osascript -e tell application "Spotify" to set player position to 42`,
	} {
		p, c := player(t)
		p.Do(context.Background(), action, 42)
		if len(c.ran) != 2 || c.ran[1] != want {
			t.Errorf("%s: %v", action, c.ran)
		}
	}
	p, c := player(t)
	p.Do(context.Background(), "quit", 0)
	if len(c.ran) != 0 {
		t.Fatalf("not a button: %v", c.ran)
	}
	c.fail["pgrep"] = true
	p.Do(context.Background(), "next", 0)
	if len(c.ran) != 1 {
		t.Fatalf("Spotify is not running: %v", c.ran)
	}
}

// A cover of four colors, one in each quarter.
func cover() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			c := color.RGBA{255, 0, 0, 255}
			switch {
			case x >= 32 && y < 32:
				c = color.RGBA{0, 255, 0, 255}
			case x < 32 && y >= 32:
				c = color.RGBA{0, 0, 255, 255}
			case x >= 32:
				c = color.RGBA{10, 20, 30, 255}
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func TestTheCoverIsEightCellsByFourLinesOfHalfBlocks(t *testing.T) {
	p, c := player(t)
	c.body = cover()
	lines := p.Cover(context.Background(), "https://i.scdn.co/image/ab")
	if len(lines) != 4 {
		t.Fatalf("%q", lines)
	}
	red, green := "\x1b[38;2;255;0;0;48;2;255;0;0m▀", "\x1b[38;2;0;255;0;48;2;0;255;0m▀"
	if lines[0] != strings.Repeat(red, 4)+strings.Repeat(green, 4)+"\x1b[0m" {
		t.Fatalf("%q", lines[0])
	}
	blue, dark := "\x1b[38;2;0;0;255;48;2;0;0;255m▀", "\x1b[38;2;10;20;30;48;2;10;20;30m▀"
	if lines[3] != strings.Repeat(blue, 4)+strings.Repeat(dark, 4)+"\x1b[0m" {
		t.Fatalf("%q", lines[3])
	}
	// It is kept: the next ask reads the file, as the zsh tool's did (c-KEY.ans, KEY from the URL's SHA-1).
	c.body = nil
	again := p.Cover(context.Background(), "https://i.scdn.co/image/ab")
	if strings.Join(again, "\n") != strings.Join(lines, "\n") || len(c.fetched) != 1 {
		t.Fatalf("fetched %v", c.fetched)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "c-377c5eee9d5be22d.ans")); err != nil {
		files, _ := filepath.Glob(filepath.Join(p.Dir, "*"))
		t.Fatalf("%v: %v", err, files)
	}
}

func TestNoCoverWithoutAPicture(t *testing.T) {
	p, c := player(t)
	for _, url := range []string{"", "file:///etc/passwd", "ftp://x/y"} {
		if p.Cover(context.Background(), url) != nil || len(c.fetched) != 0 {
			t.Fatalf("%q is no cover's address: %v", url, c.fetched)
		}
	}
	if p.Cover(context.Background(), "https://i.scdn.co/a") != nil {
		t.Fatal("no network")
	}
	c.body = []byte("not a picture")
	if p.Cover(context.Background(), "https://i.scdn.co/a") != nil {
		t.Fatal("not a picture")
	}
	if files, _ := filepath.Glob(filepath.Join(p.Dir, "*")); len(files) != 0 {
		t.Fatalf("nothing is kept of a cover that failed: %v", files)
	}
}

func TestGetReadsThePageAndRefusesAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cover" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("picture"))
	}))
	defer srv.Close()
	if b, err := get(context.Background(), srv.URL+"/cover"); err != nil || string(b) != "picture" {
		t.Errorf("get = %q, %v; want the body", b, err)
	}
	if b, err := get(context.Background(), srv.URL+"/gone"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("a missing page: %q, %v; want the status as the error", b, err)
	}
	if _, err := get(context.Background(), "http://127.0.0.1:0/"); err == nil {
		t.Error("an address nothing listens on: no error")
	}
	if _, err := get(context.Background(), "http://bad\x7f host/"); err == nil {
		t.Error("an address that is not one: no error")
	}
}

func TestAVolumeOfZeroIsKnownAndANegativeNumberIsNone(t *testing.T) {
	tr, _ := Parse("paused\x1fA\x1fB\x1fC\x1f0\x1f999\x1f\x1f0")
	if tr.Volume != 0 || tr.Pos != 0 || tr.Dur != 1 {
		t.Errorf("muted, at the start, under a second long: %+v", tr)
	}
	tr, _ = Parse("paused\x1fA\x1fB\x1fC\x1f-3\x1f-5000\x1f\x1f-1")
	if tr.Volume != -1 || tr.Pos != 0 || tr.Dur != 1 {
		t.Errorf("negative numbers are no numbers: %+v", tr)
	}
}

func TestACellOfTheCoverIsTwoRowsOfThePicture(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.Set(x, y, color.RGBA{uint8(y * 10), uint8(x), 0, 255})
		}
	}
	lines := blocks(img)
	if want := "\x1b[38;2;0;0;0;48;2;10;0;0m▀\x1b[38;2;0;1;0;48;2;10;1;0m▀"; !strings.HasPrefix(lines[0], want) {
		t.Errorf("the first line is rows 0 over 1: %q", lines[0])
	}
	if want := "\x1b[38;2;60;0;0;48;2;70;0;0m▀"; !strings.HasPrefix(lines[3], want) {
		t.Errorf("the last line is rows 6 over 7: %q", lines[3])
	}
}

func TestAPictureSmallerThanTheCoverStillDraws(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{200, 100, 50, 255})
	lines := blocks(img)
	if len(lines) != 4 || !strings.Contains(lines[0], "38;2;0;0;0;48;2;0;0;0") || !strings.Contains(lines[1], "48;2;200;100;50") {
		t.Errorf("parts with no pixel are black, the others their color: %q", lines)
	}
}
