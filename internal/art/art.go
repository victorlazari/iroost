// Package art cuts a Pokémon's art for the theme (docs/pokemon.md): `iroost _art N` downloads Pokémon N's sheets
// (PMD SpriteCollab, CC BY-NC 4.0; never shipped) and cuts them into STATE/pokemon-art/NNNN, for the panel's cards
// and the browser strip. It needs no other program: the pictures are read, cut and written here.
package art

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/pokemon"
)

// Base is where a Pokémon's sheets are: Base/NNNN/AnimData.xml and Base/NNNN/NAME-Anim.png.
const Base = "https://raw.githubusercontent.com/PMDCollab/SpriteCollab/master/sprite"

// anim is a SpriteCollab animation: its sheet's name, a frame's size, and each frame's time in sixtieths of a second.
type anim struct {
	sheet     string
	fw, fh    int
	durations []int
}

// entry is an <Anim> of AnimData.xml.
type entry struct {
	Name        string   `xml:"Name"`
	CopyOf      string   `xml:"CopyOf"`
	FrameWidth  string   `xml:"FrameWidth"`
	FrameHeight string   `xml:"FrameHeight"`
	Durations   []string `xml:"Durations>Duration"`
}

type animData struct {
	Anims []entry `xml:"Anims>Anim"`
}

// number is s as a count: digits only.
func number(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil && n >= 0
}

// named is the first <Anim> called name; an empty one when there is none.
func (d animData) named(name string) entry {
	for _, a := range d.Anims {
		if strings.TrimSpace(a.Name) == name {
			return a
		}
	}
	return entry{}
}

// find is the animation called name in AnimData.xml, following <CopyOf> up to three names deep. False when it has
// none, or one that cannot be cut.
func (d animData) find(name string) (anim, bool) {
	for range 3 {
		a := d.named(name)
		if a.CopyOf == "" {
			return a.anim(name) // one that is not there has no frame: false
		}
		name = strings.TrimSpace(a.CopyOf)
	}
	return anim{}, false
}

// anim reads an <Anim>'s frame size and durations; false when one of them is not a number, or there is no frame.
func (a entry) anim(sheet string) (anim, bool) {
	out := anim{sheet: sheet}
	var w, h bool
	out.fw, w = number(a.FrameWidth)
	out.fh, h = number(a.FrameHeight)
	for _, text := range a.Durations {
		n, ok := number(text)
		if !ok {
			return anim{}, false
		}
		out.durations = append(out.durations, n)
	}
	return out, w && h && out.fw > 0 && out.fh > 0 && len(out.durations) > 0
}

// Get downloads a URL.
type Get func(ctx context.Context, url string) ([]byte, error)

// source is one Pokémon's sheets, downloaded once each.
type source struct {
	ctx    context.Context
	get    Get
	base   string
	sheets map[string]image.Image
}

func (s *source) sheet(name string) (image.Image, error) {
	if img, ok := s.sheets[name]; ok {
		return img, nil
	}
	b, err := s.get(s.ctx, s.base+name+"-Anim.png")
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("%s-Anim.png: %w", name, err)
	}
	s.sheets[name] = img
	return img, nil
}

// anims are the three animations the art is cut from, their sheets downloaded. A Pokémon with no sleep animation
// sleeps as it idles, eyes and all.
func (s *source) anims() (walk, idle, sleep anim, err error) {
	b, err := s.get(s.ctx, s.base+"AnimData.xml")
	if err != nil {
		return
	}
	var d animData
	if err = xml.Unmarshal(b, &d); err != nil {
		return
	}
	var found [3]anim
	for i, name := range []string{"Walk", "Idle", "Sleep"} {
		a, ok := d.find(name)
		switch {
		case !ok && name == "Sleep":
			a = found[1]
		case !ok:
			return walk, idle, sleep, errors.New("no " + name + " animation")
		}
		if _, err = s.sheet(a.sheet); err != nil {
			return
		}
		found[i] = a
	}
	return found[0], found[1], found[2], nil
}

// still is frame 0 of a sheet's first row without its clear border; false when nothing shows in it.
func (s *source) still(a anim) (*image.NRGBA, bool) {
	return trim(region(s.sheets[a.sheet], 0, 0, a.fw, a.fh))
}

func write(dir, name string, encode func(w io.Writer) error) error {
	var b bytes.Buffer
	if err := encode(&b); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o644)
}

// stills writes what a card shows of a still: NAME.ans, three lines of half blocks, and NAME.png, the picture.
func stills(dir, name string, sprite *image.NRGBA) error {
	if err := os.WriteFile(filepath.Join(dir, name+".ans"), []byte(blocks(fit(sprite))), 0o644); err != nil {
		return err
	}
	return write(dir, name+".png", func(w io.Writer) error { return png.Encode(w, picture(sprite)) })
}

// The browser strip's animations: which row of which animation's sheet each is.
var strips = []struct {
	name string
	row  int
	of   func(walk, idle, sleep anim) anim
}{
	{"walkR", 2, func(w, _, _ anim) anim { return w }}, {"walkL", 6, func(w, _, _ anim) anim { return w }},
	{"idleR", 1, func(_, i, _ anim) anim { return i }}, {"idleL", 7, func(_, i, _ anim) anim { return i }},
	{"sleep", 0, func(_, _, s anim) anim { return s }},
}

// cut writes Pokémon's art into dir: the strip's GIFs, the cards' stills, and last meta.json with each GIF's size
// and visible box.
func (s *source) cut(dir string) error {
	walk, idle, sleep, err := s.anims()
	if err != nil {
		return err
	}
	var meta []string
	for _, strip := range strips {
		a := strip.of(walk, idle, sleep)
		g, box, err := animation(s.sheets[a.sheet], a, strip.row)
		if err != nil {
			return err
		}
		if err := write(dir, strip.name+".gif", func(w io.Writer) error { return gif.EncodeAll(w, g) }); err != nil {
			return err
		}
		meta = append(meta, fmt.Sprintf(`"%s":{"w":%d,"h":%d,"x":%d,"y":%d,"bw":%d,"bh":%d}`, strip.name,
			a.fw*2, a.fh*2, box.Min.X, box.Min.Y, box.Dx(), box.Dy()))
	}
	awake, ok := s.still(idle)
	if !ok {
		return errors.New("nothing shows in the idle sheet's first frame")
	}
	asleep, ok := s.still(sleep)
	if !ok {
		asleep = awake
	}
	if err := errors.Join(stills(dir, "term", awake), stills(dir, "term-sleep", asleep)); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "meta.json"), []byte("{"+strings.Join(meta, ",")+"}\n"), 0o644)
}

func filled(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Size() > 0
}

// newer reports whether path was last changed less than age ago.
func newer(path string, age time.Duration) bool {
	st, err := os.Stat(path)
	return err == nil && time.Since(st.ModTime()) < age
}

// lock takes the Pokémon's lock folder, so asking twice cuts once. A lock three minutes old was left by a cut that
// died: it is taken over.
func lock(path string) bool {
	if os.Mkdir(path, 0o755) == nil {
		return true
	}
	if newer(path, 180*time.Second) {
		return false
	}
	_ = os.RemoveAll(path)
	return os.Mkdir(path, 0o755) == nil
}

// Cut cuts Pokémon n's art into dir/NNNN (dir is STATE/pokemon-art): walkR, walkL, idleR, idleL and sleep as GIFs,
// meta.json with their sizes and visible boxes, term.ans and term-sleep.ans (half blocks) and term.png and
// term-sleep.png (pictures) for the cards. It is cut beside its place and moved there whole, so meta.json's
// presence means done. Nothing is done when it is there already. When it cannot be cut (no network, no such
// sprite), dir/NNNN.fail is left and there is no new try for a minute.
func Cut(ctx context.Context, dir string, n int, get Get) error {
	if pokemon.Name(n) == "" {
		return fmt.Errorf("no Pokémon %d", n)
	}
	num := fmt.Sprintf("%04d", n)
	final, tmp, failed := filepath.Join(dir, num), filepath.Join(dir, ".tmp-"+num), filepath.Join(dir, num+".fail")
	if filled(filepath.Join(final, "meta.json")) && filled(filepath.Join(final, "term.png")) {
		return nil
	}
	if newer(failed, 60*time.Second) {
		return fmt.Errorf("Pokémon %d could not be cut less than a minute ago", n)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if !lock(final + ".lock") {
		return fmt.Errorf("Pokémon %d is being cut", n)
	}
	defer os.Remove(final + ".lock")
	defer os.RemoveAll(tmp)
	err := replace(tmp, final, (&source{ctx: ctx, get: get, base: Base + "/" + num + "/", sheets: map[string]image.Image{}}).cut)
	if err != nil {
		_ = os.WriteFile(failed, nil, 0o644)
		return err
	}
	_ = os.Remove(failed)
	return nil
}

// replace fills a new tmp folder and puts it in final's place.
func replace(tmp, final string, fill func(dir string) error) error {
	_ = os.RemoveAll(tmp)
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return err
	}
	if err := fill(tmp); err != nil {
		return err
	}
	_ = os.RemoveAll(final)
	return os.Rename(tmp, final)
}

// How long one file may take, and a whole Pokémon.
const (
	fileLimit = 30 * time.Second
	cutLimit  = 2 * time.Minute
)

// download is how `iroost _art` gets a file; a test serves its own.
var download Get = httpGet

func httpGet(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: fileLimit}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 8<<20))
}

// Verbs is `iroost _art N`: the panel asks, in the background, and reads the folder; it prints nothing.
func Verbs() map[string]cli.Verb {
	return map[string]cli.Verb{"_art": func(e *cli.Env, args []string) int {
		if len(args) == 0 {
			return 1
		}
		n, _ := strconv.Atoi(args[0])
		ctx, cancel := context.WithTimeout(context.Background(), cutLimit)
		defer cancel()
		if Cut(ctx, filepath.Join(e.Paths.State, "pokemon-art"), n, download) != nil {
			return 1
		}
		return 0
	}}
}
