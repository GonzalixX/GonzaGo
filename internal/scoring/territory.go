package scoring

import "github.com/gonzabobillo/gonzago/internal/gamestate"

// Territory indicates who owns an empty region of the board.
type Territory int8

const (
	TerritoryEmpty     Territory = 0 // not visited
	TerritoryBlack     Territory = 1 // surrounded only by black
	TerritoryWhite     Territory = 2 // surrounded only by white
	TerritoryContested Territory = 3 // surrounded by both colors (dame)
)

// TerritoryMap calculates the territory map of the board.
// Flood-fill algorithm: for each region of empty cells,
// determines if it is surrounded by a single color or by both.
// deadStones may be nil (no dead stones).
func TerritoryMap(board *gamestate.GameBoard, deadStones map[gamestate.Point]bool) map[gamestate.Point]Territory {
	if deadStones == nil {
		deadStones = make(map[gamestate.Point]bool)
	}
	result := make(map[gamestate.Point]Territory)
	visited := make(map[gamestate.Point]bool)

	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		// Only start flood-fill from unvisited empty or dead cells
		if visited[p] {
			return
		}
		cellColor := c
		if deadStones[p] {
			cellColor = gamestate.Empty // dead stone = empty for territory purposes
		}
		if cellColor != gamestate.Empty {
			return
		}

		// Flood-fill to find the entire empty region
		region, borderingColors := floodFill(board, p, deadStones, visited)

		// Determine who owns the region
		var t Territory
		hasBlack := borderingColors[gamestate.Black]
		hasWhite := borderingColors[gamestate.White]
		switch {
		case hasBlack && !hasWhite:
			t = TerritoryBlack
		case hasWhite && !hasBlack:
			t = TerritoryWhite
		default:
			t = TerritoryContested
		}

		for _, rp := range region {
			result[rp] = t
		}
	})

	return result
}

// floodFill recorre recursivamente (con BFS) la región vacía conectada a p.
// Devuelve los puntos de la región y los colores que la bordean.
func floodFill(
	board *gamestate.GameBoard,
	start gamestate.Point,
	deadStones map[gamestate.Point]bool,
	visited map[gamestate.Point]bool,
) (region []gamestate.Point, borderingColors map[gamestate.Color]bool) {
	borderingColors = make(map[gamestate.Color]bool)
	queue := []gamestate.Point{start}
	visited[start] = true

	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		region = append(region, p)

		for _, n := range board.Neighbors(p) {
			nc := board.At(n)
			isDead := deadStones[n]

			if isDead || nc == gamestate.Empty {
				// Celda vacía o piedra muerta: continuar flood-fill si no visitada
				if !visited[n] {
					visited[n] = true
					queue = append(queue, n)
				}
			} else {
				// Piedra viva: registrar color que bordea la región
				borderingColors[nc] = true
			}
		}
	}

	return region, borderingColors
}
