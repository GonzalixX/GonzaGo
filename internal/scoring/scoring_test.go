package scoring

import (
	"testing"

	"github.com/gonzabobillo/gonzago/internal/gamestate"
)

// placeStonesSequentially places stones on the board alternating colors according to the slice.
func buildBoardWithStones(t *testing.T, size int, stones []struct {
	p gamestate.Point
	c gamestate.Color
}) *gamestate.GameBoard {
	t.Helper()
	board, err := gamestate.NewGameBoard(size)
	if err != nil {
		t.Fatalf("NewGameBoard: %v", err)
	}
	for _, s := range stones {
		if err := board.PlaceStone(s.p, s.c, false); err != nil {
			t.Fatalf("PlaceStone(%v, %v): %v", s.p, s.c, err)
		}
	}
	return board
}

func TestTerritoryMap_ClosedRect(t *testing.T) {
	// Black forms a closed 4x4 rectangle on a 9x9 board.
	// Interior (4 cells) should be TerritoryBlack.
	//
	//  . . . . . . . . .
	//  . B B B B . . . .
	//  . B . . B . . . .
	//  . B . . B . . . .
	//  . B B B B . . . .
	//  ...
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}

	// Top border row 1, cols 1-4
	for x := 1; x <= 4; x++ {
		board.PlaceStone(gamestate.Point{x, 1}, gamestate.Black, false)
	}
	// Bottom border row 4, cols 1-4
	for x := 1; x <= 4; x++ {
		board.PlaceStone(gamestate.Point{x, 4}, gamestate.Black, false)
	}
	// Side borders
	board.PlaceStone(gamestate.Point{1, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{1, 3}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{4, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{4, 3}, gamestate.Black, false)

	tmap := TerritoryMap(board, nil)

	interior := []gamestate.Point{{2, 2}, {3, 2}, {2, 3}, {3, 3}}
	for _, p := range interior {
		if got := tmap[p]; got != TerritoryBlack {
			t.Errorf("interior %v: Territory = %v, want TerritoryBlack", p, got)
		}
	}

	// Añadir una piedra blanca en la esquina opuesta para que el exterior sea contested.
	board.PlaceStone(gamestate.Point{8, 8}, gamestate.White, false)
	tmap2 := TerritoryMap(board, nil)

	// El interior sigue siendo TerritoryBlack
	for _, p := range interior {
		if got := tmap2[p]; got != TerritoryBlack {
			t.Errorf("interior %v tras añadir blanca: Territory = %v, want TerritoryBlack", p, got)
		}
	}

	// El exterior conecta tanto con negro (el rectángulo) como con blanco (esquina) → contested
	if got := tmap2[gamestate.Point{0, 0}]; got != TerritoryContested {
		t.Errorf("exterior (0,0) con blanca en tablero: Territory = %v, want TerritoryContested", got)
	}
}

func TestTerritoryMap_Contested(t *testing.T) {
	// Negro en columna 2, blanco en columna 6.
	// Celdas entre ambas: contested. A la izquierda de negro: TerritoryBlack.
	// A la derecha de blanco: TerritoryWhite.
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 9; y++ {
		board.PlaceStone(gamestate.Point{2, y}, gamestate.Black, false)
	}
	for y := 0; y < 9; y++ {
		board.PlaceStone(gamestate.Point{6, y}, gamestate.White, false)
	}

	tmap := TerritoryMap(board, nil)

	// Punto central entre las dos paredes → contested
	if got := tmap[gamestate.Point{4, 4}]; got != TerritoryContested {
		t.Errorf("(4,4): Territory = %v, want TerritoryContested", got)
	}
	// Izquierda de negro → TerritoryBlack
	if got := tmap[gamestate.Point{0, 4}]; got != TerritoryBlack {
		t.Errorf("(0,4): Territory = %v, want TerritoryBlack", got)
	}
	// Derecha de blanco → TerritoryWhite
	if got := tmap[gamestate.Point{8, 4}]; got != TerritoryWhite {
		t.Errorf("(8,4): Territory = %v, want TerritoryWhite", got)
	}
}

func TestTerritoryMap_EmptyBoard(t *testing.T) {
	// Tablero vacío: todo es contested (conectado al borde sin color)
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	tmap := TerritoryMap(board, nil)

	// En un tablero vacío, todo está conectado → ningún punto es de un solo color
	for p, t_ := range tmap {
		if t_ == TerritoryBlack || t_ == TerritoryWhite {
			t.Errorf("tablero vacío: %v tiene territory %v, debería ser Contested o Empty", p, t_)
		}
	}
}

func TestCalculateJapanese_BlackWins(t *testing.T) {
	// Negro domina el lado izquierdo, blanco no tiene territorio real.
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	// Negro ocupa la columna central (4) de arriba a abajo
	for y := 0; y < 9; y++ {
		board.PlaceStone(gamestate.Point{4, y}, gamestate.Black, false)
	}

	result := CalculateJapanese(board, nil, 6.5)

	if result.Winner != gamestate.Black {
		t.Errorf("Winner = %v, want Black", result.Winner)
	}
	if result.BlackScore <= result.WhiteScore {
		t.Errorf("negro debería ganar: Black=%.1f White=%.1f", result.BlackScore, result.WhiteScore)
	}
	if result.BlackTerritory < 30 {
		t.Errorf("BlackTerritory = %d, esperaba ≥30", result.BlackTerritory)
	}
}

func TestCalculateJapanese_KomiDecides(t *testing.T) {
	// Tablero vacío → komi 6.5 hace ganar a blanco
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	result := CalculateJapanese(board, nil, 6.5)

	if result.Winner != gamestate.White {
		t.Errorf("tablero vacío + komi → White debería ganar; Winner = %v", result.Winner)
	}
	if result.WhiteScore != 6.5 {
		t.Errorf("WhiteScore = %.1f, want 6.5", result.WhiteScore)
	}
	if result.BlackScore != 0 {
		t.Errorf("BlackScore = %.1f, want 0", result.BlackScore)
	}
}

func TestCalculateJapanese_DeadStones(t *testing.T) {
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	// Una piedra blanca "muerta" en esquina
	board.PlaceStone(gamestate.Point{8, 8}, gamestate.White, false)

	dead := map[gamestate.Point]bool{{8, 8}: true}
	result := CalculateJapanese(board, dead, 0.0)

	// La blanca muerta = 1 prisionero para negro
	if result.BlackCaptures < 1 {
		t.Errorf("BlackCaptures = %d, want ≥1", result.BlackCaptures)
	}
}

func TestCalculateJapanese_Captures(t *testing.T) {
	// Negro captura 1 piedra blanca → debe aparecer en BlackCaptures
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}

	// Rodear blanca en (4,3) con negras
	board.PlaceStone(gamestate.Point{4, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{3, 3}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{5, 3}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{4, 3}, gamestate.White, false)
	// Capturar la blanca colocando negro abajo
	board.PlaceStone(gamestate.Point{4, 4}, gamestate.Black, false)

	if board.At(gamestate.Point{4, 3}) != gamestate.Empty {
		t.Fatal("la blanca debería haber sido capturada")
	}

	result := CalculateJapanese(board, nil, 0.0)
	if result.BlackCaptures < 1 {
		t.Errorf("BlackCaptures = %d, want ≥1 (captura durante juego)", result.BlackCaptures)
	}
}

func TestBensonDeadStones_TwoEyes(t *testing.T) {
	// Grupo negro con 2 ojos verdaderos en (2,2) y (4,2).
	//   . . . . . . . . .
	//   . B B B B B . . .
	//   . B . B . B . . .
	//   . B B B B B . . .
	//   . . . . . . . . .
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	// Fila superior y=1
	for x := 1; x <= 5; x++ {
		board.PlaceStone(gamestate.Point{x, 1}, gamestate.Black, false)
	}
	// Fila intermedia y=2: paredes y separador
	board.PlaceStone(gamestate.Point{1, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{3, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{5, 2}, gamestate.Black, false)
	// Fila inferior y=3
	for x := 1; x <= 5; x++ {
		board.PlaceStone(gamestate.Point{x, 3}, gamestate.Black, false)
	}

	dead := BensonDeadStones(board)

	if dead[gamestate.Point{1, 1}] {
		t.Error("group with 2 real eyes should NOT be dead")
	}
}

func TestBensonDeadStones_OneEye_NotDead_WithoutOpponent(t *testing.T) {
	// Grupo con un solo ojo en espacio abierto. No es pass-alive,
	// pero tampoco está atrapado por nadie: NO debe marcarse como muerto.
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	for x := 1; x <= 3; x++ {
		board.PlaceStone(gamestate.Point{x, 1}, gamestate.Black, false)
		board.PlaceStone(gamestate.Point{x, 3}, gamestate.Black, false)
	}
	board.PlaceStone(gamestate.Point{1, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{3, 2}, gamestate.Black, false)

	dead := BensonDeadStones(board)

	if dead[gamestate.Point{1, 1}] {
		t.Error("group in open space should NOT be dead even without pass-alive status")
	}
}

func TestBensonDeadStones_SingleStone_NotDead(t *testing.T) {
	// Piedra aislada en espacio abierto: NO debe marcarse como muerta.
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	board.PlaceStone(gamestate.Point{4, 4}, gamestate.Black, false)

	dead := BensonDeadStones(board)

	if dead[gamestate.Point{4, 4}] {
		t.Error("isolated stone in open space should NOT be dead")
	}
}

func TestBensonDeadStones_TwoSeparateGroups_NotDead(t *testing.T) {
	// Dos piedras separadas, sin amenaza mutua: ninguna debe estar muerta.
	board, err := gamestate.NewGameBoard(9)
	if err != nil {
		t.Fatal(err)
	}
	board.PlaceStone(gamestate.Point{2, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{6, 6}, gamestate.White, false)

	dead := BensonDeadStones(board)

	if dead[gamestate.Point{2, 2}] {
		t.Error("black stone with open space should NOT be dead")
	}
	if dead[gamestate.Point{6, 6}] {
		t.Error("white stone with open space should NOT be dead")
	}
}

func TestBensonDeadStones_EnclosedDeadOpponent(t *testing.T) {
	// Grupo negro con 2 ojos verdaderos y una blanca atrapada en una bolsa interior.
	//   . . . . . . . . . .   y=0
	//   . B B B B B B B B .   y=1
	//   . B . B W . B . B .   y=2  W en (4,2) con liberty en (5,2)
	//   . B B B B B B B B .   y=3
	// Ojos verdaderos para el negro: (2,2) y (7,2). Región interior {(4,2)=W, (5,2)=vacío} es vital.
	board, err := gamestate.NewGameBoard(13)
	if err != nil {
		t.Fatal(err)
	}
	for x := 1; x <= 8; x++ {
		board.PlaceStone(gamestate.Point{x, 1}, gamestate.Black, false)
		board.PlaceStone(gamestate.Point{x, 3}, gamestate.Black, false)
	}
	board.PlaceStone(gamestate.Point{1, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{3, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{6, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{8, 2}, gamestate.Black, false)
	board.PlaceStone(gamestate.Point{4, 2}, gamestate.White, false)

	dead := BensonDeadStones(board)

	if dead[gamestate.Point{1, 1}] {
		t.Error("black group with 2+ vital regions should NOT be dead")
	}
	if !dead[gamestate.Point{4, 2}] {
		t.Error("white stone inside black's pass-alive vital region should be dead")
	}
}
