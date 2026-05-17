package ui

import (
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
	"github.com/gonzabobillo/gonzago/internal/wire"
)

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
	opponentPillBg   *canvas.Rectangle
	myPillBg         *canvas.Rectangle
	opponentStoneLbl *widget.Label
	myStoneLbl       *widget.Label
	opponentNameLbl  *widget.Label
	myNameLbl        *widget.Label
	opponentCapLbl   *widget.Label
	myCapLbl         *widget.Label
	opponentKomiLbl  *widget.Label
	myKomiLbl        *widget.Label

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

func newGameScreen(app *App, g *gamestate.Game, myColor gamestate.Color, peer *p2p.Peer, sig *signaling.Client, myID, myName, opponentName string) *GameScreen {
	gs := &GameScreen{
		app:          app,
		game:         g,
		myColor:      myColor,
		peer:         peer,
		sig:          sig,
		myID:         myID,
		myName:       myName,
		opponentName: opponentName,
	}
	gs.buildWidgets()
	return gs
}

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

// canvas builds and returns the complete fyne layout for this screen.
func (gs *GameScreen) canvas() fyne.CanvasObject {
	// Opponent pill — top-left
	opponentContent := container.NewHBox(
		gs.opponentStoneLbl,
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
		gs.myStoneLbl,
		gs.myNameLbl,
		widget.NewSeparator(),
		gs.myCapLbl,
		gs.myKomiLbl,
	)
	myPill := container.NewStack(
		gs.myPillBg,
		container.NewPadded(myContent),
	)

	// Top bar: opponent left, me right
	topBar := container.NewBorder(nil, nil, opponentPill, myPill)

	// Bottom bar: action buttons centered
	bottomBar := container.NewCenter(
		container.NewHBox(gs.passBtn, gs.resignBtn),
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

// start launches the P2P receive loop if in online mode.
func (gs *GameScreen) start() {
	if gs.peer != nil {
		go gs.p2pLoop()
	}
}

func (gs *GameScreen) p2pLoop() {
	for msg := range gs.peer.Recv() {
		gs.handleNetMsg(msg)
	}
}

// handleNetMsg applies a message received from the remote peer.
func (gs *GameScreen) handleNetMsg(msg p2p.GameMessage) {
	opponent := gamestate.White
	if gs.myColor == gamestate.White {
		opponent = gamestate.Black
	}

	gs.mu.Lock()
	switch msg.Type {
	case p2p.MsgMove:
		p := gamestate.Point{X: msg.X, Y: msg.Y}
		if gs.game.PlayMove(p, opponent) == nil {
			cp := p
			gs.lastMove = &cp
		}
	case p2p.MsgPass:
		gs.game.Pass(opponent)
		gs.lastMove = nil
	case p2p.MsgResign:
		gs.game.Resign(opponent)
	case p2p.MsgDeadMark:
		gs.game.ToggleDeadStone(gamestate.Point{X: msg.X, Y: msg.Y})
	case p2p.MsgScoreAccept:
		gs.game.AcceptScore(opponent)
	case p2p.MsgScoreReject:
		gs.game.RejectScore(opponent)
	}
	lm := gs.lastMove
	gs.mu.Unlock()

	gs.board.LastMove = lm
	fyne.Do(gs.refreshUI)
}

// handleBoardTap is called on the main goroutine via fyne's tap dispatch.
func (gs *GameScreen) handleBoardTap(x, y int) {
	p := gamestate.Point{X: x, Y: y}

	gs.mu.Lock()
	phase := gs.game.Phase
	toMove := gs.game.ToMove

	switch phase {
	case gamestate.PhaseScoring:
		if gs.game.ToggleDeadStone(p) == nil {
			gs.mu.Unlock()
			if gs.peer != nil {
				gs.peer.Send(p2p.GameMessage{Type: p2p.MsgDeadMark, X: x, Y: y})
			}
			gs.refreshUI()
			return
		}
		gs.mu.Unlock()

	case gamestate.PhasePlaying:
		playColor := toMove
		if gs.peer != nil && gs.myColor != toMove {
			gs.mu.Unlock()
			return // not my turn in online game
		}
		if gs.peer != nil {
			playColor = gs.myColor
		}
		if gs.game.PlayMove(p, playColor) == nil {
			cp := p
			gs.lastMove = &cp
			lm := gs.lastMove
			gs.mu.Unlock()
			gs.board.LastMove = lm
			if gs.peer != nil {
				gs.peer.Send(p2p.GameMessage{Type: p2p.MsgMove, X: x, Y: y})
			}
			gs.refreshUI()
			return
		}
		gs.mu.Unlock()

	default:
		gs.mu.Unlock()
	}
}

func (gs *GameScreen) doPass() {
	gs.mu.Lock()
	if gs.peer != nil && gs.myColor != gs.game.ToMove {
		gs.mu.Unlock()
		return
	}
	color := gs.game.ToMove
	if gs.peer != nil {
		color = gs.myColor
	}
	if gs.game.Pass(color) != nil {
		gs.mu.Unlock()
		return
	}
	gs.lastMove = nil
	gs.mu.Unlock()

	gs.board.LastMove = nil
	if gs.peer != nil {
		gs.peer.Send(p2p.GameMessage{Type: p2p.MsgPass})
	}
	gs.refreshUI()
}

func (gs *GameScreen) doResign() {
	gs.mu.Lock()
	color := gs.game.ToMove
	if gs.peer != nil {
		color = gs.myColor
	}
	gs.game.Resign(color)
	gs.mu.Unlock()

	if gs.peer != nil {
		gs.peer.Send(p2p.GameMessage{Type: p2p.MsgResign})
	}
	gs.refreshUI()
}

func (gs *GameScreen) doAcceptScore() {
	gs.mu.Lock()
	var color gamestate.Color
	if gs.peer != nil {
		color = gs.myColor
	} else {
		if !gs.game.BlackAccepted {
			color = gamestate.Black
		} else {
			color = gamestate.White
		}
	}
	gs.game.AcceptScore(color)
	gs.mu.Unlock()

	if gs.peer != nil {
		gs.peer.Send(p2p.GameMessage{Type: p2p.MsgScoreAccept})
	}
	gs.refreshUI()
}

func (gs *GameScreen) doRejectScore() {
	gs.mu.Lock()
	color := gamestate.Black
	if gs.peer != nil {
		color = gs.myColor
	}
	gs.game.RejectScore(color)
	gs.mu.Unlock()

	if gs.peer != nil {
		gs.peer.Send(p2p.GameMessage{Type: p2p.MsgScoreReject})
	}
	gs.refreshUI()
}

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

	// Determine which pill is "left" (opponent) and "right" (me).
	var leftName, rightName string
	var leftIsBlack bool
	var leftTurn bool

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

	// Stone symbols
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

				gs.sig.Send(wire.Message{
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
