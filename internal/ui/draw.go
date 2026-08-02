package ui

import (
	"image"
	"image/color"
	"math"
)

// blend alpha-composites c over the existing pixel using straight-alpha math
// and writes back a fully opaque result. image.RGBA stores premultiplied
// color.RGBA values internally; writing a straight-alpha color (R/G/B not
// scaled by A) directly via SetRGBA corrupts anything with partial alpha
// (e.g. a magenta grid line at 32% opacity round-trips as a dull olive
// green). Compositing here and always writing A=255 sidesteps that entirely.
func blend(img *image.RGBA, x, y int, c color.RGBA) {
	if !(image.Pt(x, y).In(img.Bounds())) {
		return
	}
	if c.A == 0 {
		return
	}
	if c.A == 255 {
		img.SetRGBA(x, y, c)
		return
	}
	dst := img.RGBAAt(x, y)
	a := float64(c.A) / 255
	r := float64(c.R)*a + float64(dst.R)*(1-a)
	g := float64(c.G)*a + float64(dst.G)*(1-a)
	bl := float64(c.B)*a + float64(dst.B)*(1-a)
	img.SetRGBA(x, y, color.RGBA{uint8(r + 0.5), uint8(g + 0.5), uint8(bl + 0.5), 255})
}

// coverageAlpha returns 1 for points well inside radius r, 0 well outside,
// and a linear falloff across a ~1px band at the edge — cheap edge
// anti-aliasing for filled/stroked circles.
func coverageAlpha(dist, r float64) float64 {
	if dist <= r-0.5 {
		return 1
	}
	if dist >= r+0.5 {
		return 0
	}
	return r + 0.5 - dist
}

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return color.RGBA{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t + 0.5),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t + 0.5),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t + 0.5),
		A: uint8(float64(a.A) + (float64(b.A)-float64(a.A))*t + 0.5),
	}
}

func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	b := img.Bounds()
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			if image.Pt(px, py).In(b) {
				blend(img, px, py, c)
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
	for {
		blend(img, x0, y0, c)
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
	rf := float64(r)
	for y := cy - r - 1; y <= cy+r+1; y++ {
		for x := cx - r - 1; x <= cx+r+1; x++ {
			dx, dy := float64(x-cx), float64(y-cy)
			dist := math.Sqrt(dx*dx + dy*dy)
			a := coverageAlpha(dist, rf)
			if a <= 0 {
				continue
			}
			pc := c
			pc.A = uint8(float64(c.A) * a)
			blend(img, x, y, pc)
		}
	}
}

// fillCircleGradient fills a circle with a radial gradient from centerCol to
// edgeCol. lightDX/lightDY (roughly -1..1, as a fraction of r) offset the
// gradient's bright spot to fake a light source, giving the stone a glossy,
// three-dimensional look instead of a flat disc.
func fillCircleGradient(img *image.RGBA, cx, cy, r int, centerCol, edgeCol color.RGBA, lightDX, lightDY float64) {
	rf := float64(r)
	lcx := float64(cx) + lightDX*rf
	lcy := float64(cy) + lightDY*rf
	maxDist := rf * 1.35
	for y := cy - r - 1; y <= cy+r+1; y++ {
		for x := cx - r - 1; x <= cx+r+1; x++ {
			dx, dy := float64(x-cx), float64(y-cy)
			dist := math.Sqrt(dx*dx + dy*dy)
			a := coverageAlpha(dist, rf)
			if a <= 0 {
				continue
			}
			gx, gy := float64(x)-lcx, float64(y)-lcy
			t := math.Sqrt(gx*gx+gy*gy) / maxDist
			pc := lerpColor(centerCol, edgeCol, t)
			pc.A = uint8(float64(pc.A) * a)
			blend(img, x, y, pc)
		}
	}
}

// drawRingAA strokes a circle of the given thickness with anti-aliased edges.
func drawRingAA(img *image.RGBA, cx, cy, r int, thickness float64, c color.RGBA) {
	rf := float64(r)
	outer := rf + thickness/2
	inner := rf - thickness/2
	span := int(math.Ceil(outer)) + 1
	for y := cy - span; y <= cy+span; y++ {
		for x := cx - span; x <= cx+span; x++ {
			dx, dy := float64(x-cx), float64(y-cy)
			dist := math.Sqrt(dx*dx + dy*dy)
			outA := coverageAlpha(dist, outer)
			inA := 1 - coverageAlpha(dist, inner)
			a := outA * inA
			if a <= 0 {
				continue
			}
			pc := c
			pc.A = uint8(float64(c.A) * a)
			blend(img, x, y, pc)
		}
	}
}

// drawHalo paints a soft glow ring just outside radius r by layering
// translucent circles of increasing size and decreasing opacity.
func drawHalo(img *image.RGBA, cx, cy, r int, c color.RGBA, width int) {
	for i := width; i >= 1; i-- {
		t := float64(i) / float64(width)
		hc := c
		hc.A = uint8(float64(c.A) * (1 - t) * (1 - t))
		if hc.A == 0 {
			continue
		}
		fillCircle(img, cx, cy, r+i, hc)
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
