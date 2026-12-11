package scoring

import (
	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/katago"
)

// NetPosition converts a board into the network's input position.
func NetPosition(board *gamestate.GameBoard, toMove gamestate.Color, komi float64) katago.Position {
	n := board.Size()
	stones := make([]int8, n*n)
	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		stones[p.Y*n+p.X] = int8(c)
	})
	return katago.Position{Size: n, Stones: stones, ToMove: int8(toMove), Komi: float32(komi)}
}

// NetDeadStones marks dead stones from a single forward pass of the KataGo
// ownership network: a chain is dead when the network expects the opponent to
// own its points (mean ownership logit, from the chain's point of view, below
// zero). The result depends only on the board, the side to move and komi, and
// the network computes the same bits on every platform, so both P2P clients
// agree.
func NetDeadStones(m *katago.Model, board *gamestate.GameBoard, toMove gamestate.Color, komi float64) map[gamestate.Point]bool {
	return DeadStonesFromOwnership(board, m.Ownership(NetPosition(board, toMove, komi)), 0)
}

// DeadStonesFromOwnership marks every chain whose mean ownership logit, from
// the chain's own point of view, is below -threshold. own holds one logit per
// point (row-major, positive = Black), as returned by katago.Model.Ownership.
func DeadStonesFromOwnership(board *gamestate.GameBoard, own []float32, threshold float32) map[gamestate.Point]bool {
	n := board.Size()
	dead := make(map[gamestate.Point]bool)
	visited := make(map[gamestate.Point]bool)
	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		if c == gamestate.Empty || visited[p] {
			return
		}
		stones := connected(board, p, visited, func(q gamestate.Point) bool { return board.At(q) == c })
		var sum float32
		for _, q := range stones {
			sum += own[q.Y*n+q.X]
		}
		if c == gamestate.White {
			sum = -sum
		}
		if sum/float32(len(stones)) < -threshold {
			for _, q := range stones {
				dead[q] = true
			}
		}
	})
	return dead
}
