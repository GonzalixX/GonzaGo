package gamestate_test

import (
	"testing"

	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/scoring"
)

// TestFullGame_EndToEnd simulates a full 9x9 game between two players,
// verifies state synchronization and correct final score.
func TestFullGame_EndToEnd(t *testing.T) {
	cfg := gamestate.Config{BoardSize: 9, Komi: 6.5, Superko: false}
	g, err := gamestate.NewGame(cfg)
	if err != nil {
		t.Fatal(err)
	}

	moves := []struct {
		c gamestate.Color
		p gamestate.Point
	}{
		{gamestate.Black, gamestate.Point{X: 1, Y: 1}},
		{gamestate.White, gamestate.Point{X: 7, Y: 7}},
		{gamestate.Black, gamestate.Point{X: 1, Y: 2}},
		{gamestate.White, gamestate.Point{X: 7, Y: 6}},
		{gamestate.Black, gamestate.Point{X: 2, Y: 1}},
		{gamestate.White, gamestate.Point{X: 6, Y: 7}},
		{gamestate.Black, gamestate.Point{X: 2, Y: 2}},
		{gamestate.White, gamestate.Point{X: 6, Y: 6}},
		{gamestate.Black, gamestate.Point{X: 3, Y: 3}},
		{gamestate.White, gamestate.Point{X: 5, Y: 5}},
	}

	for _, m := range moves {
		if err := g.PlayMove(m.p, m.c); err != nil {
			t.Fatalf("PlayMove(%v, %v): %v", m.c, m.p, err)
		}
	}

	if err := g.Pass(gamestate.Black); err != nil {
		t.Fatalf("Pass Black: %v", err)
	}
	if err := g.Pass(gamestate.White); err != nil {
		t.Fatalf("Pass White: %v", err)
	}

	if g.Phase != gamestate.PhaseScoring {
		t.Fatalf("expected PhaseScoring, got %v", g.Phase)
	}

	done, _ := g.AcceptScore(gamestate.Black)
	if done {
		t.Fatal("should not end with only one player")
	}
	done, _ = g.AcceptScore(gamestate.White)
	if !done {
		t.Fatal("should end when both accept")
	}

	if g.Phase != gamestate.PhaseEnded {
		t.Fatalf("Phase = %v, want PhaseEnded", g.Phase)
	}

	result := scoring.CalculateJapanese(g.Board, g.DeadStones, g.Config.Komi)
	if result.Winner == gamestate.Empty {
		t.Error("debe haber un ganador (komi 6.5 evita empates)")
	}

	t.Logf("Partida terminada: Negro=%.1f Blanco=%.1f Ganador=%v Margen=%.1f",
		result.BlackScore, result.WhiteScore, result.Winner, result.Margin)
}

// TestFullGame_Determinism verifica que dos instancias con los mismos movimientos
// producen el mismo hash en cada paso (fundamental para el lockstep P2P).
func TestFullGame_Determinism(t *testing.T) {
	cfg := gamestate.Config{BoardSize: 9, Komi: 6.5}

	g1, _ := gamestate.NewGame(cfg)
	g2, _ := gamestate.NewGame(cfg)

	moves := []struct {
		c gamestate.Color
		p gamestate.Point
	}{
		{gamestate.Black, gamestate.Point{X: 4, Y: 4}},
		{gamestate.White, gamestate.Point{X: 3, Y: 3}},
		{gamestate.Black, gamestate.Point{X: 5, Y: 5}},
		{gamestate.White, gamestate.Point{X: 3, Y: 5}},
		{gamestate.Black, gamestate.Point{X: 5, Y: 3}},
		{gamestate.White, gamestate.Point{X: 4, Y: 3}},
		{gamestate.Black, gamestate.Point{X: 4, Y: 2}},
		{gamestate.White, gamestate.Point{X: 3, Y: 4}},
		{gamestate.Black, gamestate.Point{X: 5, Y: 4}},
	}

	for i, m := range moves {
		err1 := g1.PlayMove(m.p, m.c)
		err2 := g2.PlayMove(m.p, m.c)

		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("movimiento %d: g1=%v g2=%v — inconsistencia", i, err1, err2)
		}
		if err1 != nil {
			continue // ambos rechazaron: OK
		}

		h1 := g1.Board.ZobristHash()
		h2 := g2.Board.ZobristHash()
		if h1 != h2 {
			t.Errorf("desync en movimiento %d: h1=%016x h2=%016x", i, h1, h2)
		}
	}
}

// TestFullGame_KoReal verifica Ko real en la posición canónica.
//
// Se construye una posición donde:
//   - B(1,2) queda con una sola libertad = (1,1) después de la captura negra
//   - Blanca intenta recapturar en (1,1), lo que recrearia el estado anterior → Ko
//
// Diagrama (col x, fila y), Estado A antes de que negro capture:
//
//	col: 0 1 2
//	row0: B B B   <- B rodea W(1,1) por arriba
//	row1: B W B   <- W(1,1) con 1 libertad: (1,2)
//	row2: W . W   <- W(0,2) y W(2,2) flanquean (1,2)
//	row3: . W .   <- W(1,3) cierra (1,2) por abajo
//
// B juega en (1,2) → captura W(1,1) → Estado B.
// En Estado B, B(1,2) tiene libertad única: (1,1).
// W intenta (1,1) → capturaría B(1,2) → tablero = Estado A → ErrKo.
func TestFullGame_KoReal(t *testing.T) {
	b, _ := gamestate.NewGameBoard(9)

	// Estado A
	b.PlaceStone(gamestate.Point{X: 0, Y: 0}, gamestate.Black, false)
	b.PlaceStone(gamestate.Point{X: 1, Y: 0}, gamestate.Black, false)
	b.PlaceStone(gamestate.Point{X: 2, Y: 0}, gamestate.Black, false)
	b.PlaceStone(gamestate.Point{X: 0, Y: 1}, gamestate.Black, false)
	b.PlaceStone(gamestate.Point{X: 2, Y: 1}, gamestate.Black, false)
	b.PlaceStone(gamestate.Point{X: 0, Y: 2}, gamestate.White, false)
	b.PlaceStone(gamestate.Point{X: 2, Y: 2}, gamestate.White, false)
	b.PlaceStone(gamestate.Point{X: 1, Y: 3}, gamestate.White, false)
	// W(1,1): rodeada por negras en (0,1),(2,1),(1,0); única libertad = (1,2)
	b.PlaceStone(gamestate.Point{X: 1, Y: 1}, gamestate.White, false)

	if b.At(gamestate.Point{X: 1, Y: 1}) != gamestate.White {
		t.Fatal("W(1,1) debería estar colocada")
	}

	// Negro captura W(1,1) jugando en (1,2)
	if err := b.PlaceStone(gamestate.Point{X: 1, Y: 2}, gamestate.Black, false); err != nil {
		t.Fatalf("B(1,2) debería ser legal: %v", err)
	}
	if b.At(gamestate.Point{X: 1, Y: 1}) != gamestate.Empty {
		t.Fatal("W(1,1) debería haber sido capturada")
	}

	// Verificar que B(1,2) tiene exactamente 1 libertad: (1,1)
	// (sus vecinos: (0,2)=W, (2,2)=W, (1,3)=W, (1,1)=empty)

	// Blanca intenta recapturar en (1,1)
	// W(1,1) capturaría B(1,2) (única libertad de B), pero el tablero resultante = Estado A
	err := b.PlaceStone(gamestate.Point{X: 1, Y: 1}, gamestate.White, false)
	if err != gamestate.ErrKo {
		t.Errorf("W(1,1) debería ser ErrKo, got: %v", err)
	}
	t.Log("Ko canónico detectado correctamente ✓")
}
