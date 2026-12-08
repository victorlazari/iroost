package mascots

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
)

const (
	// GridW and GridH are the pixel dimensions of each mascot sprite frame.
	// 20x12 downsamples 2:1 to 10x6 half-blocks (10 terminal cells x 3 lines) and upscales 11x to 220x132 inside 240x144 Kitty PNGs.
	GridW = 20
	GridH = 12

	Cells = 10
	Lines = 3

	pictureW = 240
	pictureH = 144
	scaleK   = 11
)

// Milestone represents an unlocked badge earned by petting or completing tasks.
type Milestone int

const (
	MilestoneNone  Milestone = iota
	MilestoneStar            // 10+ pets or tasks
	MilestoneGem             // 25+ tasks
	MilestoneCrown           // 50+ tasks
)

// MilestoneFor returns the highest milestone unlocked for pets and completed tasks.
func MilestoneFor(pets, tasks int) Milestone {
	switch {
	case tasks >= 50:
		return MilestoneCrown
	case tasks >= 25:
		return MilestoneGem
	case tasks >= 10 || pets >= 10:
		return MilestoneStar
	default:
		return MilestoneNone
	}
}

// MilestoneMark returns the compact badge symbol for text mode.
func MilestoneMark(m Milestone) string {
	switch m {
	case MilestoneCrown:
		return "♛"
	case MilestoneGem:
		return "♦"
	case MilestoneStar:
		return "★"
	default:
		return ""
	}
}

// Grid is a 20x12 RGBA pixel sprite frame.
type Grid [GridH][GridW]color.NRGBA

// RenderOpts controls which state, animation frame, wait intensity, hover perk, and milestone badge are drawn.
type RenderOpts struct {
	State     State
	Frame     int       // 0 or 1 (animated across ticks; 0 when motion is off)
	WaitLevel int       // 1..3 for progressive waiting cue
	Perk      bool      // pointer hover perk
	Milestone Milestone // unlocked crown/gem/star
}

// Render builds the 20x12 pixel grid for a character in pack under opts.
func Render(p *Pack, c Character, opts RenderOpts) Grid {
	frame := opts.Frame & 1
	if len(c.Frames) > 0 {
		if g, ok := renderCustomFrames(c, opts.State, frame); ok {
			applyOverlays(&g, p.ID, opts)
			return g
		}
	}
	var g Grid
	pal := parsePalette(c.Palette)
	if body := p.Templates[c.Body]; len(body) > 0 {
		stampTemplate(&g, body, pal)
	}
	if pat := p.Templates[c.Pattern]; len(pat) > 0 {
		stampTemplate(&g, pat, pal)
	}
	if det := p.Templates[c.Detail]; len(det) > 0 {
		stampTemplate(&g, det, pal)
	}
	applyStateTransform(&g, p.ID, opts, pal)
	applyOverlays(&g, p.ID, opts)
	return g
}

func renderCustomFrames(c Character, st State, frame int) (Grid, bool) {
	rowsList := c.Frames[string(st)]
	if len(rowsList) == 0 {
		rowsList = c.Frames[string(StateWork)]
	}
	if len(rowsList) == 0 {
		return Grid{}, false
	}
	rows := rowsList[frame%len(rowsList)]
	var g Grid
	stampTemplate(&g, rows, parsePalette(c.Palette))
	return g, true
}

func stampTemplate(g *Grid, rows []string, pal map[byte]color.NRGBA) {
	for y := 0; y < GridH && y < len(rows); y++ {
		line := rows[y]
		for x := 0; x < GridW && x < len(line); x++ {
			ch := line[x]
			if ch == '.' || ch == ' ' {
				continue
			}
			if col, ok := pal[ch]; ok && col.A > 0 {
				g[y][x] = col
			}
		}
	}
}

func parsePalette(p Palette) map[byte]color.NRGBA {
	warm := p.Warm
	if warm == "" {
		warm = "#ffd166"
	}
	return map[byte]color.NRGBA{
		'p': hexColor(p.Primary, color.NRGBA{100, 180, 240, 255}),
		's': hexColor(p.Secondary, color.NRGBA{230, 230, 245, 255}),
		'a': hexColor(p.Accent, color.NRGBA{246, 189, 96, 255}),
		'o': hexColor(p.Outline, color.NRGBA{40, 44, 62, 255}),
		'e': hexColor(p.Eye, color.NRGBA{20, 22, 34, 255}),
		'h': hexColor(p.Highlight, color.NRGBA{255, 255, 255, 255}),
		'w': hexColor(warm, color.NRGBA{255, 209, 102, 255}),
	}
}

func hexColor(s string, fallback color.NRGBA) color.NRGBA {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return fallback
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return fallback
	}
	return color.NRGBA{uint8(v >> 16), uint8((v >> 8) & 0xFF), uint8(v & 0xFF), 255}
}

func shiftGrid(g Grid, dx, dy int) Grid {
	var out Grid
	for y := range GridH {
		for x := range GridW {
			nx, ny := x+dx, y+dy
			if nx >= 0 && nx < GridW && ny >= 0 && ny < GridH {
				out[ny][nx] = g[y][x]
			}
		}
	}
	return out
}

func tintGrid(g *Grid, mul float64) {
	for y := range GridH {
		for x := range GridW {
			c := g[y][x]
			if c.A == 0 {
				continue
			}
			c.R = uint8(min(255, int(float64(c.R)*mul)))
			c.G = uint8(min(255, int(float64(c.G)*mul)))
			c.B = uint8(min(255, int(float64(c.B)*mul)))
			g[y][x] = c
		}
	}
}

func applyStateTransform(g *Grid, packID string, opts RenderOpts, pal map[byte]color.NRGBA) {
	f := opts.Frame & 1
	switch opts.State {
	case StateWork:
		if f == 1 {
			*g = shiftGrid(*g, 0, -1)
			setPx(g, 1, 2, color.NRGBA{110, 231, 240, 255})
			setPx(g, 18, 3, color.NRGBA{255, 214, 102, 255})
		}
	case StateWait:
		if f == 1 {
			*g = shiftGrid(*g, 0, -1)
		}
	case StateIdle:
		tintGrid(g, 0.78)
		if f == 1 {
			*g = shiftGrid(*g, 0, 1)
		}
		// Close eyes by softening eye pixels when sleeping.
		eyeCol := pal['e']
		soft := pal['o']
		for y := range GridH {
			for x := range GridW {
				if g[y][x] == eyeCol {
					g[y][x] = soft
				}
			}
		}
	case StateReact:
		if f == 1 {
			if packID == "space" {
				*g = shiftGrid(*g, 1, -1)
			} else if packID == "plants" {
				*g = shiftGrid(*g, 1, 0)
			} else {
				*g = shiftGrid(*g, 0, -1)
			}
		}
	case StateCelebrate:
		if f == 1 {
			*g = shiftGrid(*g, 0, -1)
		}
	case StateSad:
		tintGrid(g, 0.80)
		*g = shiftGrid(*g, 0, 1)
	}
	if opts.Perk && opts.State != StateIdle && opts.State != StateSad {
		*g = shiftGrid(*g, 0, -1)
		setPx(g, 17, 1, color.NRGBA{255, 255, 255, 255})
	}
}

func applyOverlays(g *Grid, packID string, opts RenderOpts) {
	f := opts.Frame & 1
	switch opts.State {
	case StateIdle:
		z1 := color.NRGBA{170, 200, 255, 255}
		z2 := color.NRGBA{130, 165, 235, 255}
		dx, dy := 16, 1+f
		setPx(g, dx, dy, z1)
		setPx(g, dx+1, dy, z1)
		setPx(g, dx+1, dy+1, z1)
		setPx(g, dx, dy+2, z1)
		setPx(g, dx+1, dy+2, z1)
		if f == 0 {
			setPx(g, 18, 0, z2)
		}
	case StateWait:
		lvl := max(1, min(3, opts.WaitLevel))
		qCol := color.NRGBA{255, 209, 102, 255}
		if lvl == 2 {
			qCol = color.NRGBA{255, 160, 64, 255}
		} else if lvl >= 3 {
			qCol = color.NRGBA{255, 92, 92, 255}
		}
		y0 := 0 + f
		// Draw '?' on right side
		setPx(g, 16, y0, qCol)
		setPx(g, 17, y0, qCol)
		setPx(g, 18, y0+1, qCol)
		setPx(g, 17, y0+2, qCol)
		setPx(g, 17, y0+4, qCol)
		if lvl >= 2 {
			// Add '!' next to '?'
			setPx(g, 19, y0, qCol)
			setPx(g, 19, y0+1, qCol)
			setPx(g, 19, y0+2, qCol)
			setPx(g, 19, y0+4, qCol)
		}
	case StateReact:
		drawReaction(g, packID, f)
	case StateCelebrate:
		c1 := color.NRGBA{255, 215, 0, 255}
		c2 := color.NRGBA{80, 240, 200, 255}
		c3 := color.NRGBA{255, 110, 180, 255}
		if f == 0 {
			setPx(g, 1, 1, c1)
			setPx(g, 3, 0, c2)
			setPx(g, 16, 0, c3)
			setPx(g, 18, 2, c1)
			setPx(g, 2, 4, c3)
			setPx(g, 17, 4, c2)
		} else {
			setPx(g, 2, 0, c2)
			setPx(g, 0, 2, c3)
			setPx(g, 17, 1, c1)
			setPx(g, 19, 0, c2)
			setPx(g, 1, 5, c1)
			setPx(g, 18, 5, c3)
		}
	case StateSad:
		tear := color.NRGBA{100, 190, 255, 255}
		setPx(g, 15, 5+f, tear)
		setPx(g, 15, 6+f, tear)
	}
	drawMilestone(g, opts.Milestone)
}

func drawReaction(g *Grid, packID string, f int) {
	switch packID {
	case "birds":
		// Music note
		note := color.NRGBA{100, 240, 255, 255}
		y := 1 - f
		setPx(g, 17, y, note)
		setPx(g, 18, y, note)
		setPx(g, 17, y+1, note)
		setPx(g, 17, y+2, note)
		setPx(g, 16, y+2, note)
		setPx(g, 16, y+3, note)
		setPx(g, 17, y+3, note)
	case "cats":
		// Pink hearts
		heart := color.NRGBA{255, 100, 150, 255}
		y := 1 - f
		setPx(g, 15, y, heart)
		setPx(g, 17, y, heart)
		setPx(g, 15, y+1, heart)
		setPx(g, 16, y+1, heart)
		setPx(g, 17, y+1, heart)
		setPx(g, 16, y+2, heart)
	case "plants":
		// Floating flower petals
		petal := color.NRGBA{255, 170, 220, 255}
		center := color.NRGBA{255, 230, 90, 255}
		y := 1 + f
		setPx(g, 17, y, petal)
		setPx(g, 16, y+1, petal)
		setPx(g, 18, y+1, petal)
		setPx(g, 17, y+2, petal)
		setPx(g, 17, y+1, center)
	case "weather":
		// Pixel rainbow arc across top
		cols := []color.NRGBA{
			{255, 90, 95, 255},
			{255, 202, 58, 255},
			{138, 201, 38, 255},
			{25, 130, 196, 255},
		}
		for i, c := range cols {
			for x := 3 + i; x <= 16-i; x++ {
				if (x+f)%2 == 0 || i < 3 {
					setPx(g, x, i, c)
				}
			}
		}
	case "monsters":
		// Big white toothy grin + spark
		tooth := color.NRGBA{255, 255, 255, 255}
		spark := color.NRGBA{255, 230, 80, 255}
		for x := 7; x <= 12; x++ {
			setPx(g, x, 7, tooth)
		}
		setPx(g, 16, 1+f, spark)
		setPx(g, 17, 0+f, spark)
		setPx(g, 18, 1+f, spark)
	case "ocean":
		// Rising bubbles
		bub := color.NRGBA{180, 245, 255, 255}
		y := 2 - f
		setPx(g, 16, y+2, bub)
		setPx(g, 17, y, bub)
		setPx(g, 18, y, bub)
		setPx(g, 17, y+1, bub)
		setPx(g, 18, y+1, bub)
	case "space":
		// A comet crossing the corner
		head, tail := color.NRGBA{255, 255, 255, 255}, color.NRGBA{140, 200, 255, 255}
		setPx(g, 19-f, 0, tail)
		setPx(g, 18-f, 1, tail)
		setPx(g, 17-f, 2, tail)
		setPx(g, 16-f, 3, head)
	default: // custom packs
		star := color.NRGBA{255, 235, 110, 255}
		y := 1 - f
		setPx(g, 17, y, star)
		setPx(g, 16, y+1, star)
		setPx(g, 17, y+1, color.NRGBA{255, 255, 255, 255})
		setPx(g, 18, y+1, star)
		setPx(g, 17, y+2, star)
	}
}

func drawMilestone(g *Grid, m Milestone) {
	switch m {
	case MilestoneCrown:
		gold := color.NRGBA{255, 215, 0, 255}
		ruby := color.NRGBA{235, 60, 80, 255}
		setPx(g, 0, 0, gold)
		setPx(g, 2, 0, gold)
		setPx(g, 4, 0, gold)
		setPx(g, 0, 1, gold)
		setPx(g, 1, 1, gold)
		setPx(g, 2, 1, ruby)
		setPx(g, 3, 1, gold)
		setPx(g, 4, 1, gold)
	case MilestoneGem:
		gem := color.NRGBA{90, 235, 255, 255}
		hi := color.NRGBA{230, 255, 255, 255}
		setPx(g, 1, 0, gem)
		setPx(g, 0, 1, gem)
		setPx(g, 1, 1, hi)
		setPx(g, 2, 1, gem)
		setPx(g, 1, 2, gem)
	case MilestoneStar:
		star := color.NRGBA{255, 220, 90, 255}
		setPx(g, 1, 0, star)
		setPx(g, 0, 1, star)
		setPx(g, 1, 1, star)
		setPx(g, 2, 1, star)
		setPx(g, 1, 2, star)
	}
}

func setPx(g *Grid, x, y int, c color.NRGBA) {
	if x >= 0 && x < GridW && y >= 0 && y < GridH {
		g[y][x] = c
	}
}

// downsample converts 20x12 into 10x6 by averaging opaque 2x2 pixel blocks.
func downsample(g Grid) [6][10]color.NRGBA {
	var out [6][10]color.NRGBA
	for cy := range 6 {
		for cx := range 10 {
			var r, gr, b, count float64
			for dy := range 2 {
				for dx := range 2 {
					c := g[cy*2+dy][cx*2+dx]
					if c.A >= 128 {
						r += float64(c.R)
						gr += float64(c.G)
						b += float64(c.B)
						count++
					}
				}
			}
			if count > 0 {
				out[cy][cx] = color.NRGBA{
					R: uint8(math.Round(r / count)),
					G: uint8(math.Round(gr / count)),
					B: uint8(math.Round(b / count)),
					A: 255,
				}
			}
		}
	}
	return out
}

// Blocks converts a 20x12 sprite grid into 3 lines of 10-cell 24-bit ANSI half-blocks.
func Blocks(g Grid) []string {
	ds := downsample(g)
	lines := make([]string, Lines)
	for row := range Lines {
		var out strings.Builder
		y := row * 2
		for x := range Cells {
			t, b := ds[y][x], ds[y+1][x]
			switch top, bottom := t.A >= 128, b.A >= 128; {
			case top && bottom:
				fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", t.R, t.G, t.B, b.R, b.G, b.B)
			case top:
				fmt.Fprintf(&out, "\x1b[0m\x1b[38;2;%d;%d;%dm▀", t.R, t.G, t.B)
			case bottom:
				fmt.Fprintf(&out, "\x1b[0m\x1b[38;2;%d;%d;%dm▄", b.R, b.G, b.B)
			default:
				out.WriteString("\x1b[0m ")
			}
		}
		out.WriteString("\x1b[0m")
		lines[row] = out.String()
	}
	return lines
}

// BlocksFull is Blocks at the sprite's own resolution, for a preview: every pixel its own cell column and two pixel
// rows to a line, so neighbours keep their colours instead of averaging into one. Pixels stay square (a cell is twice
// as tall as it is wide).
func BlocksFull(g Grid) []string {
	lines := make([]string, GridH/2)
	for row := range lines {
		var out strings.Builder
		for x := range GridW {
			t, b := g[row*2][x], g[row*2+1][x]
			switch top, bottom := t.A >= 128, b.A >= 128; {
			case top && bottom:
				fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", t.R, t.G, t.B, b.R, b.G, b.B)
			case top:
				fmt.Fprintf(&out, "\x1b[0m\x1b[38;2;%d;%d;%dm▀", t.R, t.G, t.B)
			case bottom:
				fmt.Fprintf(&out, "\x1b[0m\x1b[38;2;%d;%d;%dm▄", b.R, b.G, b.B)
			default:
				out.WriteString("\x1b[0m ")
			}
		}
		out.WriteString("\x1b[0m")
		lines[row] = out.String()
	}
	return lines
}

// PNG encodes a 20x12 sprite grid as a crisp 240x144 transparent PNG for Kitty graphics.
func PNG(g Grid) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, pictureW, pictureH))
	ox := (pictureW - GridW*scaleK) / 2
	oy := pictureH - GridH*scaleK
	for sy := range GridH {
		for sx := range GridW {
			c := g[sy][sx]
			if c.A == 0 {
				continue
			}
			for dy := range scaleK {
				for dx := range scaleK {
					img.SetNRGBA(ox+sx*scaleK+dx, oy+sy*scaleK+dy, c)
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// ImageID returns a unique 24-bit Kitty graphics image ID for a theme pack character and look slot (RenderOpts.Slot).
// Bit 23 is set, which keeps every ID clear of Pokémon's (1..551): theme 6 bits, character 9 bits, slot 8 bits.
// The three bytes are what a card's placeholder cells carry as their colour, so an ID never needs a fourth.
func ImageID(themeIdx, charID, slot int) int {
	return 0x800000 | (themeIdx&0x3F)<<17 | (charID&0x1FF)<<8 | slot&0xFF
}
