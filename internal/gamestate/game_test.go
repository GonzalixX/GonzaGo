package gamestate

import (
	"testing"
)

func TestGame_BasicFlow(t *testing.T) {
	cfg := Config{BoardSize: 9, Komi: 6.5, Superko: false}
	g, err := NewGame(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if g.ToMove != Black {
		t.Error("black should start")
	}
	if g.Phase != PhasePlaying {
		t.Error("initial phase should be PhasePlaying")
	}
}

func TestGame_AlternateTurns(t *testing.T) {
	g, _ := NewGame(DefaultConfig())

	if err := g.PlayMove(Point{4, 4}, Black); err != nil {
		t.Fatalf("PlayMove Black: %v", err)
	}
	if g.ToMove != White {
		t.Error("after black, turn should be white")
	}
	if err := g.PlayMove(Point{3, 3}, White); err != nil {
		t.Fatalf("PlayMove White: %v", err)
	}
	if g.ToMove != Black {
		t.Error("after white, turn should be black")
	}
}

func TestGame_WrongTurn(t *testing.T) {
	g, _ := NewGame(DefaultConfig())
	if err := g.PlayMove(Point{4, 4}, White); err != ErrNotYourTurn {
		t.Errorf("expected ErrNotYourTurn, got %v", err)
	}
}

func TestGame_PassAndScoring(t *testing.T) {
	g, _ := NewGame(Config{BoardSize: 9, Komi: 6.5})

	if err := g.Pass(Black); err != nil {
		t.Fatalf("Pass Black: %v", err)
	}
	if g.Phase != PhasePlaying {
		t.Error("one pass should not change the phase")
	}
	if err := g.Pass(White); err != nil {
		t.Fatalf("Pass White: %v", err)
	}
	if g.Phase != PhaseScoring {
		t.Errorf("two passes → PhaseScoring, got %v", g.Phase)
	}
}

func TestGame_AcceptScore(t *testing.T) {
	g, _ := NewGame(Config{BoardSize: 9, Komi: 6.5})
	g.Pass(Black)
	g.Pass(White) // PhaseScoring

	done, err := g.AcceptScore(Black)
	if err != nil {
		t.Fatal(err)
	}
	if done {
		t.Error("only one player accepted, should not end")
	}
	done, err = g.AcceptScore(White)
	if err != nil {
		t.Fatal(err)
	}
	if !done {
		t.Error("both accepted, should end")
	}
	if g.Phase != PhaseEnded {
		t.Errorf("Phase = %v, want PhaseEnded", g.Phase)
	}
}

func TestGame_RejectScore(t *testing.T) {
	g, _ := NewGame(Config{BoardSize: 9, Komi: 6.5})
	g.Pass(Black)
	g.Pass(White) // PhaseScoring

	g.AcceptScore(Black)
	if err := g.RejectScore(White); err != nil {
		t.Fatal(err)
	}
	if g.Phase != PhasePlaying {
		t.Errorf("tras rechazar, Phase = %v, want PhasePlaying", g.Phase)
	}
	if g.BlackAccepted || g.WhiteAccepted {
		t.Error("aceptaciones deben resetearse tras rechazo")
	}
}

func TestGame_Resign(t *testing.T) {
	g, _ := NewGame(DefaultConfig())
	g.PlayMove(Point{4, 4}, Black)

	if err := g.Resign(Black); err != nil {
		t.Fatal(err)
	}
	if g.Phase != PhaseEnded {
		t.Errorf("Phase = %v, want PhaseEnded", g.Phase)
	}
	if g.Resigned != Black {
		t.Error("Resigned debe ser Black")
	}
	if g.Result.Winner != White {
		t.Errorf("Winner = %v, want White", g.Result.Winner)
	}
	if !g.Result.Resigned {
		t.Error("Result.Resigned debe ser true")
	}
}

func TestGame_ToggleDeadStone(t *testing.T) {
	g, _ := NewGame(Config{BoardSize: 9, Komi: 6.5})
	p := Point{4, 4}

	// Negro coloca, luego pase doble para entrar a PhaseScoring
	g.PlayMove(p, Black)
	g.Pass(White)
	g.Pass(Black)

	if g.Phase != PhaseScoring {
		t.Fatalf("Phase = %v, want PhaseScoring", g.Phase)
	}

	if err := g.ToggleDeadStone(p); err != nil {
		t.Fatal(err)
	}
	if !g.DeadStones[p] {
		t.Error("piedra debe estar marcada como muerta")
	}

	// Toggle de vuelta → desmarcada
	g.ToggleDeadStone(p)
	if g.DeadStones[p] {
		t.Error("piedra debe estar desmarcada")
	}
}

func TestGame_ConsecutivePassesReset(t *testing.T) {
	g, _ := NewGame(Config{BoardSize: 9, Komi: 6.5})
	g.Pass(Black)
	if g.ConsecutivePasses != 1 {
		t.Errorf("ConsecutivePasses = %d, want 1", g.ConsecutivePasses)
	}
	// Blanco juega → resetea pases
	g.PlayMove(Point{4, 4}, White)
	if g.ConsecutivePasses != 0 {
		t.Errorf("ConsecutivePasses = %d, want 0", g.ConsecutivePasses)
	}
}

func TestGame_PlayAfterEnd(t *testing.T) {
	g, _ := NewGame(DefaultConfig())
	g.Resign(Black)
	if err := g.PlayMove(Point{4, 4}, White); err == nil {
		t.Error("no debe poder jugar después de terminar")
	}
}

func TestGame_DoublePasse_Must_Not_End(t *testing.T) {
	// Verificación exhaustiva: doble pase NUNCA debe llegar a PhaseEnded
	// Solo AcceptScore() con ambos jugadores puede terminar la partida
	g, _ := NewGame(Config{BoardSize: 9, Komi: 6.5})

	if g.Phase != PhasePlaying {
		t.Fatalf("Initial phase should be PhasePlaying, got %v", g.Phase)
	}

	// First pass (Negro)
	err := g.Pass(Black)
	if err != nil {
		t.Fatalf("First pass should not error: %v", err)
	}
	if g.Phase != PhasePlaying {
		t.Errorf("After first pass, Phase should still be PhasePlaying, got %v", g.Phase)
	}
	if g.ConsecutivePasses != 1 {
		t.Errorf("After first pass, ConsecutivePasses should be 1, got %d", g.ConsecutivePasses)
	}

	// Second pass (Blanco)
	err = g.Pass(White)
	if err != nil {
		t.Fatalf("Second pass should not error: %v", err)
	}

	// CRITICAL CHECK: After double pass, Phase must be PhaseScoring, NOT PhaseEnded
	if g.Phase != PhaseScoring {
		t.Errorf("After double pass, Phase should be PhaseScoring, got %v", g.Phase)
	}
	if g.Phase == PhaseEnded {
		t.Fatal("CRITICAL BUG: Double pass must NOT transition to PhaseEnded")
	}
	if g.ConsecutivePasses != 2 {
		t.Errorf("After second pass, ConsecutivePasses should be 2, got %d", g.ConsecutivePasses)
	}

	// Only AcceptScore with both players can reach PhaseEnded
	g.AcceptScore(Black)
	if g.Phase != PhaseScoring {
		t.Error("After one AcceptScore, Phase should still be PhaseScoring")
	}

	// Now both accept
	finished, err := g.AcceptScore(White)
	if err != nil {
		t.Fatalf("Second AcceptScore should not error: %v", err)
	}
	if !finished {
		t.Error("Second AcceptScore should return finished=true")
	}
	if g.Phase != PhaseEnded {
		t.Errorf("After both AcceptScore, Phase should be PhaseEnded, got %v", g.Phase)
	}
}
