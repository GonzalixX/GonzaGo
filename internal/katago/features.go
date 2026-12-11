package katago

// Position is a board to evaluate. Stones holds size*size cells in row-major
// order (y*size+x): 1 = black, -1 = white, 0 = empty.
type Position struct {
	Size   int
	Stones []int8
	ToMove int8 // 1 = black, -1 = white
	Komi   float32
}

// Ownership returns, for every point, the ownership logit from Black's point
// of view: positive means the net expects Black to own the point at the end
// of the game, tanh(logit) is KataGo's ownership estimate. One forward pass,
// identity symmetry.
//
// The inputs follow KataGo's V7 features for Japanese rules (territory
// scoring, seki tax, simple ko, suicide illegal) with the move history hidden,
// which is how KataGo itself queries the net when a pass would end the game.
func (m *Model) Ownership(p Position) []float32 {
	spatial, global := features(p)
	out := m.ownershipLogits(spatial, global, p.Size)
	if p.ToMove == -1 {
		for i := range out {
			out[i] = -out[i]
		}
	}
	return out
}

func features(p Position) (spatial, global []float32) {
	n := p.Size * p.Size
	spatial = make([]float32, n*numSpatial)
	global = make([]float32, numGlobal)
	set := func(pos, f int) { spatial[pos*numSpatial+f] = 1 }

	b := newBoard(p.Size, p.Stones)
	pla, opp := p.ToMove, -p.ToMove
	for pos := 0; pos < n; pos++ {
		set(pos, 0)
		c := b.c[pos]
		if c == 0 {
			continue
		}
		if c == pla {
			set(pos, 1)
		} else {
			set(pos, 2)
		}
		switch b.libs(pos) {
		case 1:
			set(pos, 3)
		case 2:
			set(pos, 4)
		case 3:
			set(pos, 5)
		}
	}

	// Ladder features. With history hidden, the "previous boards" of
	// features 15 and 16 are the current board.
	solved := make(map[int]bool) // chain representative -> laddered
	for pos := 0; pos < n; pos++ {
		if b.c[pos] == 0 {
			continue
		}
		libs := b.libs(pos)
		if libs != 1 && libs != 2 {
			continue
		}
		head := b.head(pos)
		laddered, done := solved[head]
		if !done {
			var working []int
			if libs == 1 {
				laddered = b.ladderCaptured(pos, true)
			} else {
				working = b.ladderCapturedAttackerFirst(pos)
				laddered = len(working) > 0
			}
			solved[head] = laddered
			if laddered && b.c[pos] == opp {
				for _, w := range working {
					set(w, 17)
				}
			}
		}
		if laddered {
			set(pos, 14)
			set(pos, 15)
			set(pos, 16)
		}
	}

	selfKomi := p.Komi
	if pla == 1 {
		selfKomi = -selfKomi
	}
	area := float32(n)
	if selfKomi > area+20 {
		selfKomi = area + 20
	}
	if selfKomi < -area-20 {
		selfKomi = -area - 20
	}
	global[5] = selfKomi / 20
	global[9] = 1  // territory scoring
	global[10] = 1 // seki tax (Japanese)
	return spatial, global
}

// ---------------------------------------------------------------------------
// Minimal board for ladder reading. Boards are copied on every move; ladders
// are short, so this is simpler than KataGo's undo stack and fast enough.

type board struct {
	size int
	c    []int8
	ko   int // point where a ko recapture is banned, or -1
}

func newBoard(size int, stones []int8) *board {
	c := make([]int8, len(stones))
	copy(c, stones)
	return &board{size: size, c: c, ko: -1}
}

func (b *board) clone() *board {
	c := make([]int8, len(b.c))
	copy(c, b.c)
	return &board{size: b.size, c: c, ko: b.ko}
}

func (b *board) adj(p int, f func(q int)) {
	x, y := p%b.size, p/b.size
	if y > 0 {
		f(p - b.size)
	}
	if x > 0 {
		f(p - 1)
	}
	if x < b.size-1 {
		f(p + 1)
	}
	if y < b.size-1 {
		f(p + b.size)
	}
}

// chain returns the stones of the chain at p and its liberties, each list in
// discovery order and without duplicates.
func (b *board) chain(p int) (stones, libs []int) {
	col := b.c[p]
	seen := map[int]bool{p: true}
	libSeen := map[int]bool{}
	stones = []int{p}
	for i := 0; i < len(stones); i++ {
		b.adj(stones[i], func(q int) {
			switch {
			case b.c[q] == col && !seen[q]:
				seen[q] = true
				stones = append(stones, q)
			case b.c[q] == 0 && !libSeen[q]:
				libSeen[q] = true
				libs = append(libs, q)
			}
		})
	}
	return stones, libs
}

func (b *board) libs(p int) int {
	_, l := b.chain(p)
	return len(l)
}

// head is the smallest point of the chain at p, used as its identity.
func (b *board) head(p int) int {
	stones, _ := b.chain(p)
	h := stones[0]
	for _, s := range stones {
		if s < h {
			h = s
		}
	}
	return h
}

func (b *board) immediateLibs(p int) int {
	n := 0
	b.adj(p, func(q int) {
		if b.c[q] == 0 {
			n++
		}
	})
	return n
}

// play returns the board after col plays at p, or nil if the move is illegal
// (occupied, ko-banned or suicide). Ko is set as in KataGo: one stone captured
// by a lone stone that is left with one liberty.
func (b *board) play(p int, col int8) *board {
	if b.c[p] != 0 || p == b.ko {
		return nil
	}
	nb := b.clone()
	nb.c[p] = col
	captured, koPoint := 0, -1
	nb.adj(p, func(q int) {
		if nb.c[q] != -col {
			return
		}
		stones, libs := nb.chain(q)
		if len(libs) == 0 {
			for _, s := range stones {
				nb.c[s] = 0
			}
			captured += len(stones)
			koPoint = q
		}
	})
	stones, libs := nb.chain(p)
	if len(libs) == 0 {
		return nil
	}
	nb.ko = -1
	if captured == 1 && len(stones) == 1 && len(libs) == 1 {
		nb.ko = koPoint
	}
	return nb
}

// libsAfterPlay is the exact liberty count of col's chain after playing p
// (0 if illegal). KataGo uses cheaper bounds; exact values lead to the same
// ladder verdicts.
func (b *board) libsAfterPlay(p int, col int8) int {
	saved := b.ko
	b.ko = -1
	nb := b.play(p, col)
	b.ko = saved
	if nb == nil {
		return 0
	}
	return nb.libs(p)
}

// libertyGainingCaptures lists the liberties of opponent chains in atari
// adjacent to the chain at p.
func (b *board) libertyGainingCaptures(p int) []int {
	col := b.c[p]
	stones, _ := b.chain(p)
	var out []int
	seen := map[int]bool{}
	checked := map[int]bool{}
	for _, s := range stones {
		b.adj(s, func(q int) {
			if b.c[q] != -col {
				return
			}
			h := b.head(q)
			if checked[h] {
				return
			}
			_, libs := b.chain(q)
			if len(libs) == 1 {
				checked[h] = true
				for _, l := range libs {
					if !seen[l] {
						seen[l] = true
						out = append(out, l)
					}
				}
			}
		})
	}
	return out
}

func (b *board) wouldBeKoCapture(p int, col int8) bool {
	if b.c[p] != 0 {
		return false
	}
	capturable, ok := -1, true
	b.adj(p, func(q int) {
		if b.c[q] != -col {
			ok = false
			return
		}
		if b.libs(q) == 1 {
			if capturable != -1 {
				ok = false
			}
			capturable = q
		}
	})
	if !ok || capturable == -1 {
		return false
	}
	stones, _ := b.chain(capturable)
	return len(stones) == 1
}

const ladderBudget = 25000

type ladderSearch struct {
	loc     int
	pla     int8 // defender
	nodes   int
	aborted bool
	maxDep  int
}

// ladderCaptured reports whether the chain at loc (1 liberty if defender
// moves first, 2 otherwise) is captured in a ladder. Port of KataGo's
// Board::searchIsLadderCaptured.
func (b *board) ladderCaptured(loc int, defenderFirst bool) bool {
	libs := b.libs(loc)
	if libs > 2 || (defenderFirst && libs > 1) {
		return false
	}
	root := b
	if defenderFirst {
		root = b.clone()
		root.ko = -1 // assume every ko works for the defender
	}
	s := &ladderSearch{loc: loc, pla: b.c[loc], maxDep: b.size * b.size * 3 / 2}
	r := s.search(root, defenderFirst, 0)
	return r && !s.aborted
}

func (s *ladderSearch) search(b *board, isDefender bool, depth int) bool {
	if s.aborted {
		return false
	}
	if depth >= s.maxDep {
		return false
	}
	pla, opp := s.pla, -s.pla
	_, libList := b.chain(s.loc)
	libs := len(libList)
	if !isDefender && libs <= 1 {
		return true
	}
	if !isDefender && libs >= 3 {
		return false
	}
	if isDefender && libs >= 2 {
		return false
	}
	if isDefender && b.ko != -1 {
		return false
	}

	var moves []int
	if isDefender {
		moves = b.libertyGainingCaptures(s.loc)
		lone := libList[0]
		dup := false
		for _, m := range moves {
			dup = dup || m == lone
		}
		if !dup {
			moves = append(moves, lone)
		}
		after := b.libsAfterPlay(lone, pla)
		if after >= 3 {
			return false
		}
		if len(moves) == 1 && after <= 1 {
			return true
		}
	} else {
		m0, m1 := libList[0], libList[1]
		l0, l1 := b.immediateLibs(m0), b.immediateLibs(m1)
		if l0 == 0 && l1 == 0 && b.wouldBeKoCapture(m0, opp) && b.wouldBeKoCapture(m1, opp) {
			if min(b.libsAfterPlay(m0, pla), 3) <= 2 && min(b.libsAfterPlay(m1, pla), 3) <= 2 &&
				len(b.libertyGainingCaptures(s.loc)) == 0 {
				return true
			}
		}
		moves = []int{m0, m1}
		if !adjacent(m0, m1, b.size) {
			switch {
			case l0 >= 3 && l1 >= 3:
				return false
			case l0 >= 3:
				moves = []int{m0}
			case l1 >= 3:
				moves = []int{m1}
			}
		}
	}

	for _, mv := range moves {
		col := opp
		if isDefender {
			col = pla
		}
		nb := b.play(mv, col)
		if nb == nil {
			continue // illegal: counts as a failed move
		}
		if s.nodes >= ladderBudget {
			s.aborted = true
			return false
		}
		s.nodes++
		r := s.search(nb, !isDefender, depth+1)
		if s.aborted {
			return false
		}
		if isDefender && !r {
			return false
		}
		if !isDefender && r {
			return true
		}
	}
	return isDefender
}

// ladderCapturedAttackerFirst returns the attacker moves that ladder-capture
// the 2-liberty chain at loc (empty if none). Port of KataGo's
// searchIsLadderCapturedAttackerFirst2Libs.
func (b *board) ladderCapturedAttackerFirst(loc int) []int {
	_, libs := b.chain(loc)
	if len(libs) != 2 {
		return nil
	}
	opp := -b.c[loc]
	var working []int
	for _, mv := range libs {
		nb := b.play(mv, opp)
		if nb != nil && nb.ladderCaptured(loc, true) {
			working = append(working, mv)
		}
	}
	return working
}

func adjacent(a, b, size int) bool {
	d := a - b
	if d == size || d == -size {
		return true
	}
	return (d == 1 || d == -1) && a/size == b/size
}
