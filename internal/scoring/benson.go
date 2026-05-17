package scoring

import "github.com/gonzabobillo/gonzago/internal/gamestate"

// BensonDeadStones returns all stones that are not unconditionally alive
// according to Benson's algorithm. These should be treated as dead for scoring.
//
// A group is pass-alive (unconditionally alive) if it has ≥2 vital regions.
// A vital region is an empty connected region whose only stone-neighbors belong
// to that group. Groups that are not pass-alive are considered dead.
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

	// Iteratively remove groups that have fewer than 2 vital regions.
	// Stones of dead groups are treated as empty when computing vital regions.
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
// Stones of groups with alive[j]=false are treated as empty.
func vitalRegionCount(board *gamestate.GameBoard, gi int, g stoneGroup, alive []bool, groupOf map[gamestate.Point]int) int {
	isEffEmpty := func(p gamestate.Point) bool {
		c := board.At(p)
		if c == gamestate.Empty {
			return true
		}
		idx, ok := groupOf[p]
		return ok && !alive[idx]
	}

	visited := make(map[gamestate.Point]bool)
	count := 0

	for p := range g.stones {
		for _, n := range board.Neighbors(p) {
			if visited[n] || !isEffEmpty(n) {
				continue
			}
			// BFS the full empty region from n.
			onlyBordersGi := true
			queue := []gamestate.Point{n}
			visited[n] = true

			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]

				for _, nb := range board.Neighbors(cur) {
					if isEffEmpty(nb) {
						if !visited[nb] {
							visited[nb] = true
							queue = append(queue, nb)
						}
					} else {
						idx, ok := groupOf[nb]
						if !ok || idx != gi {
							onlyBordersGi = false
						}
					}
				}
			}

			if onlyBordersGi {
				count++
			}
		}
	}
	return count
}
