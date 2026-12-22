//go:build ignore

package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

// Generates a crisp 1024x1024 MacSpace icon using only the Go standard library.
func main() {
	const size = 1024
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	cx, cy := float64(size)/2, float64(size)/2
	pad := 96.0
	rad := 196.0
	half := float64(size)/2 - pad

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			dx := math.Abs(fx-cx) - (half - rad)
			dy := math.Abs(fy-cy) - (half - rad)
			out := math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - rad
			if out > 1.0 {
				continue
			}
			alpha := clamp(1.0 - out)
			t := float64(y) / float64(size)
			r := lerp(18, 8, t)
			g := lerp(128, 82, t)
			b := lerp(248, 210, t)

			// Storage ring motif
			dist := math.Hypot(fx-cx, fy-cy)
			ringR := 250.0
			ringW := 52.0
			ringDist := math.Abs(dist - ringR)
			if ringDist < ringW {
				ra := clamp((ringW - ringDist) * 0.9)
				ang := math.Atan2(fy-cy, fx-cx)
				if ang < -math.Pi/2 {
					ang += 2 * math.Pi
				}
				// Highlighted used arc (approx 68%)
				if ang <= -math.Pi/2+2*math.Pi*0.68 {
					r = lerp(r, 255, ra*0.95)
					g = lerp(g, 255, ra*0.95)
					b = lerp(b, 255, ra*0.95)
				} else {
					r = lerp(r, 175, ra*0.35)
					g = lerp(g, 215, ra*0.35)
					b = lerp(b, 255, ra*0.35)
				}
			}

			// Inner subtle dot
			if dist < 56 {
				da := clamp((56 - dist) * 0.8)
				r = lerp(r, 255, da*0.88)
				g = lerp(g, 255, da*0.88)
				b = lerp(b, 255, da*0.88)
			}

			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(clampByte(r)),
				G: uint8(clampByte(g)),
				B: uint8(clampByte(b)),
				A: uint8(clampByte(alpha * 255)),
			})
		}
	}

	out := os.Args[1]
	f, err := os.Create(out)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }
func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
func clampByte(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}
