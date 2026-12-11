package scoring

import (
	"os"
	"testing"

	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/katago"
)

func loadNet(t *testing.T) *katago.Model {
	t.Helper()
	f, err := os.Open("../../web/models/b6c96-ownership.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := katago.ReadBinary(f)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// A finished 9x9 game: Black's invader at (7,2) and White's at (1,6) are
// dead; every other stone is alive.
func TestNetDeadStones_Invaders(t *testing.T) {
	b := boardFromRows(t,
		". . . B W . . . .",
		". . . B W . . . .",
		". . . B W . . B .",
		". . . B W . . . .",
		". . . B W W W W W",
		". . . B B B B B B",
		". W . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
	)
	dead := NetDeadStones(loadNet(t), b, gamestate.Black, 6.5)
	assertDead(t, dead, gamestate.Point{X: 7, Y: 2}, gamestate.Point{X: 1, Y: 6})
}

// Chains are judged as a whole: a dead chain never has some stones dead and
// others alive.
func TestDeadStonesFromOwnership_WholeChain(t *testing.T) {
	b := boardFromRows(t,
		"B B . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . .",
		". . . . . . . . W",
	)
	own := make([]float32, 81)
	own[0] = -3 // White-owned
	own[1] = 1  // Black-owned: chain mean is -1
	dead := DeadStonesFromOwnership(b, own, 0)
	assertDead(t, dead, gamestate.Point{X: 0, Y: 0}, gamestate.Point{X: 1, Y: 0})
	if dead := DeadStonesFromOwnership(b, own, 2); len(dead) != 0 {
		t.Errorf("threshold 2: got %v, want nothing dead", dead)
	}
}
