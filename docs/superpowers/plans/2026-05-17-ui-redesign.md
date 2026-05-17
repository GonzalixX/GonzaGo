# GonzaGo UI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rediseñar toda la UI de GonzaGo con paleta Deep Violet + Neon Magenta, priorizando la pantalla de juego con HUDs flotantes y score card overlay.

**Architecture:** Custom Fyne Theme aplicado globalmente para que todos los widgets hereden los colores violet/magenta automáticamente. La pantalla de juego se reconstruye con `container.NewStack` (tablero full-area + HUDs flotantes encima). El tablero custom (`canvas.Raster`) actualiza sus constantes de color directamente.

**Tech Stack:** Go, Fyne v2 (`fyne.io/fyne/v2`), `canvas.Rectangle` con `CornerRadius` para píldoras, `container.NewStack` para overlays.

---

## File Map

| File | Action | Responsibility |
|---|---|---|
| `internal/ui/theme.go` | Create | Custom Fyne theme + shared color constants |
| `cmd/client/main.go` | Modify | Wire `ui.GonzaTheme` on app start |
| `cmd/client/main_js.go` | Modify | Wire `ui.GonzaTheme` on app start |
| `internal/ui/board.go` | Modify | New color vars + `drawGlowDot` helper |
| `internal/ui/game.go` | Modify | New struct fields + `buildWidgets` + `canvas()` + `refreshUI` |

---

## Task 1: Custom Fyne Theme

**Files:**
- Create: `internal/ui/theme.go`

- [ ] **Step 1: Create the file**

```go
package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// GonzaTheme is the Deep Violet + Neon Magenta theme for all screens.
var GonzaTheme fyne.Theme = &gonzaTheme{}

// Shared color constants used across game.go and board.go.
var (
	colPillInactive = color.RGBA{22, 14, 30, 224}   // dark violet bg, dimmed pill
	colPillActive   = color.RGBA{255, 60, 180, 25}   // faint magenta bg, active pill
	colNeonDim      = color.RGBA{255, 60, 180, 56}   // ~22% opacity — borders, separators
	colNeonBright   = color.RGBA{255, 60, 180, 179}  // ~70% opacity — active borders
)

type gonzaTheme struct{}

func (t *gonzaTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return color.RGBA{26, 16, 32, 255}   // #1a1020
	case theme.ColorNameButton:
		return color.RGBA{46, 31, 66, 255}   // #2e1f42
	case theme.ColorNameDisabledButton:
		return color.RGBA{36, 24, 50, 255}
	case theme.ColorNameDisabled:
		return color.RGBA{255, 60, 180, 80}
	case theme.ColorNameForeground:
		return color.RGBA{240, 232, 255, 255} // #f0e8ff
	case theme.ColorNamePrimary:
		return color.RGBA{255, 60, 180, 255}  // #ff3cb4
	case theme.ColorNameFocus:
		return color.RGBA{255, 60, 180, 200}
	case theme.ColorNameHover:
		return color.RGBA{255, 60, 180, 40}
	case theme.ColorNameInputBackground:
		return color.RGBA{46, 31, 66, 255}
	case theme.ColorNameInputBorder:
		return color.RGBA{255, 60, 180, 90}
	case theme.ColorNamePlaceHolder:
		return color.RGBA{255, 60, 180, 115}
	case theme.ColorNamePressed:
		return color.RGBA{255, 60, 180, 60}
	case theme.ColorNameScrollBar:
		return color.RGBA{255, 60, 180, 77}
	case theme.ColorNameSeparator:
		return color.RGBA{255, 60, 180, 56}
	case theme.ColorNameShadow:
		return color.RGBA{0, 0, 0, 128}
	case theme.ColorNameHeaderBackground:
		return color.RGBA{21, 13, 29, 255}
	case theme.ColorNameMenuBackground:
		return color.RGBA{26, 16, 32, 255}
	case theme.ColorNameOverlayBackground:
		return color.RGBA{26, 16, 32, 230}
	case theme.ColorNameSuccess:
		return color.RGBA{0, 220, 100, 255}
	case theme.ColorNameWarning:
		return color.RGBA{255, 200, 0, 255}
	case theme.ColorNameError:
		return color.RGBA{255, 60, 90, 255}
	default:
		return theme.DefaultTheme().Color(name, variant)
	}
}

func (t *gonzaTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

func (t *gonzaTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

func (t *gonzaTheme) Size(name fyne.ThemeSizeName) float32 {
	return theme.DefaultTheme().Size(name)
}
```

- [ ] **Step 2: Verify it compiles**

```powershell
go build ./internal/ui/...
```

Expected: no errors.

---

## Task 2: Wire Theme in Client Entrypoints

**Files:**
- Modify: `cmd/client/main.go:31`
- Modify: `cmd/client/main_js.go:30`

- [ ] **Step 1: Wire theme in desktop client**

In `cmd/client/main.go`, add `a.Settings().SetTheme(ui.GonzaTheme)` after `app.NewWithID`:

```go
func main() {
	serverURL := os.Getenv("SERVER_URL")
	if serverURL == "" && len(os.Args) > 1 {
		serverURL = os.Args[1]
	}
	if serverURL == "" {
		serverURL = "wss://gonzago.onrender.com/ws"
	}

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.Settings().SetTheme(ui.GonzaTheme)  // ← add this line
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL, "").Run()
}
```

- [ ] **Step 2: Wire theme in WASM client**

In `cmd/client/main_js.go`, same change after `app.NewWithID`:

```go
func main() {
	loc := js.Global().Get("location")
	proto := "wss"
	if loc.Get("protocol").String() == "http:" {
		proto = "ws"
	}
	serverURL := proto + "://" + loc.Get("host").String() + "/ws"

	var resetToken string
	if loc.Get("pathname").String() == "/reset-password" {
		search := loc.Get("search").String()
		if len(search) > 1 {
			q, _ := url.ParseQuery(search[1:])
			resetToken = q.Get("token")
		}
	}

	a := app.NewWithID("com.gonzabobillo.gonzago")
	a.Settings().SetTheme(ui.GonzaTheme)  // ← add this line
	a.SetIcon(resourceIconPng)
	ui.NewApp(a, serverURL, resetToken).Run()
}
```

- [ ] **Step 3: Build WASM and verify in browser**

```powershell
$env:GOOS="js"; $env:GOARCH="wasm"
go build -o web/gonzago.wasm ./cmd/client
$env:GOOS=""; $env:GOARCH=""
go run ./cmd/server
```

Open http://localhost:8080 and hard-refresh (`Ctrl+Shift+R`).

Expected: login screen has **dark violet background** (`#1a1020`), inputs with magenta borders, buttons in magenta. All standard Fyne widgets should reflect the new palette.

- [ ] **Step 4: Commit**

```powershell
git add internal/ui/theme.go cmd/client/main.go cmd/client/main_js.go
git commit -m "feat(ui): add deep violet + neon magenta Fyne theme"
```

---

## Task 3: Update Board Colors and Glow

**Files:**
- Modify: `internal/ui/board.go`

- [ ] **Step 1: Replace color constants**

Replace the `var` block at the top of `board.go` (lines 22–33):

```go
var (
	colBg         = color.RGBA{46, 31, 66, 255}    // #2e1f42 — lighter purple (black stones visible)
	colGrid       = color.RGBA{255, 60, 180, 82}    // magenta grid ~32% opacity
	colHoshi      = color.RGBA{255, 60, 180, 140}   // magenta hoshi dots
	colBlackStone = color.RGBA{15, 10, 22, 255}     // very dark purple-black
	colWhiteStone = color.RGBA{240, 232, 255, 255}  // lavender-white #f0e8ff
	colWhiteEdge  = color.RGBA{160, 140, 190, 255}  // lavender edge
	colDeadMark   = color.RGBA{255, 60, 180, 255}   // neon magenta X
	colLastMove   = color.RGBA{255, 60, 180, 230}   // neon magenta dot (both colors)
	colTerBlack   = color.RGBA{10, 5, 20, 166}      // dark territory dot
	colTerWhite   = color.RGBA{240, 232, 255, 115}  // light territory dot
)
```

Note: `colLastBlack` and `colLastWhite` are merged into a single `colLastMove` — the neon dot is always magenta regardless of stone color.

- [ ] **Step 2: Add drawGlowDot helper**

Add this function at the end of `board.go` (after `hoshiPoints`):

```go
// drawGlowDot draws a neon glow dot by layering concentric circles at decreasing opacity.
func drawGlowDot(img *image.RGBA, cx, cy, r int, col color.RGBA) {
	for i := 4; i >= 1; i-- {
		gc := color.RGBA{col.R, col.G, col.B, col.A / uint8(i*2)}
		fillCircle(img, cx, cy, r+i*2, gc)
	}
	fillCircle(img, cx, cy, r, col)
}
```

- [ ] **Step 3: Update hoshi drawing to use colHoshi**

In the `draw` method, find the hoshi block (around line 124) and replace `colGrid` with `colHoshi`:

```go
// Star points (hoshi).
hr := int(step*0.09) + 1
for _, p := range hoshiPoints(b.BoardSize) {
	cx := offX + int(margin+float32(p[0])*step)
	cy := offY + int(margin+float32(p[1])*step)
	fillCircle(img, cx, cy, hr, colHoshi)  // was colGrid
}
```

- [ ] **Step 4: Update black stone drawing with improved highlight**

In the `draw` method, find the stone drawing block (around line 162) and replace:

```go
case gamestate.Black:
	fillCircle(img, cx, cy, stoneR, colBlackStone)
	// Highlight — visible against new board bg
	fillCircle(img, cx-stoneR/4, cy-stoneR/4, stoneR/4, color.RGBA{80, 60, 110, 150})
case gamestate.White:
	fillCircle(img, cx, cy, stoneR, colWhiteStone)
	drawCircleOutline(img, cx, cy, stoneR, colWhiteEdge)
	// Highlight
	fillCircle(img, cx-stoneR/4, cy-stoneR/4, stoneR/4, color.RGBA{255, 255, 255, 160})
```

- [ ] **Step 5: Update last-move indicator to use drawGlowDot**

Find the last-move block (around line 180). Replace both `case gamestate.Black:` and `case gamestate.White:` with a single `drawGlowDot` call:

```go
// Last-move indicator dot — neon magenta glow regardless of stone color.
if b.LastMove != nil && b.GetColor != nil {
	cx := offX + int(margin+float32(b.LastMove.X)*step)
	cy := offY + int(margin+float32(b.LastMove.Y)*step)
	dotR := stoneR / 4
	drawGlowDot(img, cx, cy, dotR, colLastMove)
}
```

- [ ] **Step 6: Build WASM and verify board in browser**

```powershell
$env:GOOS="js"; $env:GOARCH="wasm"
go build -o web/gonzago.wasm ./cmd/client
$env:GOOS=""; $env:GOARCH=""
go run ./cmd/server
```

Open http://localhost:8080, log in, start a local game.

Expected:
- Board background is **purple-slate** (`#2e1f42`) — clearly different from black stones
- Grid lines are faint magenta
- Star points are magenta dots
- Black stones are dark purple-black, clearly visible against the board
- White stones are lavender-white
- Last-move indicator is a magenta neon dot with glow rings

- [ ] **Step 7: Run existing board tests**

```powershell
go test ./internal/ui/... -v -run TestBoard
```

Expected: PASS (or "no test files" if tests don't cover the renamed constants — adjust test references to `colLastMove` if needed).

- [ ] **Step 8: Commit**

```powershell
git add internal/ui/board.go
git commit -m "feat(ui): restyle board — violet bg, magenta grid, neon last-move glow"
```

---

## Task 4: Rebuild GameScreen Struct and buildWidgets

**Files:**
- Modify: `internal/ui/game.go`

This task replaces the old sidebar widgets (captureLbl, komiLbl, scoreLbl, phaseLbl) with the new floating HUD fields. The old fields are removed; all references in `refreshUI` and `canvas()` will be replaced in Tasks 5 and 6.

- [ ] **Step 1: Replace GameScreen struct definition**

Replace the entire `GameScreen` struct (lines 18–43 of `game.go`) with:

```go
// GameScreen manages one full game (local or P2P).
type GameScreen struct {
	app          *App
	game         *gamestate.Game
	myColor      gamestate.Color // Empty = local two-player
	peer         *p2p.Peer       // nil = local
	sig          *signaling.Client
	myID         string
	myName       string
	opponentName string
	gameOverOnce sync.Once

	mu       sync.RWMutex
	lastMove *gamestate.Point

	// Board
	board *BoardWidget

	// Floating player HUDs
	opponentPillBg  *canvas.Rectangle
	myPillBg        *canvas.Rectangle
	opponentStoneLbl *widget.Label // "●" or "○" — set in refreshUI
	myStoneLbl       *widget.Label // "●" or "○" — set in refreshUI
	opponentNameLbl *widget.Label
	myNameLbl       *widget.Label
	opponentCapLbl  *widget.Label
	myCapLbl        *widget.Label
	opponentKomiLbl *widget.Label
	myKomiLbl       *widget.Label

	// Action buttons
	passBtn   *widget.Button
	resignBtn *widget.Button
	acceptBtn *widget.Button
	rejectBtn *widget.Button

	// Score card overlay
	scoreCardCont  *fyne.Container
	scoreBlackLbl  *widget.Label
	scoreWhiteLbl  *widget.Label
	scoreWinnerLbl *widget.Label
	phaseLbl       *widget.Label
}
```

- [ ] **Step 2: Replace buildWidgets**

Replace the entire `buildWidgets` method with:

```go
func (gs *GameScreen) buildWidgets() {
	size := gs.game.Config.BoardSize

	gs.board = NewBoardWidget(size)
	gs.board.GetColor = func(x, y int) gamestate.Color {
		gs.mu.RLock()
		defer gs.mu.RUnlock()
		return gs.game.Board.At(gamestate.Point{X: x, Y: y})
	}
	gs.board.IsDead = func(x, y int) bool {
		gs.mu.RLock()
		defer gs.mu.RUnlock()
		return gs.game.DeadStones[gamestate.Point{X: x, Y: y}]
	}
	gs.board.OnTap = gs.handleBoardTap

	// Player HUD labels (stone symbols are set dynamically in refreshUI)
	gs.opponentStoneLbl = widget.NewLabel("○")
	gs.myStoneLbl = widget.NewLabel("●")
	gs.opponentNameLbl = widget.NewLabel("")
	gs.myNameLbl = widget.NewLabel("")
	gs.opponentCapLbl = widget.NewLabel("")
	gs.myCapLbl = widget.NewLabel("")
	gs.opponentKomiLbl = widget.NewLabel("")
	gs.myKomiLbl = widget.NewLabel("")

	// Pill backgrounds (canvas.Rectangle with CornerRadius for pill shape)
	gs.opponentPillBg = canvas.NewRectangle(colPillInactive)
	gs.opponentPillBg.CornerRadius = 20
	gs.opponentPillBg.StrokeWidth = 1
	gs.opponentPillBg.StrokeColor = colNeonDim

	gs.myPillBg = canvas.NewRectangle(colPillInactive)
	gs.myPillBg.CornerRadius = 20
	gs.myPillBg.StrokeWidth = 1
	gs.myPillBg.StrokeColor = colNeonDim

	// Action buttons
	gs.passBtn = widget.NewButton("PASS", gs.doPass)
	gs.passBtn.Importance = widget.HighImportance
	gs.resignBtn = widget.NewButton("RESIGN", gs.doResign)
	gs.resignBtn.Importance = widget.DangerImportance
	gs.acceptBtn = widget.NewButton("✓ ACCEPT", gs.doAcceptScore)
	gs.acceptBtn.Importance = widget.HighImportance
	gs.rejectBtn = widget.NewButton("✗ REJECT", gs.doRejectScore)

	// Score card labels and container
	gs.scoreBlackLbl = widget.NewLabel("")
	gs.scoreWhiteLbl = widget.NewLabel("")
	gs.scoreWinnerLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	gs.phaseLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	gs.scoreCardCont = gs.buildScoreCard()
	gs.scoreCardCont.Hide()
}

// buildScoreCard assembles the floating score overlay container.
func (gs *GameScreen) buildScoreCard() *fyne.Container {
	blackRow := container.NewHBox(widget.NewLabel("●"), gs.scoreBlackLbl)
	whiteRow := container.NewHBox(widget.NewLabel("○"), gs.scoreWhiteLbl)

	content := container.NewVBox(
		widget.NewLabelWithStyle("RESULTADO FINAL", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		widget.NewSeparator(),
		blackRow,
		whiteRow,
		gs.scoreWinnerLbl,
		widget.NewSeparator(),
		gs.phaseLbl,
		container.NewCenter(container.NewHBox(gs.acceptBtn, gs.rejectBtn)),
	)
	return container.NewCenter(widget.NewCard("", "", content))
}
```

- [ ] **Step 3: Add canvas import**

Make sure `fyne.io/fyne/v2/canvas` is in the import block of `game.go`. The file currently imports `widget` and `container` but not `canvas`. Add it:

```go
import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/p2p"
	"github.com/gonzabobillo/gonzago/internal/scoring"
	"github.com/gonzabobillo/gonzago/internal/signaling"
)
```

- [ ] **Step 4: Verify it compiles (canvas() and refreshUI still reference old fields — that's OK for now)**

```powershell
go build ./internal/ui/...
```

Expected: compile errors referencing old field names in `canvas()` and `refreshUI` — that's expected and will be fixed in Tasks 5 and 6. If there are errors only from those two methods, proceed.

---

## Task 5: Rebuild canvas() Layout

**Files:**
- Modify: `internal/ui/game.go` — `canvas()` method

- [ ] **Step 1: Replace the canvas() method entirely**

```go
// canvas builds and returns the complete fyne layout for this screen.
func (gs *GameScreen) canvas() fyne.CanvasObject {
	// Opponent pill — top-left
	opponentContent := container.NewHBox(
		gs.opponentStoneLbl, // set dynamically in refreshUI
		gs.opponentNameLbl,
		widget.NewSeparator(),
		gs.opponentCapLbl,
		gs.opponentKomiLbl,
	)
	opponentPill := container.NewStack(
		gs.opponentPillBg,
		container.NewPadded(opponentContent),
	)

	// My pill — top-right
	myContent := container.NewHBox(
		gs.myStoneLbl, // set dynamically in refreshUI
		gs.myNameLbl,
		widget.NewSeparator(),
		gs.myCapLbl,
		gs.myKomiLbl,
	)
	myPill := container.NewStack(
		gs.myPillBg,
		container.NewPadded(myContent),
	)

	// Top bar: opponent left, me right, nothing in center
	topBar := container.NewBorder(nil, nil, opponentPill, myPill)

	// Bottom bar: action buttons centered
	bottomBar := container.NewCenter(
		container.NewHBox(gs.passBtn, gs.resignBtn, gs.acceptBtn, gs.rejectBtn),
	)

	// Board area: board fills space, score card overlaid on top
	boardArea := container.NewStack(gs.board, gs.scoreCardCont)

	gs.refreshUI()
	return container.NewBorder(
		container.NewPadded(topBar),
		container.NewPadded(bottomBar),
		nil, nil,
		boardArea,
	)
}
```

Note: `gs.opponentStoneLbl` and `gs.myStoneLbl` are initialized empty and set correctly by the first `refreshUI()` call at the end of this method. Do not hardcode "●"/"○" here.

- [ ] **Step 2: Compile check**

```powershell
go build ./internal/ui/...
```

Expected: still compile errors in `refreshUI` (old fields). That's expected.

---

## Task 6: Rewrite refreshUI

**Files:**
- Modify: `internal/ui/game.go` — `refreshUI` method

- [ ] **Step 1: Replace the entire refreshUI method**

```go
// refreshUI updates all widgets from the current game state.
// Must be called on the main goroutine (or via fyne.Do).
func (gs *GameScreen) refreshUI() {
	gs.mu.RLock()
	g := gs.game
	phase := g.Phase
	toMove := g.ToMove
	blackCap := g.Board.Prisoners(gamestate.Black)
	whiteCap := g.Board.Prisoners(gamestate.White)
	blackAccepted := g.BlackAccepted
	whiteAccepted := g.WhiteAccepted
	resigned := g.Resigned
	komi := g.Config.Komi
	boardSize := g.Config.BoardSize
	gs.mu.RUnlock()

	// Determine which pill is "left" (opponent) and "right" (me),
	// and which player is currently active.
	var leftName, rightName string
	var leftIsBlack bool // true = left pill plays Black
	var leftTurn bool    // true = left pill player's turn

	if gs.peer != nil {
		opponentColor := gamestate.White
		if gs.myColor == gamestate.White {
			opponentColor = gamestate.Black
		}
		leftName = gs.opponentName
		rightName = gs.myName
		leftIsBlack = (opponentColor == gamestate.Black)
		leftTurn = (toMove == opponentColor)
	} else {
		// Local game: Black on left, White on right
		leftName = "Black"
		rightName = "White"
		leftIsBlack = true
		leftTurn = (toMove == gamestate.Black)
	}

	// Captures
	var leftCap, rightCap int
	if leftIsBlack {
		leftCap = blackCap
		rightCap = whiteCap
	} else {
		leftCap = whiteCap
		rightCap = blackCap
	}

	// Komi only for White player
	leftKomi, rightKomi := "", ""
	if leftIsBlack {
		rightKomi = fmt.Sprintf("komi %.1f", komi)
	} else {
		leftKomi = fmt.Sprintf("komi %.1f", komi)
	}

	// Stone symbols — ● for Black player, ○ for White player
	if leftIsBlack {
		gs.opponentStoneLbl.SetText("●")
		gs.myStoneLbl.SetText("○")
	} else {
		gs.opponentStoneLbl.SetText("○")
		gs.myStoneLbl.SetText("●")
	}
	gs.opponentNameLbl.SetText(leftName)
	gs.myNameLbl.SetText(rightName)
	gs.opponentCapLbl.SetText(fmt.Sprintf("cap %d", leftCap))
	gs.myCapLbl.SetText(fmt.Sprintf("cap %d", rightCap))
	gs.opponentKomiLbl.SetText(leftKomi)
	gs.myKomiLbl.SetText(rightKomi)

	// Pill active state — only during PhasePlaying
	if phase == gamestate.PhasePlaying {
		setPillActive(gs.opponentPillBg, leftTurn)
		setPillActive(gs.myPillBg, !leftTurn)
	} else {
		setPillActive(gs.opponentPillBg, false)
		setPillActive(gs.myPillBg, false)
	}
	gs.opponentPillBg.Refresh()
	gs.myPillBg.Refresh()

	// Phase-specific UI
	switch phase {
	case gamestate.PhasePlaying:
		gs.passBtn.Show()
		gs.resignBtn.Show()
		gs.acceptBtn.Hide()
		gs.rejectBtn.Hide()
		gs.scoreCardCont.Hide()
		gs.board.TerritoryMap = nil

	case gamestate.PhaseScoring:
		gs.passBtn.Hide()
		gs.resignBtn.Hide()
		gs.acceptBtn.Show()
		gs.rejectBtn.Show()
		gs.scoreCardCont.Show()

		accepted := ""
		if blackAccepted {
			accepted += "Black ✓  "
		}
		if whiteAccepted {
			accepted += "White ✓"
		}
		gs.phaseLbl.SetText(accepted)
		gs.updateScoreCard(komi, resigned, false)

	case gamestate.PhaseEnded:
		gs.passBtn.Hide()
		gs.resignBtn.Hide()
		gs.acceptBtn.Hide()
		gs.rejectBtn.Hide()
		gs.scoreCardCont.Show()
		gs.phaseLbl.SetText("")
		gs.updateScoreCard(komi, resigned, true)

		// Online: send game_over once and return to lobby after 4s.
		if gs.peer != nil && gs.sig != nil {
			gs.gameOverOnce.Do(func() {
				gs.mu.RLock()
				result := scoring.CalculateJapanese(gs.game.Board, gs.game.DeadStones, gs.game.Config.Komi)
				resigned := gs.game.Resigned
				gs.mu.RUnlock()

				winnerColor := "draw"
				if resigned != gamestate.Empty {
					if resigned == gamestate.Black {
						winnerColor = "white"
					} else {
						winnerColor = "black"
					}
				} else if result.Winner == gamestate.Black {
					winnerColor = "black"
				} else if result.Winner == gamestate.White {
					winnerColor = "white"
				}

				gs.sig.Send(signaling.Message{
					Type:        "game_over",
					WinnerColor: winnerColor,
					BlackScore:  result.BlackScore,
					WhiteScore:  result.WhiteScore,
					BoardSize:   boardSize,
					Komi:        komi,
				})

				time.AfterFunc(4*time.Second, func() {
					fyne.Do(func() {
						gs.peer.Close()
						gs.app.ShowLobby(gs.sig, gs.myID, gs.myName, boardSize, komi, nil)
					})
				})
			})
		}
	}

	gs.board.Refresh()
}

// setPillActive updates a pill background rectangle for active/inactive state.
func setPillActive(bg *canvas.Rectangle, active bool) {
	if active {
		bg.FillColor = colPillActive
		bg.StrokeColor = colNeonBright
	} else {
		bg.FillColor = colPillInactive
		bg.StrokeColor = colNeonDim
	}
}

// updateScoreCard refreshes the score card with current territory + captures.
func (gs *GameScreen) updateScoreCard(komi float64, resigned gamestate.Color, ended bool) {
	gs.mu.RLock()
	result := scoring.CalculateJapanese(gs.game.Board, gs.game.DeadStones, komi)
	tmap := scoring.TerritoryMap(gs.game.Board, gs.game.DeadStones)
	blackPrisoners := gs.game.Board.Prisoners(gamestate.Black)
	whitePrisoners := gs.game.Board.Prisoners(gamestate.White)
	gs.mu.RUnlock()

	var blackTerr, whiteTerr int
	for _, v := range tmap {
		switch int(v) {
		case TerritoryBlack:
			blackTerr++
		case TerritoryWhite:
			whiteTerr++
		}
	}

	gs.board.TerritoryMap = func(x, y int) int {
		return int(tmap[gamestate.Point{X: x, Y: y}])
	}

	gs.scoreBlackLbl.SetText(
		fmt.Sprintf("terr %d + cap %d = %.1f", blackTerr, blackPrisoners, result.BlackScore),
	)
	gs.scoreWhiteLbl.SetText(
		fmt.Sprintf("terr %d + cap %d + komi %.1f = %.1f", whiteTerr, whitePrisoners, komi, result.WhiteScore),
	)

	if ended {
		if resigned != gamestate.Empty {
			loser, winner := "Black", "White"
			if resigned == gamestate.White {
				loser, winner = "White", "Black"
			}
			gs.scoreWinnerLbl.SetText(fmt.Sprintf("%s resigned — %s wins", loser, winner))
		} else {
			winner := "Black"
			if result.Winner == gamestate.White {
				winner = "White"
			}
			gs.scoreWinnerLbl.SetText(fmt.Sprintf("%s wins (+%.1f)", winner, result.Margin))
		}
	} else {
		gs.scoreWinnerLbl.SetText("")
	}
}
```

- [ ] **Step 2: Compile — should be clean now**

```powershell
go build ./internal/ui/...
```

Expected: **no errors**.

- [ ] **Step 3: Run all tests**

```powershell
go test ./internal/... -v
```

Expected: all existing tests pass.

---

## Task 7: Final WASM Build + Browser Verification

- [ ] **Step 1: Build WASM**

```powershell
$env:GOOS="js"; $env:GOARCH="wasm"
go build -o web/gonzago.wasm ./cmd/client
$env:GOOS=""; $env:GOARCH=""
```

Expected: no errors.

- [ ] **Step 2: Start server and open browser**

```powershell
go run ./cmd/server
```

Open http://localhost:8080 and hard-refresh (`Ctrl+Shift+R`).

- [ ] **Step 3: Verify login/register/menu screens**

- Background: dark violet `#1a1020`
- Input fields: dark with magenta border glow when focused
- Buttons: magenta primary, consistent across all screens

- [ ] **Step 4: Start a local game and verify game screen**

1. Log in → Menu → "Play Local" → start game
2. Verify: board fills most of the window, no sidebar
3. Verify: **opponent pill top-left** (dimmed), **my pill top-right** (dimmed) — both show name + captures
4. Verify: only the **White pill** shows komi
5. Play a move — verify: active player's pill **glows neon magenta**
6. Verify: last-move indicator is a **magenta dot with glow rings**
7. Both players pass twice → scoring phase
8. Verify: **score card** appears centered over the board with territory counts, total scores, ACCEPT/REJECT buttons
9. Mark a stone dead by clicking it — verify: stone shows **magenta X**
10. Both accept → game ends — verify: score card shows winner text, ACCEPT/REJECT hidden

- [ ] **Step 5: Verify responsive behavior**

Resize the window. The board should fill the available space and the HUD pills should stay at the top edges.

- [ ] **Step 6: Commit everything**

```powershell
git add internal/ui/game.go
git commit -m "feat(ui): game screen — floating player HUDs, score card overlay, neon theme"
```

---

## Task 8: Verify Desktop Client

- [ ] **Step 1: Run desktop client**

```powershell
$env:CGO_ENABLED=1
go run ./cmd/client
```

Expected: desktop window opens with the same dark violet + magenta aesthetic.

- [ ] **Step 2: Smoke test**

Log in, start a local game, play a few moves. Verify HUDs, glow, score card all work the same as in the browser.

- [ ] **Step 3: Final commit if any fixes needed**

```powershell
git add -A
git commit -m "fix(ui): desktop client theme tweaks"
```
