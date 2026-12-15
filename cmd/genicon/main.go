// genicon gera os ícones do programa (rodar na raiz do projeto): assets/Icon.png (512 px, usado pela janela)
// e assets/Icon.ico (16 a 256 px, embutido no .exe do Windows).
//
//	go run ./cmd/genicon
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

// draw desenha o ícone em n×n pixels, com 4×4 amostras por pixel
// (bordas suaves também nos tamanhos pequenos).
func draw(n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	bg := [3]float64{0x1f, 0x3a, 0x5f}
	white := [3]float64{0xff, 0xff, 0xff}
	red := [3]float64{0xe8, 0x3a, 0x30}
	const ss = 4
	k := 512.0 / float64(n) // desenho feito numa grade de 512
	r := 96.0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var acc [3]float64
			var alpha float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := (float64(x) + (float64(sx)+0.5)/ss) * k
					fy := (float64(y) + (float64(sy)+0.5)/ss) * k
					dx := math.Max(math.Max(r-fx, fx-(512-r)), 0)
					dy := math.Max(math.Max(r-fy, fy-(512-r)), 0)
					if dx*dx+dy*dy > r*r {
						continue
					}
					c := bg
					if fx > 160 && fx < 380 && math.Abs(fy-270) < (380-fx)*0.55 {
						c = white
					}
					if (fx-392)*(fx-392)+(fy-122)*(fy-122) < 52*52 {
						c = red
					}
					for i := range acc {
						acc[i] += c[i]
					}
					alpha++
				}
			}
			if alpha == 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(acc[0] / alpha), G: uint8(acc[1] / alpha), B: uint8(acc[2] / alpha),
				A: uint8(255 * alpha / (ss * ss)),
			})
		}
	}
	return img
}

func encodePNG(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// writeICO grava um .ico com imagens PNG dentro (aceito desde o Windows Vista).
func writeICO(path string, sizes []int) {
	var imgs [][]byte
	for _, s := range sizes {
		imgs = append(imgs, encodePNG(draw(s)))
	}
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		dim := uint8(s)
		if s >= 256 {
			dim = 0 // 0 = 256
		}
		b.Write([]byte{dim, dim, 0, 0})
		binary.Write(&b, binary.LittleEndian, uint16(1))  // planos
		binary.Write(&b, binary.LittleEndian, uint16(32)) // bits por pixel
		binary.Write(&b, binary.LittleEndian, uint32(len(imgs[i])))
		binary.Write(&b, binary.LittleEndian, uint32(offset))
		offset += len(imgs[i])
	}
	for _, d := range imgs {
		b.Write(d)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		panic(err)
	}
}

func main() {
	if err := os.WriteFile("assets/Icon.png", encodePNG(draw(512)), 0o644); err != nil {
		panic(err)
	}
	writeICO("assets/Icon.ico", []int{16, 20, 24, 32, 40, 48, 64, 128, 256})
}
