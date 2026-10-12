package ui

import (
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/gonzabobillo/gonzago/internal/gamestate"
)

// TestBoardRender renders a 9x9 board with stones to a PNG file and verifies
// that key pixels have the expected colors (board bg, black stone, white stone).
func TestBoardRender(t *testing.T) {
	// Build a board with a few stones.
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	board.PlaceStone(gamestate.Point{X: 4, Y: 4}, gamestate.Black, false) // center black
	board.PlaceStone(gamestate.Point{X: 2, Y: 2}, gamestate.White, false) // near top-left white
	board.PlaceStone(gamestate.Point{X: 6, Y: 6}, gamestate.Black, false)

	w := NewBoardWidget(9)
	w.GetColor = func(x, y int) gamestate.Color {
		return board.At(gamestate.Point{X: x, Y: y})
	}
	lm := gamestate.Point{X: 4, Y: 4}
	w.LastMove = &lm

	// Render at 540x540 pixels.
	img := w.draw(540, 540)
	rgba := img.(*image.RGBA)

	// Save for visual inspection.
	f, err := os.Create("testdata_board.png")
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, rgba)
	f.Close()
	t.Logf("Board image saved to testdata_board.png")

	// Verify background pixel at top-left corner is the deep violet color.
	bg := rgba.RGBAAt(2, 2)
	if bg.R > 80 || bg.G > 60 || bg.B < 50 {
		t.Errorf("background pixel (2,2) = %v, expected deep violet", bg)
	}

	// Cell (4,4) has a black stone. Check a pixel slightly off-center (avoiding
	// the last-move white indicator dot drawn at the exact center).
	// margin ≈ 27, step ≈ 61 → cell center ≈ (271,271); check at (271+15, 271)
	cx, cy := 286, 271
	stone := rgba.RGBAAt(cx, cy)
	if stone.R > 60 || stone.G > 60 || stone.B > 60 {
		t.Errorf("black stone pixel (%d,%d) = %v, expected near black", cx, cy, stone)
	}

	// Cell (2,2) should have a white stone (high R, G, B).
	// wx ≈ 27 + 2*61 = 149, wy ≈ 149
	wx, wy := 149, 149
	wstone := rgba.RGBAAt(wx, wy)
	if wstone.R < 200 || wstone.G < 200 || wstone.B < 200 {
		t.Errorf("white stone pixel (%d,%d) = %v, expected near white", wx, wy, wstone)
	}

	t.Logf("bg=%v  black_stone=%v  white_stone=%v", bg, stone, wstone)
}

// TestBoardWidgetMinSizeFitsMobile guards against BoardWidget.MinSize growing
// past common phone viewport widths. Fyne's WASM glCanvas.SetContent forces
// the whole canvas to at least the content's MinSize (size.Max(...)), so a
// large fixed MinSize here would make the game canvas wider than the phone
// screen the moment the board is shown.
func TestBoardWidgetMinSizeFitsMobile(t *testing.T) {
	const smallestSupportedPhoneWidth = 320

	w := NewBoardWidget(19)
	min := w.MinSize()
	if min.Width > smallestSupportedPhoneWidth || min.Height > smallestSupportedPhoneWidth {
		t.Errorf("BoardWidget.MinSize() = %v, want both dimensions <= %d to avoid forcing the WASM canvas wider than a phone viewport", min, smallestSupportedPhoneWidth)
	}
}
