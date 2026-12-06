package pokemon

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/collect"
)

func TestTheDexHasTheFirst151(t *testing.T) {
	if Name(1) != "bulbasaur" || Name(25) != "pikachu" || Name(151) != "mew" || Name(0) != "" || Name(152) != "" {
		t.Fatalf("%q %q %q", Name(1), Name(25), Name(151))
	}
	if Tag(7) != "#007 squirtle" {
		t.Fatalf("%q", Tag(7))
	}
}

// The numbers zsh's `print -rn KEY | cksum` gives: a session keeps the Pokémon the fzf panel gave it, and a new one
// gets the same in both.
func TestCksumIsPOSIXs(t *testing.T) {
	for in, want := range map[string]uint32{"fx/api": 4275646428, "a": 1220704766} {
		if got := cksum([]byte(in)); got != want {
			t.Fatalf("%q: %d, want %d", in, got, want)
		}
	}
}

func TestASessionGetsAPokemonFromItsNameAndKeepsIt(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	want := int(4275646428%151) + 1
	if got := s.Number("fx", "api"); got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
	b, _ := os.ReadFile(filepath.Join(s.Dir, "pokemon", "fx", "api"))
	if string(b) != itoa(want) {
		t.Fatalf("kept %q", b)
	}
	s.Set("fx", "api", 25)
	if got := s.Number("fx", "api"); got != 25 {
		t.Fatalf("the one chosen from the menu stays: got %d", got)
	}
}

func TestTwoSessionsNeverShareAPokemon(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	first := s.Number("fx", "api")
	s.Set("other", "x/y", first%151+1) // the next one is taken too; its name needs encoding
	if _, err := os.Stat(filepath.Join(s.Dir, "pokemon", "other", "x%2Fy")); err != nil {
		t.Fatal(err)
	}
	// A session whose hash lands on the first one's number moves on past both.
	os.Remove(filepath.Join(s.Dir, "pokemon", "fx", "api"))
	s.Set("fx", "keeper", first)
	if got, want := s.Number("fx", "api"), (first%151+1)%151+1; got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
}

func TestAFileThatHoldsNoNumberIsPickedAgain(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for _, bad := range []string{"0", "152", "x", ""} {
		os.MkdirAll(filepath.Join(s.Dir, "pokemon", "fx"), 0o755)
		os.WriteFile(filepath.Join(s.Dir, "pokemon", "fx", "api"), []byte(bad), 0o644)
		if got := s.Number("fx", "api"); got < 1 || got > 151 {
			t.Fatalf("%q: got %d", bad, got)
		}
	}
}

func TestMood(t *testing.T) {
	for _, c := range []struct {
		state collect.State
		idle  int
		done  bool
		want  Mood
	}{
		{collect.Wait, 0, false, Asks},
		{collect.Wait, 999, true, Asks},
		{collect.Idle, 0, true, Done},
		{collect.Idle, 180, false, Sleeps},
		{collect.Idle, 179, false, Awake},
		{collect.Work, 999, false, Awake},
	} {
		if got := MoodOf(c.state, c.idle, c.done, 180); got != c.want {
			t.Fatalf("%+v: got %q", c, got)
		}
	}
}

func TestSleepAfter(t *testing.T) {
	for in, want := range map[string]int{"": 180, "60": 60, "x": 180, "-1": 180, "0": 0} {
		if got := SleepAfter(in); got != want {
			t.Fatalf("%q: %d", in, got)
		}
	}
}

func TestThePlaceholderLinesNameTheImageAndEachCell(t *testing.T) {
	lines := Placeholder(25)
	if len(lines) != 3 {
		t.Fatal(len(lines))
	}
	want := "\x1b[38;2;0;0;25m" + strings.Repeat("\U0010EEEE̅̅", 0) + "\U0010EEEE̅̅\U0010EEEE̅̍"
	if !strings.HasPrefix(lines[0], want) || !strings.HasSuffix(lines[0], "\x1b[m") {
		t.Fatalf("%q", lines[0])
	}
	if !strings.Contains(lines[2], "\U0010EEEE̎͊") || strings.Count(lines[1], "\U0010EEEE") != 10 {
		t.Fatalf("%q", lines[2])
	}
}

// A sleeping Pokémon's picture is its number plus SleepIDs: past 255, so the id must spread over the color's red,
// green and blue (Kitty reads the 24-bit color as one number), or the terminal finds no picture and the cells stay
// blank.
func TestThePlaceholderColorCarriesIdsPast255(t *testing.T) {
	for id, want := range map[int]string{
		25:             "\x1b[38;2;0;0;25m",
		151 + SleepIDs: "\x1b[38;2;0;1;95m",
		0x0102FF:       "\x1b[38;2;1;2;255m",
	} {
		if got := Placeholder(id)[0]; !strings.HasPrefix(got, want) {
			t.Errorf("id %d: %.20q, want %q", id, got, want)
		}
	}
}

func TestTransmitSendsThePictureInChunksQuietly(t *testing.T) {
	png := []byte(strings.Repeat("x", 4000)) // 5336 base64 characters: two chunks
	seq := Transmit(225, png)
	parts := strings.Split(strings.TrimSuffix(seq, "\x1b\\"), "\x1b\\")
	if len(parts) != 2 {
		t.Fatalf("%d chunks", len(parts))
	}
	b64 := base64.StdEncoding.EncodeToString(png)
	if parts[0] != "\x1b_Ga=T,f=100,t=d,i=225,U=1,c=10,r=3,q=2,m=1;"+b64[:4096] {
		t.Fatalf("%.80q", parts[0])
	}
	if parts[1] != "\x1b_Gq=2,m=0;"+b64[4096:] {
		t.Fatalf("%.80q", parts[1])
	}
	if Transmit(1, nil) != "" {
		t.Fatal("nothing to send")
	}
}

func TestArtReadsWhatWasCut(t *testing.T) {
	dir := t.TempDir()
	a := Art{Dir: dir}
	if _, ok := a.Blocks(7, false); ok {
		t.Fatal("no art yet")
	}
	if a.Cut(7) {
		t.Fatal("not cut yet")
	}
	os.MkdirAll(filepath.Join(dir, "0007"), 0o755)
	os.WriteFile(filepath.Join(dir, "0007", "term.ans"), []byte("a\nb\nc\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "0007", "term-sleep.ans"), []byte("x\ny\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "0007", "term.png"), []byte("png"), 0o644)
	if got, ok := a.Blocks(7, false); !ok || strings.Join(got, "") != "abc" {
		t.Fatalf("%q", got)
	}
	if _, ok := a.Blocks(7, true); ok {
		t.Fatal("two lines are not a sprite")
	}
	if !a.Cut(7) {
		t.Fatal("term.png is there")
	}
	if id, png := a.Picture(7, true); id != 7 || string(png) != "png" {
		t.Fatalf("no sleeping picture: the awake one, got %d %q", id, png)
	}
	os.WriteFile(filepath.Join(dir, "0007", "term-sleep.png"), []byte("zz"), 0o644)
	if id, png := a.Picture(7, true); id != 207 || string(png) != "zz" {
		t.Fatalf("%d %q", id, png)
	}
	if id, png := a.Picture(8, false); id != 0 || png != nil {
		t.Fatal("no picture")
	}
}

func TestTheBallIsTenCellsByThree(t *testing.T) {
	if len(Ball()) != 3 {
		t.Fatal(len(Ball()))
	}
}

// gateway/pokemon.go reads this file for the browser strip.
func TestTheSnapshotIsWhatTheGatewayReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web-sessions.json")
	err := WriteSnapshot(path, time.Unix(1700000000, 0), []Seen{
		{Key: `fx/a"b`, State: collect.Wait, Idle: 5, Done: false, Dex: 25},
		{Key: "fx/c", State: collect.Idle, Idle: 200, Done: true, Dex: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		At       int64 `json:"at"`
		Sessions []struct {
			Key   string `json:"key"`
			State string `json:"state"`
			Idle  int    `json:"idle"`
			Done  bool   `json:"done"`
			Dex   int    `json:"dex"`
		} `json:"sessions"`
	}
	b, _ := os.ReadFile(path)
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.At != 1700000000 || len(got.Sessions) != 2 || got.Sessions[0].Key != `fx/a"b` || got.Sessions[0].State != "wait" ||
		!got.Sessions[1].Done || got.Sessions[1].Dex != 1 || got.Sessions[1].Idle != 200 {
		t.Fatalf("%s", b)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v: the file names every session", st.Mode().Perm())
	}
	if left, _ := filepath.Glob(path + ".*"); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestWithEveryPokemonTakenASessionGetsItsHashs(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for n := 1; n <= Count; n++ {
		s.Set("zoo", "s"+strconv.Itoa(n), n)
	}
	want := int(cksum([]byte("fx/api"))%Count) + 1
	if got := s.Number("fx", "api"); got != want {
		t.Errorf("got %d, want %d", got, want)
	}
}

func TestAnEmptyPictureIsNoPictureAndAOneByteOneIs(t *testing.T) {
	dir := t.TempDir()
	a := Art{Dir: dir}
	os.MkdirAll(filepath.Join(dir, "0007"), 0o755)
	os.WriteFile(filepath.Join(dir, "0007", "term.png"), nil, 0o644)
	if id, _ := a.Picture(7, false); id != 0 || a.Cut(7) {
		t.Error("an empty term.png (a cut that was interrupted) is not a picture")
	}
	os.WriteFile(filepath.Join(dir, "0007", "term.png"), []byte("p"), 0o644)
	os.WriteFile(filepath.Join(dir, "0007", "term-sleep.png"), nil, 0o644)
	if id, png := a.Picture(7, true); id != 7 || string(png) != "p" || !a.Cut(7) {
		t.Errorf("an empty sleeping picture: the awake one, got %d %q", id, png)
	}
	os.WriteFile(filepath.Join(dir, "0007", "term-sleep.png"), []byte("z"), 0o644)
	if id, png := a.Picture(7, true); id != 207 || string(png) != "z" {
		t.Errorf("got %d %q", id, png)
	}
}

func TestAPictureOfOneChunkSaysNoMoreFollows(t *testing.T) {
	if got, want := Transmit(7, []byte("png")), "\x1b_Ga=T,f=100,t=d,i=7,U=1,c=10,r=3,q=2,m=0;cG5n\x1b\\"; got != want {
		t.Errorf("%q", got)
	}
}

func TestASleepingPictureAloneIsNotACutPokemon(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "0007"), 0o755)
	os.WriteFile(filepath.Join(dir, "0007", "term-sleep.png"), []byte("z"), 0o644)
	if (Art{Dir: dir}).Cut(7) {
		t.Fatal("the awake picture is the one every card needs")
	}
}
