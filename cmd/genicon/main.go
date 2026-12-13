// genicon gera o Icon.png do programa (go run ./cmd/genicon).
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	const n = 512
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	bg := color.NRGBA{0x1f, 0x3a, 0x5f, 0xff}
	white := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	red := color.NRGBA{0xe8, 0x3a, 0x30, 0xff}
	r := 96.0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			// quadrado de cantos arredondados
			dx := math.Max(math.Max(r-fx, fx-(n-r)), 0)
			dy := math.Max(math.Max(r-fy, fy-(n-r)), 0)
			if dx*dx+dy*dy > r*r {
				continue
			}
			c := bg
			// triângulo "play"
			if fx > 160 && fx < 380 {
				h := (380 - fx) * 0.55
				if math.Abs(fy-270) < h {
					c = white
				}
			}
			// ponto vermelho "ao vivo"
			if (fx-392)*(fx-392)+(fy-122)*(fy-122) < 52*52 {
				c = red
			}
			img.SetNRGBA(x, y, c)
		}
	}
	f, err := os.Create("Icon.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}
