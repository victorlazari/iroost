//go:build ignore

// Run from the repository root with go run docs/mascots/generate.go.
package main

import (
	"github.com/victorlazari/iroost/internal/mascots"
	"image"
	"image/png"
	"os"
)

func main() {
	r := mascots.Default()
	for _, id := range r.IDs() {
		p := r.Pack(id)
		img := image.NewNRGBA(image.Rect(0, 0, 160, 12*len(p.Characters)))
		for i, c := range p.Characters {
			for j, state := range []mascots.State{mascots.StateWork, mascots.StateWait, mascots.StateIdle, mascots.StateReact} {
				for frame := range 2 {
					grid := mascots.Render(p, c, mascots.RenderOpts{State: state, Frame: frame, WaitLevel: 2})
					for y, row := range grid {
						for x, v := range row {
							img.SetNRGBA((j*2+frame)*20+x, i*12+y, v)
						}
					}
				}
			}
		}
		f, e := os.Create("docs/mascots/" + id + ".png")
		if e != nil {
			panic(e)
		}
		if e = png.Encode(f, img); e != nil {
			panic(e)
		}
		if e = f.Close(); e != nil {
			panic(e)
		}
	}
}
