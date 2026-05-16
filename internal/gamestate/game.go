package gamestate

import "errors"

// Phase represents the current phase of the game.
type Phase int

const (
	PhasePlaying Phase = iota // playing
	PhaseScoring              // marking dead stones (after double pass)
	PhaseEnded                // game ended
)

// Config contains the configuration of a game.
type Config struct {
	BoardSize int
	Komi      float64
	Superko   bool // true = positional superko; false = simple ko
}

// DefaultConfig returns a standard configuration for 19x19.
func DefaultConfig() Config {
	return Config{
		BoardSize: 19,
		Komi:      6.5,
		Superko:   false,
	}
}

// GameResult is the basic result of a game.
// For a complete territory breakdown use scoring.CalculateJapanese.
type GameResult struct {
	Winner  Color
	Margin  float64
	Resigned bool
}

// Game manages the complete flow of a Go game.
// Detailed score calculation (territory, captures) is outside
// this package to avoid circular dependencies. Use scoring.CalculateJapanese.
type Game struct {
	Config            Config
	Board             *GameBoard
	ToMove            Color  // current turn
	ConsecutivePasses int
	Phase             Phase
	DeadStones        map[Point]bool // marked as dead in PhaseScoring
	BlackAccepted     bool
	WhiteAccepted     bool
	Result            *GameResult
	Resigned          Color // Empty if no resignation
}

// NewGame creates a new game with the given configuration.
// Black always starts.
func NewGame(cfg Config) (*Game, error) {
	board, err := NewGameBoard(cfg.BoardSize)
	if err != nil {
		return nil, err
	}
	return &Game{
		Config:     cfg,
		Board:      board,
		ToMove:     Black,
		DeadStones: make(map[Point]bool),
	}, nil
}

// PlayMove tries to place a stone at p for color c.
func (g *Game) PlayMove(p Point, c Color) error {
	if g.Phase != PhasePlaying {
		return errors.New("game is not in playing phase")
	}
	if c != g.ToMove {
		return ErrNotYourTurn
	}
	if err := g.Board.PlaceStone(p, c, g.Config.Superko); err != nil {
		return err
	}
	g.ConsecutivePasses = 0
	g.ToMove = c.Opponent()
	return nil
}

// Pass makes a pass for color c.
// Two consecutive passes start PhaseScoring.
func (g *Game) Pass(c Color) error {
	if g.Phase != PhasePlaying {
		return errors.New("game is not in playing phase")
	}
	if c != g.ToMove {
		return ErrNotYourTurn
	}
	g.ConsecutivePasses++
	g.ToMove = c.Opponent()
	if g.ConsecutivePasses >= 2 {
		g.Phase = PhaseScoring
	}
	return nil
}

// Resign el color c renuncia a la partida.
func (g *Game) Resign(c Color) error {
	if g.Phase == PhaseEnded {
		return errors.New("la partida ya terminó")
	}
	g.Resigned = c
	g.Phase = PhaseEnded
	g.Result = &GameResult{Winner: c.Opponent(), Resigned: true}
	return nil
}

// ToggleDeadStone marca o desmarca una piedra como muerta (PhaseScoring).
// Ambos jugadores llaman de forma cooperativa; el mismo punto alterna su estado.
// Se resetean las aceptaciones al cambiar las marcas.
func (g *Game) ToggleDeadStone(p Point) error {
	if g.Phase != PhaseScoring {
		return errors.New("solo se pueden marcar piedras en fase de puntuación")
	}
	if g.Board.At(p) == Empty {
		return errors.New("no hay piedra en ese punto")
	}
	g.BlackAccepted = false
	g.WhiteAccepted = false
	if g.DeadStones[p] {
		delete(g.DeadStones, p)
	} else {
		g.DeadStones[p] = true
	}
	return nil
}

// AcceptScore registra que el color c acepta la puntuación actual.
// Cuando ambos aceptan, pone Phase = PhaseEnded.
// El llamador debe calcular el resultado con scoring.CalculateJapanese
// y almacenarlo en g.Result si lo necesita.
// Devuelve true cuando la partida ha terminado.
func (g *Game) AcceptScore(c Color) (finished bool, err error) {
	if g.Phase != PhaseScoring {
		return false, errors.New("no estamos en fase de puntuación")
	}
	if c == Black {
		g.BlackAccepted = true
	} else {
		g.WhiteAccepted = true
	}
	if g.BlackAccepted && g.WhiteAccepted {
		g.Phase = PhaseEnded
		return true, nil
	}
	return false, nil
}

// RejectScore rechaza la puntuación y vuelve a PhasePlaying.
func (g *Game) RejectScore(c Color) error {
	if g.Phase != PhaseScoring {
		return errors.New("no estamos en fase de puntuación")
	}
	g.BlackAccepted = false
	g.WhiteAccepted = false
	g.ConsecutivePasses = 0
	g.DeadStones = make(map[Point]bool)
	g.Phase = PhasePlaying
	return nil
}

// IsOver devuelve true si la partida ha terminado.
func (g *Game) IsOver() bool {
	return g.Phase == PhaseEnded
}
