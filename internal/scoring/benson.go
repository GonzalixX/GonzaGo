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

	// Iteratively remove groups that have no private vital regions.
	// A group with at least 1 private vital vacant is considered alive.
	for {
		changed := false
		for i, g := range groups {
			if !alive[i] {
				continue
			}
			if vitalVacantCount(board, i, g, alive, groupOf) < 1 {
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

// vitalVacantCount counts how many vital empty points group gi has.
// A vital vacant is an empty point whose only stone-neighbors are from group gi.
func vitalVacantCount(board *gamestate.GameBoard, gi int, g stoneGroup, alive []bool, groupOf map[gamestate.Point]int) int {
	count := 0

	// Check each empty cell to see if all its stone neighbors belong to group gi
	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		if c != gamestate.Empty {
			return
		}

		// Find all live groups adjacent to this empty point
		neighbors := board.Neighbors(p)
		adjacentGroups := make(map[int]bool)

		for _, nb := range neighbors {
			if board.At(nb) != gamestate.Empty {
				idx, ok := groupOf[nb]
				if ok && alive[idx] {
					adjacentGroups[idx] = true
				}
			}
		}

		// Count as vital only if the only adjacent live group is gi
		if len(adjacentGroups) == 1 && adjacentGroups[gi] {
			count++
		}
	})

	return count
}
