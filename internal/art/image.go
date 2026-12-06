package art

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"math"
	"strings"
)

// region is the w by h pixels of img at (x, y) as a picture of its own; what lies outside img is clear.
func region(img image.Image, x, y, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	b := img.Bounds()
	for dy := range h {
		for dx := range w {
			if p := image.Pt(b.Min.X+x+dx, b.Min.Y+y+dy); p.In(b) {
				out.Set(dx, dy, img.At(p.X, p.Y))
			}
		}
	}
	return out
}

// visible is the smallest box holding every pixel of the pictures whose alpha is at least min; empty when none is.
func visible(min uint8, imgs ...*image.NRGBA) image.Rectangle {
	var box image.Rectangle
	for _, img := range imgs {
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				if img.NRGBAAt(x, y).A >= min {
					box = box.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
	}
	return box
}

// trim is img without its clear border; false when all of it is clear.
func trim(img *image.NRGBA) (*image.NRGBA, bool) {
	box := visible(1, img)
	return region(img, box.Min.X, box.Min.Y, box.Dx(), box.Dy()), !box.Empty()
}

// enlarge is img with every pixel k by k: crisp, as pixel art wants it.
func enlarge(img *image.NRGBA, k int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, img.Rect.Dx()*k, img.Rect.Dy()*k))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			out.SetNRGBA(x, y, img.NRGBAAt(x/k, y/k))
		}
	}
	return out
}

// place is a w by h clear picture with img on it at (x, y).
func place(img *image.NRGBA, w, h, x, y int) *image.NRGBA { return region(img, -x, -y, w, h) }

// span is how much of source pixel i the destination pixel d covers, when n source pixels become m.
func span(d, i, n, m int) float64 {
	lo, hi := float64(d)*float64(n)/float64(m), float64(d+1)*float64(n)/float64(m)
	return math.Max(0, math.Min(hi, float64(i+1))-math.Max(lo, float64(i)))
}

// resize is img at w by h, each pixel the average of what it covers; a clear pixel adds no color to it.
func resize(img *image.NRGBA, w, h int) *image.NRGBA {
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for dy := range h {
		for dx := range w {
			var r, g, b, a, area float64
			for sy := dy * sh / h; sy < sh && sy*h < (dy+1)*sh; sy++ {
				for sx := dx * sw / w; sx < sw && sx*w < (dx+1)*sw; sx++ {
					c, part := img.NRGBAAt(sx, sy), span(dx, sx, sw, w)*span(dy, sy, sh, h)
					alpha := float64(c.A) * part
					r, g, b, a, area = r+float64(c.R)*alpha, g+float64(c.G)*alpha, b+float64(c.B)*alpha, a+alpha, area+part
				}
			}
			if a > 0 {
				out.SetNRGBA(dx, dy, color.NRGBA{round(r / a), round(g / a), round(b / a), round(a / area)})
			}
		}
	}
	return out
}

func round(v float64) uint8 { return uint8(math.Floor(v + 0.5)) }

// A card's sprite: ten columns by three lines of half blocks, so six pixels tall.
const (
	cellsWide  = 10
	pixelsTall = 6
)

// fit is img as large as it goes inside 10x6 pixels with its shape kept, in the middle of them.
func fit(img *image.NRGBA) *image.NRGBA {
	sw, sh := float64(img.Rect.Dx()), float64(img.Rect.Dy())
	k := math.Min(cellsWide/sw, pixelsTall/sh)
	w := min(max(int(math.Floor(sw*k+0.5)), 1), cellsWide)
	h := min(max(int(math.Floor(sh*k+0.5)), 1), pixelsTall)
	return place(resize(img, w, h), cellsWide, pixelsTall, (cellsWide-w)/2, (pixelsTall-h)/2)
}

// blocks is a 10x6 picture as three lines of half blocks: a cell's upper pixel is its foreground, its lower its
// background; a pixel less than half opaque does not show.
func blocks(img *image.NRGBA) string {
	var out strings.Builder
	for y := 0; y < pixelsTall; y += 2 {
		for x := range cellsWide {
			t, b := img.NRGBAAt(x, y), img.NRGBAAt(x, y+1)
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
		out.WriteString("\x1b[0m\n")
	}
	return out.String()
}

// The picture a terminal draws over a card: ten cells by three, a cell about twice as tall as it is wide.
const (
	pictureW, pictureH = 240, 144
	spriteW, spriteH   = 220, 132
)

// picture is a sprite on a 240x144 clear picture, enlarged by a whole number (crisp pixels) and standing at the
// bottom, in the middle.
func picture(sprite *image.NRGBA) *image.NRGBA {
	k := max(min(spriteH/sprite.Rect.Dy(), spriteW/sprite.Rect.Dx()), 1)
	big := enlarge(sprite, k)
	return place(big, pictureW, pictureH, (pictureW-big.Rect.Dx())/2, pictureH-big.Rect.Dy())
}

// paletted is img as a GIF frame holds it: at most 256 colors, the first of them clear, and a pixel either shown
// or not (less than half opaque: not). A picture with more colors than that loses their last bits until it fits.
func paletted(img *image.NRGBA) *image.Paletted {
	for drop := uint(0); ; drop++ {
		pal := color.Palette{color.NRGBA{}}
		index := map[color.NRGBA]uint8{}
		out := image.NewPaletted(img.Rect, nil)
		fits := true
		for i := 0; i < len(img.Pix) && fits; i += 4 {
			c := color.NRGBA{img.Pix[i] >> drop << drop, img.Pix[i+1] >> drop << drop, img.Pix[i+2] >> drop << drop, 255}
			if img.Pix[i+3] < 128 {
				continue // index 0: clear
			}
			n, known := index[c]
			if !known {
				if fits = len(pal) < 256; !fits {
					break
				}
				n = uint8(len(pal))
				index[c], pal = n, append(pal, c)
			}
			out.Pix[i/4] = n
		}
		if fits {
			out.Palette = pal
			return out
		}
	}
}

// animation is one row of a sheet as a looping GIF at twice the size: a frame per duration (sixtieths of a second),
// each cleared before the next. box is what shows of all its frames together.
func animation(sheet image.Image, a anim, row int) (g *gif.GIF, box image.Rectangle, err error) {
	rows := sheet.Bounds().Dy() / a.fh
	if rows < 1 {
		return nil, box, fmt.Errorf("the %s sheet is shorter than a frame", a.sheet)
	}
	row = min(row, rows-1) // a sheet with fewer rows than asked for: its last one
	g = &gif.GIF{Config: image.Config{Width: a.fw * 2, Height: a.fh * 2}}
	var frames []*image.NRGBA
	for i, d := range a.durations {
		f := enlarge(region(sheet, i*a.fw, row*a.fh, a.fw, a.fh), 2)
		frames = append(frames, f)
		g.Image = append(g.Image, paletted(f))
		g.Delay = append(g.Delay, d*100/60)
		g.Disposal = append(g.Disposal, gif.DisposalBackground)
	}
	return g, visible(128, frames...), nil
}
