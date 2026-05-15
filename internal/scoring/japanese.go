package scoring

import "github.com/gonzabobillo/gonzago/internal/gamestate"

// ScoreResult contiene el resultado de puntuación al final de la partida.
type ScoreResult struct {
	BlackTerritory int
	WhiteTerritory int
	BlackCaptures  int // prisioneros hechos por negro (piezas blancas capturadas)
	WhiteCaptures  int // prisioneros hechos por blanco (piezas negras capturadas)
	Komi           float64
	BlackScore     float64 // BlackTerritory + BlackCaptures
	WhiteScore     float64 // WhiteTerritory + WhiteCaptures + Komi
	Winner         gamestate.Color // Black, White, o Empty si empate
	Margin         float64
}

// CalculateJapanese calcula la puntuación usando reglas japonesas:
//   BlackScore = territorio negro + capturas hechas por negro
//   WhiteScore = territorio blanco + capturas hechas por blanco + komi
//
// Las piedras en deadStones se eliminan del tablero antes de calcular.
// Los prisioneros de las piedras muertas se añaden al contador del rival.
func CalculateJapanese(
	board *gamestate.GameBoard,
	deadStones map[gamestate.Point]bool,
	komi float64,
) ScoreResult {
	// Contar piedras muertas de cada color (se convierten en prisioneros)
	var deadBlack, deadWhite int
	for p := range deadStones {
		switch board.At(p) {
		case gamestate.Black:
			deadBlack++
		case gamestate.White:
			deadWhite++
		}
	}

	// Calcular mapa de territorios (ignorando piedras muertas)
	tmap := TerritoryMap(board, deadStones)

	var blackTerritory, whiteTerritory int
	for _, t := range tmap {
		switch t {
		case TerritoryBlack:
			blackTerritory++
		case TerritoryWhite:
			whiteTerritory++
		}
	}

	// Prisioneros: los hechos durante la partida + las piedras muertas al final
	blackCaptures := board.Prisoners(gamestate.Black) + deadWhite
	whiteCaptures := board.Prisoners(gamestate.White) + deadBlack

	blackScore := float64(blackTerritory + blackCaptures)
	whiteScore := float64(whiteTerritory+whiteCaptures) + komi

	var winner gamestate.Color
	var margin float64
	switch {
	case blackScore > whiteScore:
		winner = gamestate.Black
		margin = blackScore - whiteScore
	case whiteScore > blackScore:
		winner = gamestate.White
		margin = whiteScore - blackScore
	default:
		winner = gamestate.Empty // empate (imposible con komi de 6.5)
	}

	return ScoreResult{
		BlackTerritory: blackTerritory,
		WhiteTerritory: whiteTerritory,
		BlackCaptures:  blackCaptures,
		WhiteCaptures:  whiteCaptures,
		Komi:           komi,
		BlackScore:     blackScore,
		WhiteScore:     whiteScore,
		Winner:         winner,
		Margin:         margin,
	}
}
