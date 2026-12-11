// Command scorebench measures automatic dead-stone detection on finished SGF
// games that ended by counting (RE[B+n] / RE[W+n]).
//
// Ground truth comes from two places in each game: the result (RE) and the
// territory markup KGS stores in the final node (TB/TW), which covers the
// dead stones the players agreed on. A stone of one color lying in the other
// color's markup is dead.
//
//	go run ./cmd/scorebench -model web/models/b6c96-ownership.bin <dir with .sgf files>
//
// With -katago, it also evaluates the same positions with the official KataGo
// binary (kata-raw-nn) and reports how far this package's ownership is from
// KataGo's.
package main

import (
	"bufio"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/katago"
	"github.com/gonzabobillo/gonzago/internal/scoring"
)

type game struct {
	file     string
	board    *gamestate.GameBoard
	toMove   gamestate.Color
	komi     float64
	rules    string
	handicap int
	winner   gamestate.Color
	margin   float64
	truth    map[gamestate.Point]bool
	bot      bool
}

func main() {
	modelPath := flag.String("model", "web/models/b6c96-ownership.bin", "compact ownership model")
	kataExe := flag.String("katago", "", "optional: KataGo executable to compare ownership against")
	kataModel := flag.String("katago-model", "", "model file for -katago")
	kataCfg := flag.String("katago-config", "", "GTP config for -katago")
	kataN := flag.Int("katago-n", 200, "positions to compare with -katago")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("usage: scorebench [flags] <sgf dir>")
	}

	f, err := os.Open(*modelPath)
	if err != nil {
		log.Fatal(err)
	}
	var model *katago.Model
	if strings.HasSuffix(*modelPath, ".txt.gz") {
		gz, gerr := gzip.NewReader(f)
		if gerr != nil {
			log.Fatal(gerr)
		}
		model, err = katago.ParseText(gz) // full float32 weights
	} else {
		model, err = katago.ReadBinary(f)
	}
	f.Close()
	if err != nil {
		log.Fatal(err)
	}

	games := loadGames(flag.Arg(0))
	fmt.Printf("%d scored games loaded\n\n", len(games))

	if *kataExe != "" {
		compareKataGo(model, games, *kataExe, *kataModel, *kataCfg, *kataN)
		return
	}

	// Sanity check of the ground truth: does the agreed dead-stone set
	// reproduce the recorded result under the game's rules?
	var consistent []*game
	for _, g := range games {
		if w, m, ok := score(g, g.truth); ok && w == g.winner && m == g.margin {
			consistent = append(consistent, g)
		}
	}
	fmt.Printf("ground truth reproduces RE exactly in %d/%d games; those are the test set\n\n", len(consistent), len(games))

	type method struct {
		name string
		f    func(*game) map[gamestate.Point]bool
	}
	thresholds := []float32{0, 0.5, 1, 2}
	owns := make(map[*game][]float32)
	var netTime time.Duration
	for _, g := range consistent {
		t := time.Now()
		owns[g] = model.Ownership(scoring.NetPosition(g.board, g.toMove, g.komi))
		netTime += time.Since(t)
	}
	methods := []method{
		{"Benson only", func(g *game) map[gamestate.Point]bool { return scoring.BensonDeadStones(g.board) }},
		{"Benson + enclosure (current)", func(g *game) map[gamestate.Point]bool { return scoring.DeadStones(g.board) }},
	}
	for _, th := range thresholds {
		th := th
		methods = append(methods, method{fmt.Sprintf("b6c96 net, threshold %.1f", th), func(g *game) map[gamestate.Point]bool {
			return scoring.DeadStonesFromOwnership(g.board, owns[g], th)
		}})
	}

	groups := []struct {
		name string
		keep func(*game) bool
	}{
		{"all games", func(*game) bool { return true }},
		{"human vs human", func(g *game) bool { return !g.bot }},
		{"Japanese rules", func(g *game) bool { return g.rules == "Japanese" }},
	}
	for _, grp := range groups {
		var set []*game
		for _, g := range consistent {
			if grp.keep(g) {
				set = append(set, g)
			}
		}
		fmt.Printf("== %s (%d games) ==\n", grp.name, len(set))
		fmt.Printf("%-30s %12s %12s %12s %10s %10s\n", "method", "exact dead", "exact score", "winner", "false dead", "missed")
		for _, m := range methods {
			var exactDead, exactScore, winner, falseDead, missed int
			for _, g := range set {
				d := m.f(g)
				fd, md := diff(g.board, d, g.truth)
				falseDead += fd
				missed += md
				if fd == 0 && md == 0 {
					exactDead++
				}
				w, mg, _ := score(g, d)
				if w == g.winner {
					winner++
					if mg == g.margin {
						exactScore++
					}
				}
			}
			n := float64(len(set))
			fmt.Printf("%-30s %11.1f%% %11.1f%% %11.1f%% %10d %10d\n", m.name,
				100*float64(exactDead)/n, 100*float64(exactScore)/n, 100*float64(winner)/n, falseDead, missed)
		}
		fmt.Println()
	}
	fmt.Printf("net: %d evaluations, %.1f ms each (native, 1 thread)\n", len(consistent), float64(netTime.Milliseconds())/float64(len(consistent)))
}

// diff counts stones marked dead that are alive in the truth, and dead
// stones that were not marked.
func diff(b *gamestate.GameBoard, got, truth map[gamestate.Point]bool) (falseDead, missed int) {
	b.ForEach(func(p gamestate.Point, c gamestate.Color) {
		if c == gamestate.Empty {
			return
		}
		switch {
		case got[p] && !truth[p]:
			falseDead++
		case truth[p] && !got[p]:
			missed++
		}
	})
	return
}

// score computes the result under the game's rules. Japanese: territory +
// prisoners. Chinese (KGS): area, and White gets one point per handicap stone.
func score(g *game, dead map[gamestate.Point]bool) (gamestate.Color, float64, bool) {
	var b, w float64
	switch g.rules {
	case "Japanese":
		r := scoring.CalculateJapanese(g.board, dead, g.komi)
		b, w = r.BlackScore, r.WhiteScore
	case "Chinese":
		tm := scoring.TerritoryMap(g.board, dead)
		g.board.ForEach(func(p gamestate.Point, c gamestate.Color) {
			if dead[p] {
				c = gamestate.Empty
			}
			switch {
			case c == gamestate.Black || tm[p] == scoring.TerritoryBlack:
				b++
			case c == gamestate.White || tm[p] == scoring.TerritoryWhite:
				w++
			}
		})
		w += g.komi
		if g.handicap > 1 {
			w += float64(g.handicap)
		}
	default:
		return gamestate.Empty, 0, false
	}
	switch {
	case b > w:
		return gamestate.Black, b - w, true
	case w > b:
		return gamestate.White, w - b, true
	}
	return gamestate.Empty, 0, true
}

// ---------------------------------------------------------------------------
// SGF loading (main line only, which is all KGS records contain).

type node map[string][]string

func parseSGF(s string) []node {
	var nodes []node
	var cur node
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '(':
			depth++
			if depth > 1 {
				return nodes // ignore variations
			}
		case c == ';':
			cur = node{}
			nodes = append(nodes, cur)
		case c >= 'A' && c <= 'Z' && cur != nil:
			j := i
			for j < len(s) && s[j] >= 'A' && s[j] <= 'Z' {
				j++
			}
			key := s[i:j]
			i = j
			for {
				for i < len(s) && (s[i] == ' ' || s[i] == '\n' || s[i] == '\r' || s[i] == '\t') {
					i++
				}
				if i >= len(s) || s[i] != '[' {
					break
				}
				k := i + 1
				for k < len(s) && s[k] != ']' {
					if s[k] == '\\' {
						k++
					}
					k++
				}
				cur[key] = append(cur[key], s[i+1:min(k, len(s))])
				i = k + 1
			}
			i--
		}
	}
	return nodes
}

func loadGames(dir string) []*game {
	var files []string
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(p, ".sgf") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	var games []*game
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if g := loadGame(f, parseSGF(string(data))); g != nil {
			games = append(games, g)
		}
	}
	return games
}

func loadGame(file string, nodes []node) *game {
	if len(nodes) == 0 {
		return nil
	}
	root := nodes[0]
	get := func(k string) string {
		if v := root[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	size, _ := strconv.Atoi(get("SZ"))
	re := get("RE")
	if size == 0 || len(re) < 3 || (re[0] != 'B' && re[0] != 'W') || re[1] != '+' {
		return nil
	}
	margin, err := strconv.ParseFloat(re[2:], 64)
	if err != nil {
		return nil // resignation, time, forfeit
	}
	board, err := gamestate.NewGameBoard(size)
	if err != nil {
		return nil
	}
	g := &game{file: file, board: board, rules: get("RU"), margin: margin, winner: gamestate.White}
	if re[0] == 'B' {
		g.winner = gamestate.Black
	}
	g.komi, _ = strconv.ParseFloat(get("KM"), 64)
	g.handicap, _ = strconv.Atoi(get("HA"))
	pb, pw := strings.ToLower(get("PB")), strings.ToLower(get("PW"))
	g.bot = strings.Contains(pb, "bot") || strings.Contains(pw, "bot")

	pt := func(v string) (gamestate.Point, bool) {
		if len(v) != 2 {
			return gamestate.Point{}, false
		}
		x, y := int(v[0]-'a'), int(v[1]-'a')
		if x < 0 || y < 0 || x >= size || y >= size {
			return gamestate.Point{}, false
		}
		return gamestate.Point{X: x, Y: y}, true
	}
	for _, v := range root["AB"] {
		if p, ok := pt(v); ok && board.PlaceStone(p, gamestate.Black, false) != nil {
			return nil
		}
	}
	for _, v := range root["AW"] {
		if p, ok := pt(v); ok && board.PlaceStone(p, gamestate.White, false) != nil {
			return nil
		}
	}
	g.toMove = gamestate.Black
	if g.handicap > 1 {
		g.toMove = gamestate.White
	}
	var tb, tw []string
	for _, n := range nodes {
		for _, c := range []gamestate.Color{gamestate.Black, gamestate.White} {
			key := "B"
			if c == gamestate.White {
				key = "W"
			}
			v, ok := n[key]
			if !ok {
				continue
			}
			if p, ok := pt(v[0]); ok {
				if board.PlaceStone(p, c, false) != nil {
					return nil
				}
			}
			g.toMove = c.Opponent()
		}
		if v, ok := n["TB"]; ok {
			tb = v
		}
		if v, ok := n["TW"]; ok {
			tw = v
		}
	}
	if tb == nil && tw == nil {
		return nil
	}
	g.truth = make(map[gamestate.Point]bool)
	for _, v := range tb {
		if p, ok := pt(v); ok && board.At(p) == gamestate.White {
			g.truth[p] = true
		}
	}
	for _, v := range tw {
		if p, ok := pt(v); ok && board.At(p) == gamestate.Black {
			g.truth[p] = true
		}
	}
	return g
}

// ---------------------------------------------------------------------------
// Comparison with the official KataGo binary.

func compareKataGo(model *katago.Model, games []*game, exe, modelFile, cfg string, n int) {
	cmd := exec.Command(exe, "gtp", "-model", modelFile, "-config", cfg)
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		log.Fatal(err)
	}
	r := bufio.NewReader(stdout)
	send := func(c string) string {
		fmt.Fprintln(stdin, c)
		var resp []string
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				log.Fatal(err)
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" && len(resp) > 0 {
				break
			}
			if line != "" {
				resp = append(resp, line)
			}
		}
		if !strings.HasPrefix(resp[0], "=") {
			log.Fatalf("%s: %v", c, resp)
		}
		return strings.Join(resp, " ")
	}

	const cols = "ABCDEFGHJKLMNOPQRST"
	var maxDiff, sumDiff float64
	var points, signFlips, positions int
	for _, g := range games {
		if positions >= n {
			break
		}
		size := g.board.Size()
		var sp []string
		g.board.ForEach(func(p gamestate.Point, c gamestate.Color) {
			if c == gamestate.Empty {
				return
			}
			col := "B"
			if c == gamestate.White {
				col = "W"
			}
			sp = append(sp, col, fmt.Sprintf("%c%d", cols[p.X], size-p.Y))
		})
		send(fmt.Sprintf("boardsize %d", size))
		send("clear_board")
		send("kata-set-rules japanese") // resets komi, so set komi after
		send(fmt.Sprintf("komi %g", g.komi))
		send("set_position " + strings.Join(sp, " "))
		resp := send("kata-raw-nn 0")
		f := strings.Fields(resp)
		idx := -1
		for i, t := range f {
			if t == "whiteOwnership" {
				idx = i + 1
			}
		}
		if idx < 0 || idx+size*size > len(f) {
			log.Fatalf("no ownership in %q", resp)
		}
		// set_position leaves Black to move.
		own := model.Ownership(scoring.NetPosition(g.board, gamestate.Black, g.komi))
		for i := 0; i < size*size; i++ {
			ref, _ := strconv.ParseFloat(f[idx+i], 64)
			ref = -ref // KataGo reports White's ownership
			mine := math.Tanh(float64(own[i]))
			d := math.Abs(mine - ref)
			sumDiff += d
			maxDiff = math.Max(maxDiff, d)
			if (mine > 0) != (ref > 0) && math.Abs(ref) > 0.05 {
				signFlips++
			}
			points++
		}
		positions++
	}
	fmt.Fprintln(stdin, "quit")
	cmd.Wait()
	fmt.Printf("KataGo comparison on %d positions (%d points):\n", positions, points)
	fmt.Printf("  mean |diff| %.2e   max |diff| %.2e   sign flips (|own|>0.05): %d\n", sumDiff/float64(points), maxDiff, signFlips)
}
