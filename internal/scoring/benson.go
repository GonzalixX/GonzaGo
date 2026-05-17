package scoring

import "github.com/gonzabobillo/gonzago/internal/gamestate"

// BensonDeadStones returns all stones that are not unconditionally alive
// according to Benson's algorithm (1976). These should be treated as dead.
//
// A group X is pass-alive iff it has ≥2 X-vital regions, where a region R
// (a maximal connected set of points that are either empty or contain stones
// of opposing groups) is X-vital iff:
//   1. Every stone bordering R belongs to X (R is X-enclosed), and
//   2. Every empty point in R is adjacent to at least one stone of X.
//
// The algorithm iterates: any group without ≥2 vital regions is marked dead.
// Once a group is marked dead, its stones become "empty" for region purposes,
// possibly creating new vital regions for surviving groups (Benson's healthy
// regions). We repeat until no group is removed.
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

	// A stone is dead only if it lies inside a vital region of an opposing
	// pass-alive group. Stones that are simply "not pass-alive" but sit in
	// neutral/contested space are NOT dead — they may yet make eyes or connect.
	dead := make(map[gamestate.Point]bool)
	for i, g := range groups {
		if !alive[i] {
			continue
		}
		markStonesInVitalRegions(board, i, g, alive, groupOf, dead)
	}
	return dead
}

// markStonesInVitalRegions: for a pass-alive group gi, finds all of its vital
// regions and marks every opponent stone inside them as dead.
func markStonesInVitalRegions(board *gamestate.GameBoard, gi int, g stoneGroup, alive []bool, groupOf map[gamestate.Point]int, dead map[gamestate.Point]bool) {
	isRegionPoint := func(p gamestate.Point) bool {
		if board.At(p) == gamestate.Empty {
			return true
		}
		idx, ok := groupOf[p]
		if !ok {
			return false
		}
		return idx != gi
	}

	visited := make(map[gamestate.Point]bool)

	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		if visited[p] || !isRegionPoint(p) {
			return
		}

		queue := []gamestate.Point{p}
		visited[p] = true
		var regionPoints []gamestate.Point
		giEncloses := true

		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			regionPoints = append(regionPoints, cur)

			for _, nb := range board.Neighbors(cur) {
				if isRegionPoint(nb) {
					if !visited[nb] {
						visited[nb] = true
						queue = append(queue, nb)
					}
				} else {
					if idx, ok := groupOf[nb]; !ok || idx != gi {
						giEncloses = false
					}
				}
			}
		}

		if !giEncloses {
			return
		}

		// Verify every empty point in the region touches gi (Benson's vital condition)
		allEmptyTouchGi := true
		for _, rp := range regionPoints {
			if board.At(rp) != gamestate.Empty {
				continue
			}
			touchesGi := false
			for _, nb := range board.Neighbors(rp) {
				if g.stones[nb] {
					touchesGi = true
					break
				}
			}
			if !touchesGi {
				allEmptyTouchGi = false
				break
			}
		}

		if !allEmptyTouchGi {
			return
		}

		// This is a vital region of gi: mark every stone inside (opponents) as dead.
		for _, rp := range regionPoints {
			if board.At(rp) != gamestate.Empty {
				dead[rp] = true
			}
		}
	})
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

// vitalRegionCount counts how many vital regions group gi has, per Benson's
// definition. A region R (maximal connected set of points that are empty or
// contain dead/opposing stones) is gi-vital iff:
//  1. Every stone bordering R belongs to gi (R is gi-enclosed), AND
//  2. Every empty point in R is adjacent to at least one stone of gi.
//
// Condition (2) is the critical one: it prevents the huge "outside" region
// of an isolated stone from counting as vital. Real eyes (small enclosed
// regions where every empty point touches the group) satisfy it; open space
// does not.
func vitalRegionCount(board *gamestate.GameBoard, gi int, g stoneGroup, alive []bool, groupOf map[gamestate.Point]int) int {
	// A point belongs to a region (and BFS expands through it) if it is
	// either empty or a stone of a group that is NOT gi. Stones of gi form
	// the region's boundary; live opposing groups disqualify the region.
	isRegionPoint := func(p gamestate.Point) bool {
		if board.At(p) == gamestate.Empty {
			return true
		}
		idx, ok := groupOf[p]
		if !ok {
			return false
		}
		// Stones of gi are the boundary; stones of other groups are
		// candidates for being inside a vital region (would be killed).
		return idx != gi
	}

	visited := make(map[gamestate.Point]bool)
	count := 0

	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		if visited[p] || !isRegionPoint(p) {
			return
		}

		// BFS the region.
		queue := []gamestate.Point{p}
		visited[p] = true
		var regionPoints []gamestate.Point
		giEncloses := true

		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			regionPoints = append(regionPoints, cur)

			for _, nb := range board.Neighbors(cur) {
				if isRegionPoint(nb) {
					if !visited[nb] {
						visited[nb] = true
						queue = append(queue, nb)
					}
				} else {
					// nb is a stone of gi → boundary. Anything else
					// would mean the region is not gi-enclosed, but by
					// construction isRegionPoint already excluded gi.
					// Sanity: if it's not gi, region is not enclosed.
					if idx, ok := groupOf[nb]; !ok || idx != gi {
						giEncloses = false
					}
				}
			}
		}

		if !giEncloses {
			return
		}

		// Check condition (2): every EMPTY point in the region must be
		// adjacent to at least one stone of gi.
		allEmptyTouchGi := true
		for _, rp := range regionPoints {
			if board.At(rp) != gamestate.Empty {
				continue
			}
			touchesGi := false
			for _, nb := range board.Neighbors(rp) {
				if g.stones[nb] {
					touchesGi = true
					break
				}
			}
			if !touchesGi {
				allEmptyTouchGi = false
				break
			}
		}

		if allEmptyTouchGi {
			count++
		}
	})

	return count
}
