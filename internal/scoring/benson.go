package scoring

import "github.com/gonzabobillo/gonzago/internal/gamestate"

// BensonDeadStones returns all stones that are not unconditionally alive
// according to Benson's algorithm. These should be treated as dead for scoring.
//
// A group is pass-alive (unconditionally alive) if it has ≥2 vital vacants.
// A vital vacant is an empty point whose only stone-neighbors belong to that group.
// Groups that are not pass-alive are considered dead.
func BensonDeadStones(board *gamestate.GameBoard) map[gamestate.Point]bool {
	groups := findGroups(board)

	// groupOf maps each stone point to its group index.
	groupOf := make(map[gamestate.Point]int, len(groups)*4)
	for i, g := range groups {
		for p := range g.stones {
			groupOf[p] = i
		}
	}

	alive := make([]bool, len(groups))
	for i := range alive {
		alive[i] = true
	}

	// Iteratively remove groups that have < 2 vital regions.
	// A group is unconditionally alive (pass-alive) iff it has ≥2 vital regions.
	for {
		changed := false
		for i, g := range groups {
			if !alive[i] {
				continue
			}
			if vitalRegionCount(board, i, g, alive, groupOf) < 2 {
				alive[i] = false
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	dead := make(map[gamestate.Point]bool)
	for i, g := range groups {
		if !alive[i] {
			for p := range g.stones {
				dead[p] = true
			}
		}
	}
	return dead
}

type stoneGroup struct {
	color  gamestate.Color
	stones map[gamestate.Point]bool
}

func findGroups(board *gamestate.GameBoard) []stoneGroup {
	visited := make(map[gamestate.Point]bool)
	var groups []stoneGroup

	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		if c == gamestate.Empty || visited[p] {
			return
		}
		g := stoneGroup{color: c, stones: make(map[gamestate.Point]bool)}
		queue := []gamestate.Point{p}
		visited[p] = true
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			g.stones[cur] = true
			for _, n := range board.Neighbors(cur) {
				if !visited[n] && board.At(n) == c {
					visited[n] = true
					queue = append(queue, n)
				}
			}
		}
		groups = append(groups, g)
	})
	return groups
}

// vitalRegionCount counts how many vital regions group gi has.
// A vital region is a maximal connected empty region that borders only group gi.
func vitalRegionCount(board *gamestate.GameBoard, gi int, g stoneGroup, alive []bool, groupOf map[gamestate.Point]int) int {
	visited := make(map[gamestate.Point]bool)
	count := 0

	// Find all connected empty regions and count those that border only gi
	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		if c != gamestate.Empty || visited[p] {
			return
		}

		// BFS to find the full empty region
		queue := []gamestate.Point{p}
		visited[p] = true
		borderingGroups := make(map[int]bool)

		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]

			for _, nb := range board.Neighbors(cur) {
				if board.At(nb) == gamestate.Empty {
					if !visited[nb] {
						visited[nb] = true
						queue = append(queue, nb)
					}
				} else {
					// Found a stone; check which live group it belongs to
					idx, ok := groupOf[nb]
					if ok && alive[idx] {
						borderingGroups[idx] = true
					}
				}
			}
		}

		// If this region borders only group gi, count it as a vital region
		if len(borderingGroups) == 1 && borderingGroups[gi] {
			count++
		}
	})

	return count
}
