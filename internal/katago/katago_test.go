package katago

import (
	"bytes"
	"hash/fnv"
	"math"
	"os"
	"strings"
	"testing"
)

const modelFile = "../../web/models/b6c96-ownership.bin"

func loadModel(t *testing.T) *Model {
	t.Helper()
	f, err := os.Open(modelFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := ReadBinary(f)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// parse builds a position from rows of '.', 'X' (black) and 'O' (white).
func parse(toMove int8, komi float32, rows ...string) Position {
	n := len(rows)
	st := make([]int8, n*n)
	for y, r := range rows {
		for x, c := range r {
			switch c {
			case 'X':
				st[y*n+x] = 1
			case 'O':
				st[y*n+x] = -1
			}
		}
	}
	return Position{Size: n, Stones: st, ToMove: toMove, Komi: komi}
}

// gtp places stones given as GTP vertices ("D4") on an empty 19x19 board.
func gtp(stones map[string]int8) Position {
	st := make([]int8, 19*19)
	for v, c := range stones {
		x := strings.IndexByte("ABCDEFGHJKLMNOPQRST", v[0])
		row := 0
		for _, d := range v[1:] {
			row = row*10 + int(d-'0')
		}
		st[(19-row)*19+x] = c
	}
	return Position{Size: 19, Stones: st, ToMove: 1, Komi: 6.5}
}

// TestMatchesKataGo compares against ownership printed by the official KataGo
// v1.16.4 binary (kata-raw-nn 0, Japanese rules, Black to move) for the same
// network. KataGo prints White's ownership; differences come from the
// float16 weights.
func TestMatchesKataGo(t *testing.T) {
	m := loadModel(t)
	type ref struct {
		x, y  int
		white float64
	}
	cases := []struct {
		name string
		pos  Position
		refs []ref
	}{
		{"empty board", gtp(nil), []ref{
			{0, 0, -0.1082484}, {3, 15, 0.0604806}, {9, 9, -0.003682}, {15, 3, 0.076305},
			{18, 18, -0.0847959}, {0, 9, -0.0180086}, {18, 0, -0.0967889}}},
		{"four stones", gtp(map[string]int8{"D4": 1, "Q16": -1, "Q4": 1, "D16": -1}), []ref{
			{0, 0, 0.1262635}, {3, 15, -0.7802417}, {9, 9, -0.0139216}, {15, 3, 0.8688925},
			{18, 18, -0.2000024}, {0, 9, -0.0363173}, {18, 0, 0.169766}}},
		// A1 has two liberties and is caught in a ladder along the edge.
		{"edge ladder", gtp(map[string]int8{"A1": 1, "T19": -1, "A10": 1, "T10": -1}), []ref{
			{0, 0, -0.0286269}, {3, 15, -0.1043842}, {9, 9, 0.0077539}, {15, 3, -0.0711476},
			{18, 18, -0.0133602}, {0, 9, -0.2165888}, {18, 0, 0.1607656}}},
	}
	for _, c := range cases {
		own := m.Ownership(c.pos)
		for _, r := range c.refs {
			got := math.Tanh(float64(own[r.y*19+r.x]))
			if d := math.Abs(got + r.white); d > 5e-3 {
				t.Errorf("%s (%d,%d): ownership %.4f, KataGo %.4f", c.name, r.x, r.y, got, -r.white)
			}
		}
	}
}

// TestDeterministic pins the exact output bits. The same constant must hold
// on every platform (CI also runs this test compiled to WebAssembly under
// Node), which is what guarantees both P2P clients mark the same stones.
func TestDeterministic(t *testing.T) {
	m := loadModel(t)
	p := parse(-1, 6.5,
		".........",
		"..XO.....",
		".XO.O.O..",
		".XXOO..O.",
		"..XXXOO..",
		".X..XXO..",
		"..XO.XO..",
		"..X..XO..",
		".........")
	h := fnv.New64a()
	for _, v := range m.Ownership(p) {
		b := math.Float32bits(v)
		h.Write([]byte{byte(b), byte(b >> 8), byte(b >> 16), byte(b >> 24)})
	}
	const want = uint64(0x6a669022e43d03df)
	if got := h.Sum64(); got != want {
		t.Fatalf("ownership hash %#x, want %#x", got, want)
	}
}

func TestDeadStoneInTerritory(t *testing.T) {
	m := loadModel(t)
	p := parse(1, 6.5,
		"....XO...",
		"....XO...",
		"..O.XO...",
		"....XO...",
		"....XO.X.",
		"....XO...",
		"....XOOOO",
		"....XXXXX",
		".........")
	own := m.Ownership(p)
	if own[2*9+2] <= 0 {
		t.Errorf("white stone inside black area judged alive: %v", own[2*9+2])
	}
	if own[4*9+7] >= 0 {
		t.Errorf("black stone inside white area judged alive: %v", own[4*9+7])
	}
}

func TestLadder(t *testing.T) {
	// A lone black stone in the corner (two liberties) is chased along the
	// first line until the far corner: a working ladder (KataGo agrees, see
	// the "edge ladder" case above).
	st := make([]int8, 81)
	st[8*9+0] = 1
	if w := newBoard(9, st).ladderCapturedAttackerFirst(8*9 + 0); len(w) == 0 {
		t.Error("edge ladder not detected")
	}
	// Black stones on both escape routes (along the bottom and the left
	// edge) break it.
	st[7*9+6] = 1
	st[2*9+1] = 1
	if w := newBoard(9, st).ladderCapturedAttackerFirst(8*9 + 0); len(w) != 0 {
		t.Errorf("ladder with breaker reported as working (moves %v)", w)
	}
}

func TestBinaryRoundTrip(t *testing.T) {
	raw, err := os.ReadFile(modelFile)
	if err != nil {
		t.Fatal(err)
	}
	m, err := ReadBinary(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := m.WriteBinary(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), raw) {
		t.Error("re-encoded model differs from the file")
	}
	if _, err := ReadBinary(bytes.NewReader(raw[:len(raw)/2])); err == nil {
		t.Error("truncated model accepted")
	}
}

func TestHalf(t *testing.T) {
	for _, f := range []float32{0, 1, -2.5, 0.1, 65504, 6.1e-5, 3e-7, -1e-8} {
		h := fromHalf(toHalf(f))
		if f == 0 || math.Abs(float64(h-f)) <= math.Abs(float64(f))*1e-3+6e-8 {
			continue
		}
		t.Errorf("half(%g) = %g", f, h)
	}
}

func benchmarkOwnership(b *testing.B, size int) {
	f, err := os.Open(modelFile)
	if err != nil {
		b.Fatal(err)
	}
	m, err := ReadBinary(f)
	f.Close()
	if err != nil {
		b.Fatal(err)
	}
	p := Position{Size: size, Stones: make([]int8, size*size), ToMove: 1, Komi: 6.5}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Ownership(p)
	}
}

func BenchmarkOwnership9(b *testing.B)  { benchmarkOwnership(b, 9) }
func BenchmarkOwnership13(b *testing.B) { benchmarkOwnership(b, 13) }
func BenchmarkOwnership19(b *testing.B) { benchmarkOwnership(b, 19) }
