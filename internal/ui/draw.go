package ui

import (
	"image"
	"image/color"
	"math"
)

func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	b := img.Bounds()
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			if image.Pt(px, py).In(b) {
				img.SetRGBA(px, py, c)
			}
		}
	}
}

// drawLine uses Bresenham's algorithm.
func drawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx := iabs(x1 - x0)
	dy := -iabs(y1 - y0)
	sx, sy := isign(x1-x0), isign(y1-y0)
	err := dx + dy
	b := img.Bounds()
	for {
		if image.Pt(x0, y0).In(b) {
			img.SetRGBA(x0, y0, c)
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func fillCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	b := img.Bounds()
	r2 := float64(r * r)
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			if !image.Pt(x, y).In(b) {
				continue
			}
			dx, dy := float64(x-cx), float64(y-cy)
			if dx*dx+dy*dy <= r2 {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func drawCircleOutline(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	b := img.Bounds()
	for deg := 0; deg < 360; deg++ {
		rad := float64(deg) * math.Pi / 180
		x := cx + int(math.Round(float64(r)*math.Cos(rad)))
		y := cy + int(math.Round(float64(r)*math.Sin(rad)))
		if image.Pt(x, y).In(b) {
			img.SetRGBA(x, y, c)
		}
	}
}

// drawX renders a dead-stone marker (red cross) of half-size s.
func drawX(img *image.RGBA, cx, cy, s int, c color.RGBA) {
	drawLine(img, cx-s, cy-s, cx+s, cy+s, c)
	drawLine(img, cx+s, cy-s, cx-s, cy+s, c)
	drawLine(img, cx-s+1, cy-s, cx+s+1, cy+s, c)
	drawLine(img, cx+s, cy-s+1, cx-s, cy+s+1, c)
}

func iabs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func isign(x int) int {
	if x > 0 {
		return 1
	}
	if x < 0 {
		return -1
	}
	return 0
}
