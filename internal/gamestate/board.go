package gamestate

import (
	"errors"
	"math/rand"

	"github.com/acityinohio/baduk"
)

// Color represents the color of a stone.
type Color int8

const (
	Empty Color = 0
	Black Color = 1
	White Color = -1
)

func (c Color) Opponent() Color {
	if c == Black {
		return White
	}
	return Black
}

// Point represents a coordinate on the board (0-indexed).
type Point struct {
	X, Y int
}

// Zobrist table: [y][x][colorIndex] where colorIndex: 0=Black, 1=White.
// Fixed random values generated once when the package initializes.
var zobristTable [19][19][2]uint64

func init() {
	src := rand.NewSource(0x474f42414455) // fixed seed for reproducibility
	r := rand.New(src)
	for y := 0; y < 19; y++ {
		for x := 0; x < 19; x++ {
			zobristTable[y][x][0] = r.Uint64()
			zobristTable[y][x][1] = r.Uint64()
		}
	}
}

// boardCell is a snapshot of a board cell.
type boardCell struct{ Black, White, Empty bool }

// boardSnapshot saves the complete board state to be able to revert.
type boardSnapshot [][]boardCell

// GameBoard wraps baduk.Board adding Ko/Superko, history and prisoners.
type GameBoard struct {
	b         baduk.Board
	size      int
	prisoners [2]int   // [0]=prisoners taken by Black, [1]=by White
	history   []uint64 // Zobrist hashes after each move
}

// NewGameBoard creates a board of size size (9, 13, or 19).
func NewGameBoard(size int) (*GameBoard, error) {
	if size != 9 && size != 13 && size != 19 {
		return nil, errors.New("board size must be 9, 13, or 19")
	}
	gb := &GameBoard{size: size}
	if err := gb.b.Init(size); err != nil {
		return nil, err
	}
	// Save initial hash (empty board)
	gb.history = append(gb.history, gb.ZobristHash())
	return gb, nil
}

// Size returns the size of the board.
func (gb *GameBoard) Size() int { return gb.size }

// At returns the color of the cell at (x, y) (0-indexed).
func (gb *GameBoard) At(p Point) Color {
	piece := gb.b.Grid[p.Y][p.X]
	switch {
	case piece.Black:
		return Black
	case piece.White:
		return White
	default:
		return Empty
	}
}

// Prisoners returns the number of prisoners taken by each color.
// Prisoners(Black) = white pieces captured by black.
func (gb *GameBoard) Prisoners(c Color) int {
	if c == Black {
		return gb.prisoners[0]
	}
	return gb.prisoners[1]
}

// ZobristHash computes the Zobrist hash of the current board state.
// Full scan O(n²) — for 19x19 that's only 361 operations.
func (gb *GameBoard) ZobristHash() uint64 {
	var h uint64
	for y := 0; y < gb.size; y++ {
		for x := 0; x < gb.size; x++ {
			p := gb.b.Grid[y][x]
			switch {
			case p.Black:
				h ^= zobristTable[y][x][0]
			case p.White:
				h ^= zobristTable[y][x][1]
			}
		}
	}
	return h
}

// snapshot takes a copy of the board state so it can be reverted.
func (gb *GameBoard) snapshot() boardSnapshot {
	s := make(boardSnapshot, gb.size)
	for y := range s {
		s[y] = make([]boardCell, gb.size)
		for x := range s[y] {
			p := &gb.b.Grid[y][x]
			s[y][x] = boardCell{p.Black, p.White, p.Empty}
		}
	}
	return s
}

// restore reverts the board to the state saved in the snapshot.
func (gb *GameBoard) restore(s boardSnapshot) {
	for y := range s {
		for x := range s[y] {
			p := &gb.b.Grid[y][x]
			p.Black = s[y][x].Black
			p.White = s[y][x].White
			p.Empty = s[y][x].Empty
		}
	}
}

// countColor counts the pieces of a color on the board.
func (gb *GameBoard) countColor(c Color) int {
	n := 0
	for y := 0; y < gb.size; y++ {
		for x := 0; x < gb.size; x++ {
			if gb.At(Point{x, y}) == c {
				n++
			}
		}
	}
	return n
}

// Legality errors.
var (
	ErrOutOfBounds = errors.New("point outside the board")
	ErrOccupied    = errors.New("cell occupied")
	ErrSuicide     = errors.New("suicide move")
	ErrKo          = errors.New("ko violation")
	ErrSuperko     = errors.New("superko violation (positional ko)")
	ErrNotYourTurn = errors.New("not your turn")
)

// PlaceStone places a stone of color c at point p.
// Validates: occupied, suicide, simple ko and superko.
// Superko is only checked if checkSuperko == true.
func (gb *GameBoard) PlaceStone(p Point, c Color, checkSuperko bool) error {
	// 1. Verify that the point is on the board and the cell is empty
	if p.X < 0 || p.Y < 0 || p.X >= gb.size || p.Y >= gb.size {
		return ErrOutOfBounds
	}
	if gb.At(p) != Empty {
		return ErrOccupied
	}

	// 2. Snapshot before the move
	snap := gb.snapshot()
	opponentBefore := gb.countColor(c.Opponent())

	// 3. Place the stone (baduk applies captures automatically)
	var err error
	if c == Black {
		err = gb.b.SetB(p.X, p.Y)
	} else {
		err = gb.b.SetW(p.X, p.Y)
	}
	if err != nil {
		return err
	}

	// 4. Detect suicide: if the placed stone no longer exists = was captured
	if gb.b.Grid[p.Y][p.X].Empty {
		gb.restore(snap)
		return ErrSuicide
	}

	// 5. Calculate hash of the new state
	newHash := gb.ZobristHash()

	// 6. Ko / Superko check
	if checkSuperko {
		// Superko subsumes simple Ko: check against entire history.
		for _, h := range gb.history {
			if newHash == h {
				gb.restore(snap)
				return ErrSuperko
			}
		}
	} else {
		// Simple Ko only: new state must not equal the state two moves ago.
		if len(gb.history) >= 2 && newHash == gb.history[len(gb.history)-2] {
			gb.restore(snap)
			return ErrKo
		}
	}

	// 8. Legal move: update prisoners and history
	opponentAfter := gb.countColor(c.Opponent())
	captured := opponentBefore - opponentAfter
	if c == Black {
		gb.prisoners[0] += captured
	} else {
		gb.prisoners[1] += captured
	}
	gb.history = append(gb.history, newHash)

	return nil
}

// PrettyString delegates to baduk for terminal visualization.
func (gb *GameBoard) PrettyString() string {
	return gb.b.PrettyString()
}

// ForEach itera sobre todas las celdas del tablero llamando f(p, color).
func (gb *GameBoard) ForEach(f func(p Point, c Color)) {
	for y := 0; y < gb.size; y++ {
		for x := 0; x < gb.size; x++ {
			f(Point{x, y}, gb.At(Point{x, y}))
		}
	}
}

// Neighbors devuelve los vecinos ortogonales válidos del punto p.
func (gb *GameBoard) Neighbors(p Point) []Point {
	ns := make([]Point, 0, 4)
	if p.Y > 0 {
		ns = append(ns, Point{p.X, p.Y - 1})
	}
	if p.Y < gb.size-1 {
		ns = append(ns, Point{p.X, p.Y + 1})
	}
	if p.X > 0 {
		ns = append(ns, Point{p.X - 1, p.Y})
	}
	if p.X < gb.size-1 {
		ns = append(ns, Point{p.X + 1, p.Y})
	}
	return ns
}
