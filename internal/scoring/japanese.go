package scoring

import "github.com/gonzabobillo/gonzago/internal/gamestate"

// ScoreResult contains the scoring result at the end of the game.
type ScoreResult struct {
	BlackTerritory int
	WhiteTerritory int
	BlackCaptures  int // prisoners taken by black (white stones captured)
	WhiteCaptures  int // prisoners taken by white (black stones captured)
	Komi           float64
	BlackScore     float64         // BlackTerritory + BlackCaptures
	WhiteScore     float64         // WhiteTerritory + WhiteCaptures + Komi
	Winner         gamestate.Color // Black, White, or Empty if tie
	Margin         float64
}

// CalculateJapanese calculates the score using Japanese rules:
//
//	BlackScore = black territory + captures made by black
//	WhiteScore = white territory + captures made by white + komi
//
// Stones in deadStones are removed from the board before calculating.
// Prisoners from dead stones are added to the opponent's counter.
func CalculateJapanese(
	board *gamestate.GameBoard,
	deadStones map[gamestate.Point]bool,
	komi float64,
) ScoreResult {
	// Count dead stones of each color (they become prisoners)
	var deadBlack, deadWhite int
	for p := range deadStones {
		switch board.At(p) {
		case gamestate.Black:
			deadBlack++
		case gamestate.White:
			deadWhite++
		}
	}

	// Calculate territory map (ignoring dead stones)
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

	// Prisoners: those made during the game + the dead stones at the end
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
		winner = gamestate.Empty // tie (impossible with komi of 6.5)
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
