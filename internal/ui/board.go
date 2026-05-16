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
	colBg          = color.RGBA{220, 180, 90, 255}
	colGrid        = color.RGBA{60, 35, 10, 255}
	colBlackStone  = color.RGBA{20, 20, 20, 255}
	colWhiteStone  = color.RGBA{245, 245, 240, 255}
	colWhiteEdge   = color.RGBA{120, 120, 120, 255}
	colDeadMark    = color.RGBA{220, 30, 30, 255}
	colLastBlack   = color.RGBA{255, 255, 255, 200}
	colLastWhite   = color.RGBA{0, 0, 0, 200}
	colTerBlack    = color.RGBA{0, 0, 0, 160}
	colTerWhite    = color.RGBA{255, 255, 255, 160}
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

func (b *BoardWidget) MinSize() fyne.Size {
	return fyne.NewSize(440, 440)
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
		fillCircle(img, cx, cy, hr, colGrid)
	}

	stoneR := int(step*0.46) + 1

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
					fillCircle(img, cx, cy, stoneR, colBlackStone)
					// Subtle highlight.
					fillCircle(img, cx-stoneR/4, cy-stoneR/4, stoneR/5, color.RGBA{90, 90, 90, 120})
				case gamestate.White:
					fillCircle(img, cx, cy, stoneR, colWhiteStone)
					drawCircleOutline(img, cx, cy, stoneR, colWhiteEdge)
				}
				if b.IsDead != nil && b.IsDead(x, y) {
					drawX(img, cx, cy, stoneR/2, colDeadMark)
				}
			}
		}
	}

	// Last-move indicator dot.
	if b.LastMove != nil && b.GetColor != nil {
		cx := offX + int(margin+float32(b.LastMove.X)*step)
		cy := offY + int(margin+float32(b.LastMove.Y)*step)
		dotR := stoneR / 4
		switch b.GetColor(b.LastMove.X, b.LastMove.Y) {
		case gamestate.Black:
			fillCircle(img, cx, cy, dotR, colLastBlack)
		case gamestate.White:
			fillCircle(img, cx, cy, dotR, colLastWhite)
		}
	}

	return img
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
