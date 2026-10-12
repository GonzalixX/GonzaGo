package scoring

import "github.com/gonzabobillo/gonzago/internal/gamestate"

// bigEyeSpace is the size from which a single eye space is considered large
// enough to make two eyes (the largest killable eye shapes have 6 points).
const bigEyeSpace = 7

// DeadStones estimates which stones are dead at the end of a game.
//
// Benson alone only removes stones inside the eyes of pass-alive groups, so a
// single invader left in a large territory turns the whole area into dame.
// On top of Benson, DeadStones applies a deterministic enclosure heuristic:
//
//   - For each color Y, a region R is a maximal connected set of points that
//     are not live Y stones. The X stones (X = opponent of Y) inside R are
//     candidates to be dead.
//   - An empty space in R (connected empty or dead points) counts as an eye
//     for X if it touches no live Y stone, or if more of its points are
//     adjacent to X than to Y (X has the influence there). Spaces of
//     bigEyeSpace or more points count as two eyes.
//   - X stones in R are dead if they have fewer than two eyes and are
//     outnumbered by the live Y stones that enclose R. Regions larger than
//     half the board are open space and are never judged.
//   - The smallest dead region is resolved first, its stones are treated as
//     empty, and the process repeats until nothing changes.
//
// The result only depends on the board, so both P2P clients agree on it
// without exchanging messages. Seki and some nakade shapes are misjudged.
func DeadStones(board *gamestate.GameBoard) map[gamestate.Point]bool {
	dead := BensonDeadStones(board)
	for {
		stones := weakestDeadRegion(board, dead)
		if stones == nil {
			return dead
		}
		for _, p := range stones {
			dead[p] = true
		}
	}
}

// weakestDeadRegion returns the live stones of the smallest region whose
// stones are judged dead, or nil when there is none. Ties go to the first
// region in board scan order, keeping the result deterministic.
func weakestDeadRegion(board *gamestate.GameBoard, dead map[gamestate.Point]bool) []gamestate.Point {
	isLive := func(p gamestate.Point, c gamestate.Color) bool {
		return board.At(p) == c && !dead[p]
	}

	var best []gamestate.Point
	bestSize := 0
	for _, y := range []gamestate.Color{gamestate.Black, gamestate.White} {
		x := y.Opponent()
		visited := make(map[gamestate.Point]bool)
		board.ForEach(func(p gamestate.Point, _ gamestate.Color) {
			if visited[p] || isLive(p, y) {
				return
			}
			region := connected(board, p, visited, func(q gamestate.Point) bool { return !isLive(q, y) })
			// A region covering most of the board is open space, not an
			// enclosure (e.g. both players passing early): judge nothing there.
			if 2*len(region) > board.Size()*board.Size() {
				return
			}

			var xStones []gamestate.Point
			enclosers := make(map[gamestate.Point]bool)
			for _, q := range region {
				if isLive(q, x) {
					xStones = append(xStones, q)
				}
				for _, n := range board.Neighbors(q) {
					if isLive(n, y) {
						enclosers[n] = true
					}
				}
			}
			if len(xStones) == 0 || len(xStones) >= len(enclosers) {
				return
			}
			if eyeCount(board, region, x, isLive) >= 2 {
				return
			}
			if best == nil || len(region) < bestSize {
				best, bestSize = xStones, len(region)
			}
		})
	}
	return best
}

// eyeCount counts the eyes color x has inside region (see DeadStones).
func eyeCount(board *gamestate.GameBoard, region []gamestate.Point, x gamestate.Color, isLive func(gamestate.Point, gamestate.Color) bool) int {
	y := x.Opponent()
	inRegion := make(map[gamestate.Point]bool, len(region))
	for _, p := range region {
		inRegion[p] = true
	}
	isSpace := func(p gamestate.Point) bool { return inRegion[p] && !isLive(p, x) }

	eyes := 0
	visited := make(map[gamestate.Point]bool)
	for _, p := range region {
		if visited[p] || !isSpace(p) {
			continue
		}
		space := connected(board, p, visited, isSpace)
		nearX, nearY := 0, 0
		for _, q := range space {
			touchesX, touchesY := false, false
			for _, n := range board.Neighbors(q) {
				touchesX = touchesX || isLive(n, x)
				touchesY = touchesY || isLive(n, y)
			}
			if touchesX {
				nearX++
			}
			if touchesY {
				nearY++
			}
		}
		if nearY > 0 && nearX <= nearY {
			continue
		}
		if len(space) >= bigEyeSpace {
			eyes += 2
		} else {
			eyes++
		}
	}
	return eyes
}

// connected flood-fills from start through points accepted by include,
// marking them in visited, and returns them in BFS order.
func connected(board *gamestate.GameBoard, start gamestate.Point, visited map[gamestate.Point]bool, include func(gamestate.Point) bool) []gamestate.Point {
	visited[start] = true
	out := []gamestate.Point{start}
	for i := 0; i < len(out); i++ {
		for _, n := range board.Neighbors(out[i]) {
			if !visited[n] && include(n) {
				visited[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}
