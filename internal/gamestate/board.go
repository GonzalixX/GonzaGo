package gamestate

import (
	"errors"
	"math/rand"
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

// GameBoard holds the board state plus Ko/Superko history and prisoners.
// Captures are computed in-package (flood-fill on the placed stone's
// neighbours); no external Go library is involved.
type GameBoard struct {
	grid      []Color // row-major: grid[y*size+x]
	size      int
	prisoners [2]int   // [0]=prisoners taken by Black, [1]=by White
	history   []uint64 // Zobrist hashes after each move
}

// NewGameBoard creates a board of size size (9, 13, or 19).
func NewGameBoard(size int) (*GameBoard, error) {
	if size != 9 && size != 13 && size != 19 {
		return nil, errors.New("board size must be 9, 13, or 19")
	}
	gb := &GameBoard{size: size, grid: make([]Color, size*size)}
	// Save initial hash (empty board)
	gb.history = append(gb.history, gb.ZobristHash())
	return gb, nil
}

// Size returns the size of the board.
func (gb *GameBoard) Size() int { return gb.size }

// At returns the color of the cell at (x, y) (0-indexed).
func (gb *GameBoard) At(p Point) Color {
	return gb.grid[p.Y*gb.size+p.X]
}

func (gb *GameBoard) set(p Point, c Color) {
	gb.grid[p.Y*gb.size+p.X] = c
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
			switch gb.At(Point{X: x, Y: y}) {
			case Black:
				h ^= zobristTable[y][x][0]
			case White:
				h ^= zobristTable[y][x][1]
			}
		}
	}
	return h
}

// group returns the chain containing p and whether it has at least one liberty.
func (gb *GameBoard) group(p Point) (stones []Point, hasLiberty bool) {
	c := gb.At(p)
	seen := map[Point]bool{p: true}
	queue := []Point{p}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		stones = append(stones, cur)
		for _, n := range gb.Neighbors(cur) {
			switch gb.At(n) {
			case Empty:
				hasLiberty = true
			case c:
				if !seen[n] {
					seen[n] = true
					queue = append(queue, n)
				}
			}
		}
	}
	return stones, hasLiberty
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

	// 2. Snapshot before the move so an illegal move can be reverted
	snap := append([]Color(nil), gb.grid...)

	// 3. Place the stone and remove adjacent opponent chains left without liberties
	gb.set(p, c)
	captured := 0
	for _, n := range gb.Neighbors(p) {
		if gb.At(n) != c.Opponent() {
			continue
		}
		if stones, alive := gb.group(n); !alive {
			for _, s := range stones {
				gb.set(s, Empty)
			}
			captured += len(stones)
		}
	}

	// 4. Detect suicide: the placed chain has no liberties after captures
	if _, alive := gb.group(p); !alive {
		gb.grid = snap
		return ErrSuicide
	}

	// 5. Calculate hash of the new state
	newHash := gb.ZobristHash()

	// 6. Ko / Superko check
	if checkSuperko {
		// Superko subsumes simple Ko: check against entire history.
		for _, h := range gb.history {
			if newHash == h {
				gb.grid = snap
				return ErrSuperko
			}
		}
	} else {
		// Simple Ko only: new state must not equal the state two moves ago.
		if len(gb.history) >= 2 && newHash == gb.history[len(gb.history)-2] {
			gb.grid = snap
			return ErrKo
		}
	}

	// 7. Legal move: update prisoners and history
	if c == Black {
		gb.prisoners[0] += captured
	} else {
		gb.prisoners[1] += captured
	}
	gb.history = append(gb.history, newHash)

	return nil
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
