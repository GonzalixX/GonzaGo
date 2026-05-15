package scoring

import "github.com/gonzabobillo/gonzago/internal/gamestate"

// Territory indica a quién pertenece una región vacía del tablero.
type Territory int8

const (
	TerritoryEmpty     Territory = 0 // no visitado
	TerritoryBlack     Territory = 1 // rodeado solo por negro
	TerritoryWhite     Territory = 2 // rodeado solo por blanco
	TerritoryContested Territory = 3 // rodeado por ambos colores (dame)
)

// TerritoryMap calcula el mapa de territorios del tablero.
// Algoritmo flood-fill: para cada región de celdas vacías,
// determina si está rodeada por un solo color o por ambos.
// deadStones puede ser nil (no hay piedras muertas).
func TerritoryMap(board *gamestate.GameBoard, deadStones map[gamestate.Point]bool) map[gamestate.Point]Territory {
	if deadStones == nil {
		deadStones = make(map[gamestate.Point]bool)
	}
	result := make(map[gamestate.Point]Territory)
	visited := make(map[gamestate.Point]bool)

	board.ForEach(func(p gamestate.Point, c gamestate.Color) {
		// Solo iniciamos flood-fill desde celdas vacías o muertas no visitadas
		if visited[p] {
			return
		}
		cellColor := c
		if deadStones[p] {
			cellColor = gamestate.Empty // piedra muerta = vacía a efectos de territorio
		}
		if cellColor != gamestate.Empty {
			return
		}

		// Flood-fill para encontrar toda la región vacía
		region, borderingColors := floodFill(board, p, deadStones, visited)

		// Determinar a quién pertenece la región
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
