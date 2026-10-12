package scoring

import (
	"strings"
	"testing"

	"github.com/gonzabobillo/gonzago/internal/gamestate"
)

// boardFromRows builds a board from rows of 'B' (black), 'W' (white) and '.'
// (spaces between cells are ignored). Stones are placed directly, so the
// position does not need to be reachable by legal alternating play.
func boardFromRows(t *testing.T, rows ...string) *gamestate.GameBoard {
	t.Helper()
	board, err := gamestate.NewGameBoard(len(rows))
	if err != nil {
		t.Fatal(err)
	}
	for y, row := range rows {
		for x, ch := range strings.ReplaceAll(row, " ", "") {
			c := gamestate.Empty
			switch ch {
			case 'B':
				c = gamestate.Black
			case 'W':
				c = gamestate.White
			}
			if c == gamestate.Empty {
				continue
			}
			if err := board.PlaceStone(gamestate.Point{X: x, Y: y}, c, false); err != nil {
				t.Fatalf("place %c at (%d,%d): %v", ch, x, y, err)
			}
		}
	}
	return board
}

func assertDead(t *testing.T, dead map[gamestate.Point]bool, want ...gamestate.Point) {
	t.Helper()
	if len(dead) != len(want) {
		t.Errorf("dead = %v, want exactly %v", dead, want)
		return
	}
	for _, p := range want {
		if !dead[p] {
			t.Errorf("dead = %v, want %v marked dead", dead, p)
		}
	}
}

// A lone invader inside a large black area used to turn the whole area into
// dame (Benson leaves it alive), handing white the game.
func TestDeadStones_InvaderInLargeTerritory(t *testing.T) {
	board := boardFromRows(t,
		". . . . B W . . .",
		". W . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		"B . . . B W . . .",
	)
	dead := DeadStones(board)
	assertDead(t, dead, gamestate.Point{X: 1, Y: 1})

	r := CalculateJapanese(board, dead, 6.5)
	if r.Winner != gamestate.Black {
		t.Errorf("black should win: black %.1f, white %.1f", r.BlackScore, r.WhiteScore)
	}
}

// A dead black group of several stones inside white territory is removed and
// does not make the surrounding white wall look eyeless.
func TestDeadStones_DeadGroupInsideWhiteArea(t *testing.T) {
	board := boardFromRows(t,
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . B .",
		". . . . B W . B .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
	)
	assertDead(t, DeadStones(board),
		gamestate.Point{X: 7, Y: 3}, gamestate.Point{X: 7, Y: 4})
}

// A white invasion that made two eyes inside black's area stays alive.
func TestDeadStones_LiveInvasionWithTwoEyes(t *testing.T) {
	board := boardFromRows(t,
		". W . W B W . . .",
		"W W W W B W . . .",
		"B B B B B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
	)
	assertDead(t, DeadStones(board))
}

// A group with a single small eye inside the opponent's area is dead.
func TestDeadStones_OneEyeInvasionIsDead(t *testing.T) {
	board := boardFromRows(t,
		"W . W . B W . . .",
		"W W W . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
		". . . . B W . . .",
	)
	assertDead(t, DeadStones(board),
		gamestate.Point{X: 0, Y: 0}, gamestate.Point{X: 2, Y: 0},
		gamestate.Point{X: 0, Y: 1}, gamestate.Point{X: 1, Y: 1}, gamestate.Point{X: 2, Y: 1})
}

// Dame left unfilled between two walls must not kill either wall.
func TestDeadStones_UnfilledDame(t *testing.T) {
	board := boardFromRows(t,
		". . . B . W . . .",
		". . . B . W . . .",
		". . . B . W . . .",
		". . . B . W . . .",
		". . . B . W . . .",
		". . . B . W . . .",
		". . . B . W . . .",
		". . . B . W . . .",
		". . . B . W . . .",
	)
	assertDead(t, DeadStones(board))
}

// Early passes on an open board: nothing is enclosed, so nothing is dead.
func TestDeadStones_OpenBoard(t *testing.T) {
	board := boardFromRows(t,
		". . . . . . . . .",
		". . . . . . . . .",
		". . B . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . W . .",
		". . . . . . . . .",
		". . . . . . . . .",
	)
	assertDead(t, DeadStones(board))
	empty, _ := gamestate.NewGameBoard(9)
	assertDead(t, DeadStones(empty))
}

// Passing early with a couple of stones each: the lone white stone is not
// enclosed by anything, so it must not be killed (it used to hand Black the
// whole board).
func TestDeadStones_EarlyPassUnevenStones(t *testing.T) {
	board := boardFromRows(t,
		". B . . . . . . .",
		"B . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . W",
	)
	assertDead(t, DeadStones(board))
}
