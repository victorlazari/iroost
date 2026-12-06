// Package spotify asks the Spotify desktop app on a Mac what it plays, presses its buttons, and turns a track's
// cover into half blocks. It only talks to an app that is already running: asking AppleScript would start it.
package spotify

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg" // covers are JPEGs
	_ "image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Track is what plays.
type Track struct {
	Playing             bool // false: paused
	Name, Artist, Album string
	Pos, Dur            int    // seconds
	Art                 string // the cover's address
	Volume              int    // percent; -1: not known
}

// Player talks to Spotify.
type Player struct {
	Dir string // where covers are kept (STATE/spotify)
	Run func(ctx context.Context, name string, args ...string) (string, error)
	Get func(ctx context.Context, url string) ([]byte, error)
}

// System is the player on this computer.
func System(dir string) Player { return Player{Dir: dir, Run: run, Get: get} }

func run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return string(out), err
}

const maxCover = 4 << 20

func get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxCover))
}

const query = `tell application "Spotify"
  set pst to (player state as text)
  if pst is "stopped" then return pst
  set tr to current track
  set sep to (ASCII character 31)
  return pst & sep & (name of tr) & sep & (artist of tr) & sep & (album of tr) & sep & (player position as text) & sep & ((duration of tr) as text) & sep & (artwork url of tr) & sep & (sound volume as text)
end tell`

// whole is the number before a decimal point or comma (AppleScript writes numbers in the system's language).
func whole(s string) (int, bool) {
	s, _, _ = strings.Cut(strings.ReplaceAll(s, ",", "."), ".")
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// Parse reads the app's answer; false when it has no track.
func Parse(out string) (Track, bool) {
	f := strings.Split(strings.TrimRight(out, "\n"), "\x1f")
	if len(f) < 8 || (f[0] != "playing" && f[0] != "paused") {
		return Track{}, false
	}
	t := Track{Playing: f[0] == "playing", Name: f[1], Artist: f[2], Album: f[3], Art: f[6], Volume: -1}
	t.Pos, _ = whole(f[4])
	ms, _ := whole(f[5]) // no number: 0, and a track is never shorter than a second
	t.Dur = max(ms/1000, 1)
	if v, ok := whole(f[7]); ok {
		t.Volume = v
	}
	return t, true
}

func (p Player) running(ctx context.Context) bool {
	_, err := p.Run(ctx, "pgrep", "-x", "Spotify")
	return err == nil
}

// askFor is how long the app has to answer: one that does not must never hold the panel up.
const askFor = 3 * time.Second

// Now is what plays; false when Spotify is not running or has no track.
func (p Player) Now(ctx context.Context) (Track, bool) {
	ctx, cancel := context.WithTimeout(ctx, askFor)
	defer cancel()
	if !p.running(ctx) {
		return Track{}, false
	}
	out, err := p.Run(ctx, "osascript", "-e", query)
	if err != nil {
		return Track{}, false
	}
	return Parse(out)
}

var buttons = map[string]string{"prev": "previous track", "next": "next track", "playpause": "playpause"}

// Do presses a button: prev, next or playpause, or seek to a second of the track.
func (p Player) Do(ctx context.Context, action string, secs int) {
	what := buttons[action]
	if action == "seek" {
		what = "set player position to " + strconv.Itoa(secs)
	}
	if what == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, askFor)
	defer cancel()
	if p.running(ctx) {
		_, _ = p.Run(ctx, "osascript", "-e", `tell application "Spotify" to `+what)
	}
}

const (
	coverCells = 8
	coverLines = 4
	fetchFor   = 6 * time.Second
)

// Cover is a track's cover as four lines of eight half blocks, kept in Dir once made; nil without one.
func (p Player) Cover(ctx context.Context, url string) []string {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return nil
	}
	sum := sha1.Sum([]byte(url)) // a file's name, as the zsh tool named it: nothing is secret here
	file := filepath.Join(p.Dir, "c-"+hex.EncodeToString(sum[:8])+".ans")
	if b, err := os.ReadFile(file); err == nil {
		if lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n"); len(lines) == coverLines {
			return lines
		}
	}
	ctx, cancel := context.WithTimeout(ctx, fetchFor)
	defer cancel()
	body, err := p.Get(ctx, url)
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil
	}
	lines := blocks(img)
	if os.MkdirAll(p.Dir, 0o755) == nil {
		_ = os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	}
	return lines
}

// blocks shrinks a picture to 8 by 8 colors, each the average of its part, and draws two of them in a cell.
func blocks(img image.Image) []string {
	const n = coverCells
	var px [n][n][3]uint32
	b := img.Bounds()
	for y := range n {
		for x := range n {
			px[y][x] = average(img, image.Rect(b.Min.X+x*b.Dx()/n, b.Min.Y+y*b.Dy()/n, b.Min.X+(x+1)*b.Dx()/n, b.Min.Y+(y+1)*b.Dy()/n))
		}
	}
	lines := make([]string, 0, coverLines)
	for y := 0; y < n; y += 2 {
		var line strings.Builder
		for x := range n {
			t, u := px[y][x], px[y+1][x]
			fmt.Fprintf(&line, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", t[0], t[1], t[2], u[0], u[1], u[2])
		}
		lines = append(lines, line.String()+"\x1b[0m")
	}
	return lines
}

func average(img image.Image, r image.Rectangle) [3]uint32 {
	var sum [3]uint32
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			sum[0], sum[1], sum[2] = sum[0]+cr>>8, sum[1]+cg>>8, sum[2]+cb>>8
		}
	}
	count := uint32(max(r.Dx()*r.Dy(), 1)) // a picture under 8 pixels wide has parts with none
	return [3]uint32{sum[0] / count, sum[1] / count, sum[2] / count}
}
