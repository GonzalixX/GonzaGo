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
		t.Error("debe empezar negro")
	}
	if g.Phase != PhasePlaying {
		t.Error("fase inicial debe ser PhasePlaying")
	}
}

func TestGame_AlternateTurns(t *testing.T) {
	g, _ := NewGame(DefaultConfig())

	if err := g.PlayMove(Point{4, 4}, Black); err != nil {
		t.Fatalf("PlayMove Black: %v", err)
	}
	if g.ToMove != White {
		t.Error("tras negro, turno debe ser blanco")
	}
	if err := g.PlayMove(Point{3, 3}, White); err != nil {
		t.Fatalf("PlayMove White: %v", err)
	}
	if g.ToMove != Black {
		t.Error("tras blanco, turno debe ser negro")
	}
}

func TestGame_WrongTurn(t *testing.T) {
	g, _ := NewGame(DefaultConfig())
	if err := g.PlayMove(Point{4, 4}, White); err != ErrNotYourTurn {
		t.Errorf("esperaba ErrNotYourTurn, got %v", err)
	}
}

func TestGame_PassAndScoring(t *testing.T) {
	g, _ := NewGame(Config{BoardSize: 9, Komi: 6.5})

	if err := g.Pass(Black); err != nil {
		t.Fatalf("Pass Black: %v", err)
	}
	if g.Phase != PhasePlaying {
		t.Error("un pase no debe cambiar la fase")
	}
	if err := g.Pass(White); err != nil {
		t.Fatalf("Pass White: %v", err)
	}
	if g.Phase != PhaseScoring {
		t.Errorf("dos pases → PhaseScoring, got %v", g.Phase)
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
		t.Error("solo un jugador aceptó, no debe terminar")
	}
	done, err = g.AcceptScore(White)
	if err != nil {
		t.Fatal(err)
	}
	if !done {
		t.Error("ambos aceptaron, debe terminar")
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
