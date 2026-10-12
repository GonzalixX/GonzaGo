package ui

import (
	"image"
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"
	"github.com/gonzabobillo/gonzago/internal/gamestate"
)

// Territory constants (mirrors scoring.Territory without the import).
const (
	TerritoryNone      = 0
	TerritoryBlack     = 1
	TerritoryWhite     = 2
	TerritoryContested = 3
)

var (
	colBg         = color.RGBA{46, 31, 66, 255}    // #2e1f42 — lighter purple (black stones visible)
	colGrid       = color.RGBA{255, 60, 180, 82}   // magenta grid ~32% opacity
	colHoshi      = color.RGBA{255, 60, 180, 140}  // magenta hoshi dots
	colBlackStone = color.RGBA{15, 10, 22, 255}    // very dark purple-black (flat — used for HUD swatches)
	colWhiteStone = color.RGBA{240, 232, 255, 255} // lavender-white #f0e8ff (flat — used for HUD swatches)
	colDeadMark   = color.RGBA{255, 60, 180, 255}  // neon magenta X
	colLastMove   = color.RGBA{255, 60, 180, 230}  // neon magenta dot (both colors)
	colTerBlack   = color.RGBA{10, 5, 20, 166}     // dark territory dot
	colTerWhite   = color.RGBA{240, 232, 255, 115} // light territory dot

	// Neon Ring stone style: glossy gradient body + colored ring + soft halo.
	colBlackCenter = color.RGBA{36, 23, 51, 255}   // #241733
	colBlackEdge   = color.RGBA{13, 7, 20, 255}    // #0d0714
	colBlackRing   = color.RGBA{255, 60, 180, 255} // #ff3cb4 magenta
	colBlackHalo   = color.RGBA{255, 60, 180, 140} // magenta glow ~55% peak

	colWhiteCenter = color.RGBA{245, 238, 255, 255} // #f5eeff
	colWhiteEdge   = color.RGBA{214, 200, 238, 255} // #d6c8ee
	colWhiteRing   = color.RGBA{78, 227, 255, 255}  // #4ee3ff cyan
	colWhiteHalo   = color.RGBA{78, 227, 255, 140}  // cyan glow ~55% peak
)

// BoardWidget is a custom fyne widget that draws a Go board.
// All exported fields are safe to update before calling Refresh().
type BoardWidget struct {
	widget.BaseWidget
	raster *canvas.Raster

	BoardSize    int
	GetColor     func(x, y int) gamestate.Color
	IsDead       func(x, y int) bool
	TerritoryMap func(x, y int) int // TerritoryBlack / TerritoryWhite / TerritoryContested
	LastMove     *gamestate.Point
	OnTap        func(x, y int)
}

func NewBoardWidget(size int) *BoardWidget {
	b := &BoardWidget{BoardSize: size}
	b.ExtendBaseWidget(b)
	return b
}

// MinSize is intentionally small. Fyne's WASM canvas.SetContent forces the
// canvas itself to grow to at least the content's MinSize (see glCanvas.
// SetContent, which does size.Max(content.MinSize())) — a large fixed
// MinSize here would force the whole game canvas wider than a phone's
// viewport. container.NewBorder always gives the center object (this board)
// all remaining space regardless of MinSize, so this only sets a floor.
func (b *BoardWidget) MinSize() fyne.Size {
	return fyne.NewSize(160, 160)
}

func (b *BoardWidget) CreateRenderer() fyne.WidgetRenderer {
	b.raster = canvas.NewRaster(b.draw)
	return widget.NewSimpleRenderer(b.raster)
}

func (b *BoardWidget) Refresh() {
	if b.raster != nil {
		b.raster.Refresh()
	}
	b.BaseWidget.Refresh()
}

// Tapped maps the tap pixel position to a board coordinate and fires OnTap.
func (b *BoardWidget) Tapped(ev *fyne.PointEvent) {
	if b.OnTap == nil {
		return
	}
	s := b.Size()
	if s.Width <= 0 || s.Height <= 0 {
		return
	}
	eff := s.Width
	if s.Height < eff {
		eff = s.Height
	}
	offX := (s.Width - eff) / 2
	offY := (s.Height - eff) / 2
	margin := eff * 0.05
	step := (eff - 2*margin) / float32(b.BoardSize-1)
	gx := int(math.Round(float64((ev.Position.X - offX - margin) / step)))
	gy := int(math.Round(float64((ev.Position.Y - offY - margin) / step)))
	if gx >= 0 && gx < b.BoardSize && gy >= 0 && gy < b.BoardSize {
		b.OnTap(gx, gy)
	}
}

func (b *BoardWidget) draw(pw, ph int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, pw, ph))

	eff := pw
	if ph < eff {
		eff = ph
	}
	offX := (pw - eff) / 2
	offY := (ph - eff) / 2

	margin := float32(eff) * 0.05
	step := (float32(eff) - 2*margin) / float32(b.BoardSize-1)

	// Background.
	fillRect(img, 0, 0, pw, ph, colBg)

	// Grid lines.
	gridX0 := offX + int(margin)
	gridY0 := offY + int(margin)
	gridX1 := offX + eff - int(margin)
	gridY1 := offY + eff - int(margin)
	for i := 0; i < b.BoardSize; i++ {
		xi := offX + int(margin+float32(i)*step)
		yi := offY + int(margin+float32(i)*step)
		drawLine(img, xi, gridY0, xi, gridY1, colGrid)
		drawLine(img, gridX0, yi, gridX1, yi, colGrid)
	}

	// Star points (hoshi).
	hr := int(step*0.09) + 1
	for _, p := range hoshiPoints(b.BoardSize) {
		cx := offX + int(margin+float32(p[0])*step)
		cy := offY + int(margin+float32(p[1])*step)
		fillCircle(img, cx, cy, hr, colHoshi)
	}

	stoneR := int(step*0.46) + 1
	ringThickness := float64(stoneR) * 0.09
	if ringThickness < 1.5 {
		ringThickness = 1.5
	}
	haloWidth := int(float64(stoneR)*0.35) + 1

	// Territory overlay (scoring phase).
	if b.TerritoryMap != nil && b.GetColor != nil {
		tr := int(step * 0.22)
		for y := 0; y < b.BoardSize; y++ {
			for x := 0; x < b.BoardSize; x++ {
				if b.GetColor(x, y) != gamestate.Empty {
					continue
				}
				cx := offX + int(margin+float32(x)*step)
				cy := offY + int(margin+float32(y)*step)
				switch b.TerritoryMap(x, y) {
				case TerritoryBlack:
					fillCircle(img, cx, cy, tr, colTerBlack)
				case TerritoryWhite:
					fillCircle(img, cx, cy, tr, colTerWhite)
				}
			}
		}
	}

	// Stones and dead markers.
	if b.GetColor != nil {
		for y := 0; y < b.BoardSize; y++ {
			for x := 0; x < b.BoardSize; x++ {
				c := b.GetColor(x, y)
				if c == gamestate.Empty {
					continue
				}
				cx := offX + int(margin+float32(x)*step)
				cy := offY + int(margin+float32(y)*step)
				switch c {
				case gamestate.Black:
					drawHalo(img, cx, cy, stoneR, colBlackHalo, haloWidth)
					fillCircleGradient(img, cx, cy, stoneR, colBlackCenter, colBlackEdge, -0.4, -0.35)
					drawRingAA(img, cx, cy, stoneR, ringThickness, colBlackRing)
				case gamestate.White:
					drawHalo(img, cx, cy, stoneR, colWhiteHalo, haloWidth)
					fillCircleGradient(img, cx, cy, stoneR, colWhiteCenter, colWhiteEdge, -0.4, -0.35)
					drawRingAA(img, cx, cy, stoneR, ringThickness, colWhiteRing)
				}
				if b.IsDead != nil && b.IsDead(x, y) {
					drawX(img, cx, cy, stoneR/2, colDeadMark)
				}
			}
		}
	}

	// Last-move indicator dot — neon magenta glow regardless of stone color.
	if b.LastMove != nil && b.GetColor != nil {
		cx := offX + int(margin+float32(b.LastMove.X)*step)
		cy := offY + int(margin+float32(b.LastMove.Y)*step)
		dotR := stoneR / 4
		drawGlowDot(img, cx, cy, dotR, colLastMove)
	}

	return img
}

// drawGlowDot draws a neon glow dot by layering concentric circles at decreasing opacity.
func drawGlowDot(img *image.RGBA, cx, cy, r int, col color.RGBA) {
	for i := 4; i >= 1; i-- {
		gc := color.RGBA{col.R, col.G, col.B, col.A / uint8(i*2)}
		fillCircle(img, cx, cy, r+i*2, gc)
	}
	fillCircle(img, cx, cy, r, col)
}

func hoshiPoints(size int) [][2]int {
	switch size {
	case 19:
		return [][2]int{
			{3, 3}, {9, 3}, {15, 3},
			{3, 9}, {9, 9}, {15, 9},
			{3, 15}, {9, 15}, {15, 15},
		}
	case 13:
		return [][2]int{{3, 3}, {9, 3}, {6, 6}, {3, 9}, {9, 9}}
	case 9:
		return [][2]int{{2, 2}, {6, 2}, {4, 4}, {2, 6}, {6, 6}}
	default:
		return nil
	}
}
