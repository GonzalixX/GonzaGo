package gamestate

import (
	"errors"
	"math/rand"

	"github.com/acityinohio/baduk"
)

// Color representa el color de una piedra.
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

// Point representa una coordenada en el tablero (0-indexed).
type Point struct {
	X, Y int
}

// Tabla Zobrist: [y][x][colorIndex] donde colorIndex: 0=Black, 1=White.
// Valores aleatorios fijos generados una sola vez al iniciar el paquete.
var zobristTable [19][19][2]uint64

func init() {
	src := rand.NewSource(0x474f42414455) // semilla fija para reproducibilidad
	r := rand.New(src)
	for y := 0; y < 19; y++ {
		for x := 0; x < 19; x++ {
			zobristTable[y][x][0] = r.Uint64()
			zobristTable[y][x][1] = r.Uint64()
		}
	}
}

// boardCell es un snapshot de una celda del tablero.
type boardCell struct{ Black, White, Empty bool }

// boardSnapshot guarda el estado completo del tablero para poder revertir.
type boardSnapshot [][]boardCell

// GameBoard envuelve baduk.Board añadiendo Ko/Superko, historial y prisioneros.
type GameBoard struct {
	b         baduk.Board
	size      int
	prisoners [2]int  // [0]=prisioneros hechos por Black, [1]=por White
	history   []uint64 // hashes Zobrist después de cada movimiento
}

// NewGameBoard crea un tablero de tamaño size (9, 13 o 19).
func NewGameBoard(size int) (*GameBoard, error) {
	if size != 9 && size != 13 && size != 19 {
		return nil, errors.New("tamaño de tablero debe ser 9, 13 o 19")
	}
	gb := &GameBoard{size: size}
	if err := gb.b.Init(size); err != nil {
		return nil, err
	}
	// Guardar hash inicial (tablero vacío)
	gb.history = append(gb.history, gb.ZobristHash())
	return gb, nil
}

// Size devuelve el tamaño del tablero.
func (gb *GameBoard) Size() int { return gb.size }

// At devuelve el color de la celda en (x, y) (0-indexed).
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

// Prisoners devuelve los prisioneros hechos por cada color.
// Prisoners(Black) = piezas blancas capturadas por negro.
func (gb *GameBoard) Prisoners(c Color) int {
	if c == Black {
		return gb.prisoners[0]
	}
	return gb.prisoners[1]
}

// ZobristHash calcula el hash Zobrist del estado actual del tablero.
// Scan completo O(n²) — para 19x19 son solo 361 operaciones.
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

// snapshot toma una copia del estado del tablero para poder revertirlo.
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

// restore revierte el tablero al estado guardado en el snapshot.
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

// countColor cuenta las piezas de un color en el tablero.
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

// Errores de legalidad.
var (
	ErrOccupied = errors.New("celda ocupada")
	ErrSuicide  = errors.New("movimiento suicida")
	ErrKo       = errors.New("violación de Ko")
	ErrSuperko  = errors.New("violación de Superko (Ko posicional)")
	ErrNotYourTurn = errors.New("no es tu turno")
)

// PlaceStone coloca una piedra del color c en el punto p.
// Valida: ocupado, suicidio, Ko simple y Superko.
// Superko solo se comprueba si checkSuperko == true.
func (gb *GameBoard) PlaceStone(p Point, c Color, checkSuperko bool) error {
	// 1. Verificar que la celda está vacía
	if gb.At(p) != Empty {
		return ErrOccupied
	}

	// 2. Snapshot antes del movimiento
	snap := gb.snapshot()
	opponentBefore := gb.countColor(c.Opponent())

	// 3. Colocar la piedra (baduk aplica capturas automáticamente)
	var err error
	if c == Black {
		err = gb.b.SetB(p.X, p.Y)
	} else {
		err = gb.b.SetW(p.X, p.Y)
	}
	if err != nil {
		return err
	}

	// 4. Detectar suicidio: si la piedra colocada ya no existe = fue eliminada
	if gb.b.Grid[p.Y][p.X].Empty {
		gb.restore(snap)
		return ErrSuicide
	}

	// 5. Calcular hash del nuevo estado
	newHash := gb.ZobristHash()

	// 6. Ko simple: ¿el nuevo estado es igual al anterior al último movimiento?
	// history[len-1] es el estado actual (antes de este movimiento).
	// Comparamos con history[len-2] que es el estado justo antes del movimiento anterior.
	if len(gb.history) >= 2 && newHash == gb.history[len(gb.history)-2] {
		gb.restore(snap)
		return ErrKo
	}

	// 7. Superko: ¿el nuevo estado ya apareció antes en la historia?
	if checkSuperko {
		for _, h := range gb.history {
			if newHash == h {
				gb.restore(snap)
				return ErrSuperko
			}
		}
	}

	// 8. Movimiento legal: actualizar prisioneros e historial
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

// PrettyString delega a baduk para la visualización en terminal.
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
