// game-cli: CLI de dos jugadores locales para probar el motor del juego.
// Uso: go run ./cmd/game-cli [tamaño] (por defecto 9)
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/scoring"
)

func main() {
	size := 9
	if len(os.Args) > 1 {
		if n, err := strconv.Atoi(os.Args[1]); err == nil {
			size = n
		}
	}

	cfg := gamestate.Config{
		BoardSize: size,
		Komi:      6.5,
		Superko:   false,
	}

	g, err := gamestate.NewGame(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error al crear partida: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("=== GonzaGo CLI — tablero %dx%d, komi %.1f ===\n", size, size, cfg.Komi)
	fmt.Println("Comandos: 'X Y' para colocar (ej: '4 4'), 'p' para pasar, 'r' para rendirse, 'q' para salir")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)
	for !g.IsOver() {
		printBoard(g)

		switch g.Phase {
		case gamestate.PhasePlaying:
			promptPlay(g, scanner)
		case gamestate.PhaseScoring:
			promptScoring(g, scanner)
		}
	}

	printResult(g)
}

func printBoard(g *gamestate.Game) {
	size := g.Config.BoardSize
	board := g.Board

	// Encabezado de columnas
	fmt.Print("   ")
	for x := 0; x < size; x++ {
		col := colLabel(x)
		fmt.Printf(" %s ", col)
	}
	fmt.Println()

	for y := 0; y < size; y++ {
		fmt.Printf("%2d ", size-y) // números de fila descendentes (estilo Go clásico)
		for x := 0; x < size; x++ {
			p := gamestate.Point{X: x, Y: y}
			var sym string
			switch {
			case g.Phase == gamestate.PhaseScoring && g.DeadStones[p]:
				c := board.At(p)
				if c == gamestate.Black {
					sym = " x "
				} else {
					sym = " o "
				}
			case board.At(p) == gamestate.Black:
				sym = " ● "
			case board.At(p) == gamestate.White:
				sym = " ○ "
			default:
				sym = " · "
			}
			fmt.Print(sym)
		}
		fmt.Printf(" %d\n", size-y)
	}

	// Pie de columnas
	fmt.Print("   ")
	for x := 0; x < size; x++ {
		fmt.Printf(" %s ", colLabel(x))
	}
	fmt.Println()
	fmt.Printf("Capturas — Negro: %d  Blanco: %d\n",
		board.Prisoners(gamestate.Black), board.Prisoners(gamestate.White))
	fmt.Println()
}

func promptPlay(g *gamestate.Game, scanner *bufio.Scanner) {
	color := "Negro"
	if g.ToMove == gamestate.White {
		color = "Blanco"
	}
	fmt.Printf("Turno de %s → ", color)

	if !scanner.Scan() {
		os.Exit(0)
	}
	line := strings.TrimSpace(scanner.Text())

	switch strings.ToLower(line) {
	case "q", "quit", "salir":
		fmt.Println("Saliendo.")
		os.Exit(0)
	case "p", "pass", "pasar":
		if err := g.Pass(g.ToMove); err != nil {
			fmt.Printf("Error: %v\n", err)
		} else {
			fmt.Printf("%s pasa.\n\n", color)
		}
	case "r", "resign", "rendirse":
		g.Resign(g.ToMove)
		fmt.Printf("%s se rinde.\n\n", color)
	default:
		p, err := parsePoint(line, g.Config.BoardSize)
		if err != nil {
			fmt.Printf("Entrada inválida: %v — usa 'col fila' (ej: 'E 5') o coordenadas numéricas '4 4'\n", err)
			return
		}
		if err := g.PlayMove(p, g.ToMove); err != nil {
			fmt.Printf("Movimiento ilegal: %v\n", err)
		}
	}
}

func promptScoring(g *gamestate.Game, scanner *bufio.Scanner) {
	fmt.Println("=== FASE DE PUNTUACIÓN ===")
	fmt.Println("Marca las piedras muertas con 'X Y', acepta con 'a', rechaza con 'r'")
	fmt.Print("→ ")

	if !scanner.Scan() {
		os.Exit(0)
	}
	line := strings.TrimSpace(scanner.Text())

	switch strings.ToLower(line) {
	case "a", "accept", "aceptar":
		color := "Negro"
		c := gamestate.Black
		if g.BlackAccepted {
			color = "Blanco"
			c = gamestate.White
		}
		done, err := g.AcceptScore(c)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			return
		}
		fmt.Printf("%s acepta la puntuación.\n", color)
		if done {
			return
		}
		// Pedir al otro jugador que acepte también
		fmt.Println("Esperando que el otro jugador acepte...")
		fmt.Print("→ ")
		if !scanner.Scan() {
			os.Exit(0)
		}
		line2 := strings.TrimSpace(scanner.Text())
		if strings.ToLower(line2) == "a" || strings.ToLower(line2) == "accept" {
			var c2 gamestate.Color
			if c == gamestate.Black {
				c2 = gamestate.White
			} else {
				c2 = gamestate.Black
			}
			g.AcceptScore(c2)
		} else {
			fmt.Println("Puntuación rechazada. Volviendo a jugar.")
			g.RejectScore(c)
		}
	case "r", "reject", "rechazar":
		g.RejectScore(gamestate.Black)
		fmt.Println("Puntuación rechazada. Continuando el juego.")
	default:
		p, err := parsePoint(line, g.Config.BoardSize)
		if err != nil {
			fmt.Printf("Entrada inválida: %v\n", err)
			return
		}
		if err := g.ToggleDeadStone(p); err != nil {
			fmt.Printf("Error: %v\n", err)
		} else {
			if g.DeadStones[p] {
				fmt.Printf("Piedra en %s marcada como muerta.\n", formatPoint(p, g.Config.BoardSize))
			} else {
				fmt.Printf("Piedra en %s desmarcada.\n", formatPoint(p, g.Config.BoardSize))
			}
		}
	}
}

func printResult(g *gamestate.Game) {
	printBoard(g)
	fmt.Println("=== PARTIDA TERMINADA ===")

	if g.Resigned != gamestate.Empty {
		loser := "Negro"
		if g.Resigned == gamestate.White {
			loser = "Blanco"
		}
		fmt.Printf("%s se rindió. ", loser)
	}

	// Calcular puntuación japonesa
	result := scoring.CalculateJapanese(g.Board, g.DeadStones, g.Config.Komi)
	g.Result = &gamestate.GameResult{Winner: result.Winner}

	winner := "Negro"
	if result.Winner == gamestate.White {
		winner = "Blanco"
	}

	fmt.Printf("Ganador: %s por %.1f puntos\n", winner, result.Margin)
	fmt.Printf("Negro: %d territorio + %d capturas = %.1f\n",
		result.BlackTerritory, result.BlackCaptures, result.BlackScore)
	fmt.Printf("Blanco: %d territorio + %d capturas + %.1f komi = %.1f\n",
		result.WhiteTerritory, result.WhiteCaptures, result.Komi, result.WhiteScore)
}

// colLabel devuelve la letra de columna en estilo Go (A-T, saltando I).
func colLabel(x int) string {
	labels := "ABCDEFGHJKLMNOPQRST"
	if x < len(labels) {
		return string(labels[x])
	}
	return "?"
}

// parsePoint acepta "E 5", "e5", "4 4" (0-indexed) o coordenadas mixtas.
func parsePoint(s string, size int) (gamestate.Point, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	parts := strings.Fields(s)

	if len(parts) == 2 {
		// Intentar "letra número" (ej: "E 5")
		if len(parts[0]) == 1 && parts[0][0] >= 'A' {
			col := colIndex(rune(parts[0][0]))
			row, err := strconv.Atoi(parts[1])
			if err == nil && col >= 0 {
				y := size - row // convertir número de fila a índice y
				return gamestate.Point{X: col, Y: y}, validatePoint(col, y, size)
			}
		}
		// Intentar "x y" numérico (0-indexed)
		x, err1 := strconv.Atoi(parts[0])
		y, err2 := strconv.Atoi(parts[1])
		if err1 == nil && err2 == nil {
			return gamestate.Point{X: x, Y: y}, validatePoint(x, y, size)
		}
	}

	// Intentar "E5" sin espacio
	if len(s) >= 2 && s[0] >= 'A' && s[0] <= 'T' {
		col := colIndex(rune(s[0]))
		row, err := strconv.Atoi(s[1:])
		if err == nil && col >= 0 {
			y := size - row
			return gamestate.Point{X: col, Y: y}, validatePoint(col, y, size)
		}
	}

	return gamestate.Point{}, fmt.Errorf("formato inválido '%s'", s)
}

func colIndex(r rune) int {
	labels := "ABCDEFGHJKLMNOPQRST"
	for i, c := range labels {
		if c == r {
			return i
		}
	}
	return -1
}

func validatePoint(x, y, size int) error {
	if x < 0 || x >= size || y < 0 || y >= size {
		return fmt.Errorf("coordenadas fuera del tablero (%d,%d) para tamaño %d", x, y, size)
	}
	return nil
}

func formatPoint(p gamestate.Point, size int) string {
	labels := "ABCDEFGHJKLMNOPQRST"
	col := "?"
	if p.X < len(labels) {
		col = string(labels[p.X])
	}
	return fmt.Sprintf("%s%d", col, size-p.Y)
}
