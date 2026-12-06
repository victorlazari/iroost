// Package pokemon gives every session a Pokémon (docs/pokemon.md): which one, its mood, the art beside its card and
// the file the browser strip reads. The art itself (PMD SpriteCollab, CC BY-NC 4.0) is cut by `iroost _art N` into
// STATE/pokemon-art/NNNN and never shipped; this package only reads what was cut.
package pokemon

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/collect"
)

// Count is how many Pokémon there are to give.
const Count = 151

var dex = strings.Fields(`
  bulbasaur ivysaur venusaur charmander charmeleon charizard squirtle wartortle blastoise caterpie metapod butterfree
  weedle kakuna beedrill pidgey pidgeotto pidgeot rattata raticate spearow fearow ekans arbok pikachu raichu sandshrew
  sandslash nidoran-f nidorina nidoqueen nidoran-m nidorino nidoking clefairy clefable vulpix ninetales jigglypuff
  wigglytuff zubat golbat oddish gloom vileplume paras parasect venonat venomoth diglett dugtrio meowth persian psyduck
  golduck mankey primeape growlithe arcanine poliwag poliwhirl poliwrath abra kadabra alakazam machop machoke machamp
  bellsprout weepinbell victreebel tentacool tentacruel geodude graveler golem ponyta rapidash slowpoke slowbro magnemite
  magneton farfetchd doduo dodrio seel dewgong grimer muk shellder cloyster gastly haunter gengar onix drowzee hypno
  krabby kingler voltorb electrode exeggcute exeggutor cubone marowak hitmonlee hitmonchan lickitung koffing weezing
  rhyhorn rhydon chansey tangela kangaskhan horsea seadra goldeen seaking staryu starmie mr-mime scyther jynx
  electabuzz magmar pinsir tauros magikarp gyarados lapras ditto eevee vaporeon jolteon flareon porygon omanyte omastar
  kabuto kabutops aerodactyl snorlax articuno zapdos moltres dratini dragonair dragonite mewtwo mew`)

func valid(n int) bool { return n >= 1 && n <= Count }

// Name is Pokémon n's name; empty when there is no such number.
func Name(n int) string {
	if !valid(n) {
		return ""
	}
	return dex[n-1]
}

// Tag is what a card says in text mode: #025 pikachu.
func Tag(n int) string { return fmt.Sprintf("#%03d %s", n, Name(n)) }

func itoa(n int) string { return strconv.Itoa(n) }

// Store keeps each session's number in DIR/pokemon/PROFILE/NAME, where the zsh tool and the gateway read it.
type Store struct{ Dir string }

func (s Store) path(profile, session string) string {
	return filepath.Join(s.Dir, "pokemon", profile, alert.FileName(session))
}

func read(path string) int {
	b, _ := os.ReadFile(path)
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if !valid(n) {
		return 0
	}
	return n
}

// Chosen is the session's number, or 0 when it has none yet.
func (s Store) Chosen(profile, session string) int { return read(s.path(profile, session)) }

// Set gives a session a Pokémon.
func (s Store) Set(profile, session string, n int) {
	p := s.path(profile, session)
	if os.MkdirAll(filepath.Dir(p), 0o755) == nil {
		_ = os.WriteFile(p, []byte(itoa(n)), 0o644)
	}
}

func (s Store) taken() map[int]bool {
	taken := map[int]bool{}
	files, _ := filepath.Glob(filepath.Join(s.Dir, "pokemon", "*", "*"))
	for _, f := range files {
		taken[read(f)] = true
	}
	return taken
}

// Number is the session's Pokémon. The first time it is one from a hash of the session's key that no other session
// has, kept at once so it never shifts.
func (s Store) Number(profile, session string) int {
	if n := s.Chosen(profile, session); n != 0 {
		return n
	}
	taken := s.taken()
	n := int(cksum([]byte(profile+"/"+session))%Count) + 1
	for range Count { // every one taken: the hash's own
		if !taken[n] {
			break
		}
		n = n%Count + 1
	}
	s.Set(profile, session, n)
	return n
}

// cksum is POSIX cksum's CRC of b: the hash the zsh tool picked with, so both give a session the same Pokémon.
func cksum(b []byte) uint32 {
	var crc uint32
	feed := func(c byte) {
		crc ^= uint32(c) << 24
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	for _, c := range b {
		feed(c)
	}
	for n := len(b); n > 0; n >>= 8 {
		feed(byte(n))
	}
	return ^crc
}

// Mood is what a session's Pokémon shows on its card.
type Mood string

const (
	Awake  Mood = ""
	Asks   Mood = "!"   // the session waits on you
	Done   Mood = "✓"   // it finished and was not looked at yet
	Sleeps Mood = "zZz" // it has been idle for a while
)

// MoodOf is the mood of a session in state, idle for idle seconds; done: it finished and was not looked at yet.
func MoodOf(state collect.State, idle int, done bool, sleepAfter int) Mood {
	switch {
	case state == collect.Wait:
		return Asks
	case done:
		return Done
	case state != collect.Work && idle >= sleepAfter:
		return Sleeps
	}
	return Awake
}

// SleepAfter reads IROOST_POKEMON_SLEEP: the seconds idle before a Pokémon sleeps, 180 unless it is a number.
func SleepAfter(env string) int {
	n, err := strconv.Atoi(env)
	if err != nil || n < 0 {
		return 180
	}
	return n
}

// Art reads the sprites cut into Dir (STATE/pokemon-art).
type Art struct{ Dir string }

func (a Art) file(n int, name string) string {
	return filepath.Join(a.Dir, fmt.Sprintf("%04d", n), name)
}

// Cut reports whether Pokémon n's art is there.
func (a Art) Cut(n int) bool {
	id, _ := a.Picture(n, false)
	return id != 0
}

// Lines is a sprite's height on a card, and Cells its width.
const (
	Lines = 3
	Cells = 10
)

// Blocks is Pokémon n's sprite as three lines of half blocks; false when it is not cut.
func (a Art) Blocks(n int, sleeping bool) ([]string, bool) {
	name := "term.ans"
	if sleeping {
		name = "term-sleep.ans"
	}
	b, _ := os.ReadFile(a.file(n, name))
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	return lines, len(lines) == Lines
}

// SleepIDs is added to a Pokémon's number for the image id of its sleeping picture.
const SleepIDs = 200

// Picture is Pokémon n's sprite as a PNG with the image id it is sent under; id 0 when it is not cut. A Pokémon
// with no sleeping picture sleeps with its eyes open.
func (a Art) Picture(n int, sleeping bool) (id int, png []byte) {
	if sleeping {
		if b, _ := os.ReadFile(a.file(n, "term-sleep.png")); len(b) > 0 {
			return n + SleepIDs, b
		}
	}
	b, _ := os.ReadFile(a.file(n, "term.png"))
	if len(b) == 0 {
		return 0, nil
	}
	return n, b
}

// Ball is a Poké Ball, what stands in while the art is not there.
func Ball() []string {
	return []string{
		"  \x1b[m\x1b[31m▄████▄\x1b[m  ",
		"  \x1b[31;47m▀▀\x1b[30;47m▀▀\x1b[31;47m▀▀\x1b[m  ",
		"  \x1b[m\x1b[97m▀████▀\x1b[m  ",
	}
}

// The Kitty graphics protocol (Ghostty, kitty; not through tmux): a picture is sent once with a virtual placement
// ten cells by three, and the card's lines hold Unicode placeholders: U+10EEEE with a diacritic for its row and one
// for its column, the image id in the foreground color (24 bits: red, green, blue). The picture then sits inside the text the renderer draws.
var diacritics = []rune{0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D, 0x033E, 0x033F, 0x0346, 0x034A}

// Placeholder is the three lines of cells that show image id.
func Placeholder(id int) []string {
	lines := make([]string, Lines)
	for row := range lines {
		var b strings.Builder
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm", id>>16&0xFF, id>>8&0xFF, id&0xFF)
		for col := range Cells {
			b.WriteRune(0x10EEEE)
			b.WriteRune(diacritics[row])
			b.WriteRune(diacritics[col])
		}
		lines[row] = b.String() + "\x1b[m"
	}
	return lines
}

const chunk = 4096

// Transmit is the escape sequence that sends a PNG to the terminal as image id, quietly (q=2: the terminal's answers
// would otherwise arrive as keys).
func Transmit(id int, png []byte) string {
	b64 := base64.StdEncoding.EncodeToString(png)
	ctrl := fmt.Sprintf("a=T,f=100,t=d,i=%d,U=1,c=%d,r=%d,q=2", id, Cells, Lines)
	var out strings.Builder
	for b64 != "" {
		n, more := min(len(b64), chunk), 0
		if len(b64) > n {
			more = 1
		}
		fmt.Fprintf(&out, "\x1b_G%s,m=%d;%s\x1b\\", ctrl, more, b64[:n])
		b64, ctrl = b64[n:], "q=2"
	}
	return out.String()
}

// Seen is a session as the browser strip reads it.
type Seen struct {
	Key   string        `json:"key"`
	State collect.State `json:"state"`
	Idle  int           `json:"idle"`
	Done  bool          `json:"done"`
	Dex   int           `json:"dex"`
}

// WriteSnapshot writes what gateway/pokemon.go reads for the browser strip: whole, then moved into place, and only
// the user's to read.
func WriteSnapshot(path string, at time.Time, sessions []Seen) error {
	if sessions == nil {
		sessions = []Seen{}
	}
	b, err := json.Marshal(struct {
		At       int64  `json:"at"`
		Sessions []Seen `json:"sessions"`
	}{at.Unix(), sessions})
	if err != nil {
		return err
	}
	tmp := path + "." + itoa(os.Getpid())
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
