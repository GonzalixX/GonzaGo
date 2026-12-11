package ui

import (
	"fmt"
	"image/color"
	"log"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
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
	myColor      gamestate.Color
	peer         *p2p.Peer
	sig          *signaling.Client
	myID         string
	myName       string
	opponentName string
	gameOverOnce sync.Once

	// Online only: sigLoop keeps reading the signaling connection during the
	// game (opponent_left, lobby updates) until sigStop.
	sigStop     chan struct{}
	sigStopOnce sync.Once
	lobbyTimer  *time.Timer // returns to the lobby after the game ends

	mu           sync.RWMutex
	lastMove     *gamestate.Point
	lastPhase    gamestate.Phase   // tracks phase transitions
	opponentLeft bool              // opponent disconnected mid-game
	lobbyPlayers []wire.PlayerInfo // latest lobby_update seen during the game

	// Dead-stone scorer named in each side's latest pass (see autoFinalize).
	passScorer map[gamestate.Color]string

	// Board
	board *BoardWidget

	// Player HUD pills
	opponentPillBg    *canvas.Rectangle
	myPillBg          *canvas.Rectangle
	opponentStoneRect *canvas.Rectangle // stone color indicator (canvas shape, not Unicode)
	myStoneRect       *canvas.Rectangle
	opponentNameLbl   *widget.Label
	myNameLbl         *widget.Label
	opponentCapLbl    *widget.Label
	myCapLbl          *widget.Label
	opponentKomiLbl   *widget.Label
	myKomiLbl         *widget.Label

	// Action buttons (pure ASCII — WASM default font lacks checkmarks/circles)
	passBtn   *widget.Button
	resignBtn *widget.Button
	menuBtn   *widget.Button // shown at PhaseEnded

	// Score display
	scoreLine      *widget.Label   // brief summary in bottom bar
	toggleScoreBtn *widget.Button  // show/hide score card overlay
	scoreVisible   bool            // whether score card is currently shown
	scoreCardCont  *fyne.Container // overlay on board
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
		sigStop:      make(chan struct{}),
		lastPhase:    gamestate.PhasePlaying,
		scoreVisible: false,
		passScorer:   make(map[gamestate.Color]string),
	}
	app.preloadNetModel()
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

	// Stone indicators — canvas.Rectangle shapes, never Unicode characters.
	// Black stone: dark fill + bright lavender stroke so it's clearly visible.
	gs.opponentStoneRect = canvas.NewRectangle(colBlackStone)
	gs.opponentStoneRect.CornerRadius = 9
	gs.opponentStoneRect.StrokeWidth = 2
	gs.opponentStoneRect.StrokeColor = color.RGBA{200, 185, 230, 220}

	gs.myStoneRect = canvas.NewRectangle(colWhiteStone)
	gs.myStoneRect.CornerRadius = 9
	gs.myStoneRect.StrokeWidth = 1
	gs.myStoneRect.StrokeColor = color.RGBA{160, 140, 190, 120}

	gs.opponentNameLbl = widget.NewLabel("")
	gs.myNameLbl = widget.NewLabel("")
	gs.opponentCapLbl = widget.NewLabel("")
	gs.myCapLbl = widget.NewLabel("")
	gs.opponentKomiLbl = widget.NewLabel("")
	gs.myKomiLbl = widget.NewLabel("")

	// Pill backgrounds
	gs.opponentPillBg = canvas.NewRectangle(colPillInactive)
	gs.opponentPillBg.CornerRadius = 20
	gs.opponentPillBg.StrokeWidth = 1
	gs.opponentPillBg.StrokeColor = colNeonDim

	gs.myPillBg = canvas.NewRectangle(colPillInactive)
	gs.myPillBg.CornerRadius = 20
	gs.myPillBg.StrokeWidth = 1
	gs.myPillBg.StrokeColor = colNeonDim

	// Action buttons — ASCII only
	gs.passBtn = widget.NewButton("PASS", gs.doPass)
	gs.passBtn.Importance = widget.HighImportance
	gs.resignBtn = widget.NewButton("RESIGN", gs.doResign)
	gs.resignBtn.Importance = widget.DangerImportance
	gs.menuBtn = widget.NewButton("MENU", gs.goToMenu)

	// Score helpers
	gs.scoreLine = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	gs.toggleScoreBtn = widget.NewButton("Show Score", gs.toggleScore)

	// Score card labels
	gs.scoreBlackLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	gs.scoreWhiteLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	gs.scoreWinnerLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	gs.phaseLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	gs.scoreCardCont = gs.buildScoreCard()
	gs.scoreCardCont.Hide()
}

// buildScoreCard builds the floating info overlay.
func (gs *GameScreen) buildScoreCard() *fyne.Container {
	bg := canvas.NewRectangle(color.RGBA{18, 11, 26, 240})
	bg.CornerRadius = 14
	bg.StrokeWidth = 1
	bg.StrokeColor = colNeonBright

	content := container.NewVBox(
		widget.NewLabelWithStyle("RESULT", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		widget.NewSeparator(),
		gs.scoreBlackLbl,
		gs.scoreWhiteLbl,
		widget.NewSeparator(),
		gs.scoreWinnerLbl,
		gs.phaseLbl,
	)

	return container.NewCenter(
		container.NewStack(bg, container.NewPadded(container.NewPadded(content))),
	)
}

func stoneBox(rect *canvas.Rectangle) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(18, 18)), rect)
}

func (gs *GameScreen) canvas() fyne.CanvasObject {
	opponentPill := container.NewStack(
		gs.opponentPillBg,
		container.NewPadded(container.NewHBox(
			stoneBox(gs.opponentStoneRect),
			gs.opponentNameLbl,
			widget.NewSeparator(),
			gs.opponentCapLbl,
			gs.opponentKomiLbl,
		)),
	)

	myPill := container.NewStack(
		gs.myPillBg,
		container.NewPadded(container.NewHBox(
			stoneBox(gs.myStoneRect),
			gs.myNameLbl,
			widget.NewSeparator(),
			gs.myCapLbl,
			gs.myKomiLbl,
		)),
	)

	topBar := container.NewBorder(nil, nil, opponentPill, myPill)

	// Bottom bar: all buttons + score summary. Show/hide per phase in refreshUI.
	bottomBar := container.NewCenter(container.NewHBox(
		gs.scoreLine,
		gs.toggleScoreBtn,
		gs.passBtn,
		gs.resignBtn,
		gs.menuBtn,
	))

	boardArea := container.NewStack(gs.board, gs.scoreCardCont)

	gs.refreshUI()
	return container.NewBorder(
		container.NewPadded(topBar),
		container.NewPadded(bottomBar),
		nil, nil,
		boardArea,
	)
}

func (gs *GameScreen) toggleScore() {
	gs.scoreVisible = !gs.scoreVisible
	if gs.scoreVisible {
		gs.scoreCardCont.Show()
		gs.toggleScoreBtn.SetText("Hide Score")
	} else {
		gs.scoreCardCont.Hide()
		gs.toggleScoreBtn.SetText("Show Score")
	}
}

func (gs *GameScreen) goToMenu() {
	if gs.lobbyTimer != nil {
		gs.lobbyTimer.Stop()
	}
	if gs.peer != nil {
		gs.peer.Close()
	}
	if gs.sig != nil {
		gs.stopSigLoop()
		gs.sig.Close()
	}
	gs.app.ShowMenu()
}

func (gs *GameScreen) start() {
	if gs.peer != nil {
		go gs.p2pLoop()
	}
	if gs.sig != nil {
		go gs.sigLoop()
	}
}

func (gs *GameScreen) p2pLoop() {
	for {
		select {
		case msg := <-gs.peer.Recv():
			gs.handleNetMsg(msg)
		case <-gs.peer.Done():
			// Apply anything still queued (e.g. a resign sent right before
			// closing) before treating the opponent as gone.
			for {
				select {
				case msg := <-gs.peer.Recv():
					gs.handleNetMsg(msg)
				default:
					gs.opponentGone()
					return
				}
			}
		}
	}
}

// sigLoop reads the signaling connection while the game runs, so the server's
// opponent_left notice ends the game and lobby updates do not pile up unread.
func (gs *GameScreen) sigLoop() {
	for {
		select {
		case msg, ok := <-gs.sig.Recv():
			if !ok {
				return
			}
			switch msg.Type {
			case "lobby_update":
				gs.mu.Lock()
				gs.lobbyPlayers = msg.Players
				gs.mu.Unlock()
			case "opponent_left":
				gs.opponentGone()
			}
		case <-gs.sigStop:
			return
		}
	}
}

func (gs *GameScreen) stopSigLoop() {
	gs.sigStopOnce.Do(func() { close(gs.sigStop) })
}

// opponentGone ends a running game when the opponent disconnects (P2P link
// lost or opponent_left from the server). No-op once the game has ended,
// which also covers our own peer.Close() after a normal finish.
func (gs *GameScreen) opponentGone() {
	opponent := gamestate.White
	if gs.myColor == gamestate.White {
		opponent = gamestate.Black
	}
	gs.mu.Lock()
	if gs.game.Phase == gamestate.PhaseEnded {
		gs.mu.Unlock()
		return
	}
	gs.opponentLeft = true
	gs.game.Resign(opponent)
	gs.mu.Unlock()
	fyne.Do(gs.refreshUI)
}

func (gs *GameScreen) handleNetMsg(msg p2p.GameMessage) {
	// Never trust the remote peer: malformed messages are dropped, and
	// PlayMove/Pass/Resign below re-check turn, phase and board bounds.
	if !msg.Valid() {
		return
	}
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
		if gs.game.Pass(opponent) == nil {
			gs.passScorer[opponent] = msg.Scorer
		}
		gs.lastMove = nil
		if gs.game.Phase == gamestate.PhaseScoring {
			gs.autoFinalize()
		}
	case p2p.MsgResign:
		gs.game.Resign(opponent)
	}
	lm := gs.lastMove
	gs.mu.Unlock()

	fyne.Do(func() {
		gs.board.LastMove = lm
		gs.refreshUI()
	})
}

func (gs *GameScreen) handleBoardTap(x, y int) {
	p := gamestate.Point{X: x, Y: y}
	gs.mu.Lock()
	phase := gs.game.Phase
	toMove := gs.game.ToMove

	switch phase {
	case gamestate.PhasePlaying:
		playColor := toMove
		if gs.peer != nil && gs.myColor != toMove {
			gs.mu.Unlock()
			return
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
	c := gs.game.ToMove
	if gs.peer != nil {
		c = gs.myColor
	}
	if gs.game.Pass(c) != nil {
		gs.mu.Unlock()
		return
	}
	_, scorer := loadedNetModel()
	gs.passScorer[c] = scorer
	if gs.game.Phase == gamestate.PhaseScoring {
		gs.autoFinalize()
	}
	gs.lastMove = nil
	gs.mu.Unlock()
	gs.board.LastMove = nil
	if gs.peer != nil {
		gs.peer.Send(p2p.GameMessage{Type: p2p.MsgPass, Scorer: scorer})
	}
	gs.refreshUI()
}

// autoFinalize estimates dead stones, populates DeadStones, and immediately
// ends the game. It uses the KataGo ownership network when both final passes
// named the same loaded network (each client only names a network it has
// loaded), and the Benson + enclosure heuristic otherwise, so both P2P
// clients always use the same method and compute the same result.
// Must be called with gs.mu held (write lock).
func (gs *GameScreen) autoFinalize() {
	g := gs.game
	m, scorer := loadedNetModel()
	useNet := m != nil && gs.passScorer[gamestate.Black] == scorer && gs.passScorer[gamestate.White] == scorer
	if gs.peer == nil {
		useNet = m != nil // local game: no one to agree with
	}
	start, method := time.Now(), "network"
	if useNet {
		g.DeadStones = scoring.NetDeadStones(m, g.Board, g.ToMove, g.Config.Komi)
	} else {
		g.DeadStones = scoring.DeadStones(g.Board)
		method = "heuristic"
	}
	log.Printf("dead stones: %s, %d dead, %v", method, len(g.DeadStones), time.Since(start).Round(time.Millisecond))
	g.AcceptScore(gamestate.Black) //nolint:errcheck
	g.AcceptScore(gamestate.White) //nolint:errcheck
}

func (gs *GameScreen) doResign() {
	gs.mu.Lock()
	c := gs.game.ToMove
	if gs.peer != nil {
		c = gs.myColor
	}
	gs.game.Resign(c)
	gs.mu.Unlock()
	if gs.peer != nil {
		gs.peer.Send(p2p.GameMessage{Type: p2p.MsgResign})
	}
	gs.refreshUI()
}

// refreshUI syncs all widgets to the current game state.
// Must run on the main goroutine (or via fyne.Do).
func (gs *GameScreen) refreshUI() {
	gs.mu.RLock()
	g := gs.game
	phase := g.Phase
	toMove := g.ToMove
	blackCap := g.Board.Prisoners(gamestate.Black)
	whiteCap := g.Board.Prisoners(gamestate.White)
	resigned := g.Resigned
	komi := g.Config.Komi
	boardSize := g.Config.BoardSize
	gs.mu.RUnlock()

	// Auto-show score card when game ends.
	if phase != gs.lastPhase {
		if phase == gamestate.PhaseEnded {
			gs.scoreVisible = true
			gs.scoreCardCont.Show()
			gs.toggleScoreBtn.SetText("Hide Score")
		}
		gs.lastPhase = phase
	}

	// Pills: left = opponent (or Black in local), right = me (or White)
	var leftName, rightName string
	var leftIsBlack, leftTurn bool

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
		leftName = "Black"
		rightName = "White"
		leftIsBlack = true
		leftTurn = (toMove == gamestate.Black)
	}

	// Stone indicator colors — black needs a bright stroke to be visible on dark bg
	if leftIsBlack {
		gs.opponentStoneRect.FillColor = colBlackStone
		gs.opponentStoneRect.StrokeColor = color.RGBA{200, 185, 230, 220} // bright lavender ring
		gs.opponentStoneRect.StrokeWidth = 2
		gs.myStoneRect.FillColor = colWhiteStone
		gs.myStoneRect.StrokeColor = color.RGBA{160, 140, 190, 100}
		gs.myStoneRect.StrokeWidth = 1
	} else {
		gs.opponentStoneRect.FillColor = colWhiteStone
		gs.opponentStoneRect.StrokeColor = color.RGBA{160, 140, 190, 100}
		gs.opponentStoneRect.StrokeWidth = 1
		gs.myStoneRect.FillColor = colBlackStone
		gs.myStoneRect.StrokeColor = color.RGBA{200, 185, 230, 220}
		gs.myStoneRect.StrokeWidth = 2
	}
	gs.opponentStoneRect.Refresh()
	gs.myStoneRect.Refresh()

	// Captures and komi labels
	var leftCap, rightCap int
	if leftIsBlack {
		leftCap = blackCap
		rightCap = whiteCap
	} else {
		leftCap = whiteCap
		rightCap = blackCap
	}
	leftKomi, rightKomi := "", ""
	if leftIsBlack {
		rightKomi = fmt.Sprintf("Komi %.1f", komi)
	} else {
		leftKomi = fmt.Sprintf("Komi %.1f", komi)
	}
	gs.opponentNameLbl.SetText(leftName)
	gs.myNameLbl.SetText(rightName)
	gs.opponentCapLbl.SetText(fmt.Sprintf("Captures %d", leftCap))
	gs.myCapLbl.SetText(fmt.Sprintf("Captures %d", rightCap))
	gs.opponentKomiLbl.SetText(leftKomi)
	gs.myKomiLbl.SetText(rightKomi)

	// Pill glow — active player glows strongly during PhasePlaying
	if phase == gamestate.PhasePlaying {
		setPillActive(gs.opponentPillBg, leftTurn)
		setPillActive(gs.myPillBg, !leftTurn)
	} else {
		setPillActive(gs.opponentPillBg, false)
		setPillActive(gs.myPillBg, false)
	}
	gs.opponentPillBg.Refresh()
	gs.myPillBg.Refresh()

	// Phase-specific widget visibility
	switch phase {
	case gamestate.PhasePlaying:
		gs.scoreLine.Hide()
		gs.toggleScoreBtn.Hide()
		gs.passBtn.Show()
		gs.resignBtn.Show()
		gs.menuBtn.Hide()
		gs.board.TerritoryMap = nil

	case gamestate.PhaseEnded:
		gs.passBtn.Hide()
		gs.resignBtn.Hide()
		gs.menuBtn.Show()
		gs.toggleScoreBtn.Show()
		gs.scoreLine.Hide()
		gs.phaseLbl.SetText("")
		gs.updateScoreCard(komi, resigned, true, leftName, rightName, leftIsBlack)

		// Online: send game_over once, return to lobby after 4s.
		if gs.peer != nil && gs.sig != nil {
			gs.gameOverOnce.Do(func() {
				gs.mu.RLock()
				result := scoring.CalculateJapanese(gs.game.Board, gs.game.DeadStones, gs.game.Config.Komi)
				resigned := gs.game.Resigned
				opponentLeft := gs.opponentLeft
				gs.mu.RUnlock()

				// An empty winner frees both players on the server without
				// saving a result: abandoned games are not recorded.
				winnerColor := "draw"
				if opponentLeft {
					winnerColor = ""
				} else if resigned != gamestate.Empty {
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

				gs.lobbyTimer = time.AfterFunc(4*time.Second, func() {
					fyne.Do(func() {
						gs.stopSigLoop()
						gs.peer.Close()
						gs.mu.RLock()
						players := gs.lobbyPlayers
						gs.mu.RUnlock()
						gs.app.ShowLobby(gs.sig, gs.myID, gs.myName, players)
					})
				})
			})
		}
	}

	gs.board.Refresh()
}

// setPillActive updates pill background for active/inactive state.
// Active pill gets a thick bright neon border + tinted fill.
func setPillActive(bg *canvas.Rectangle, active bool) {
	if active {
		bg.FillColor = colPillActive
		bg.StrokeColor = colNeonBright
		bg.StrokeWidth = 2.5
	} else {
		bg.FillColor = colPillInactive
		bg.StrokeColor = colNeonDim
		bg.StrokeWidth = 1
	}
}

func (gs *GameScreen) updateScoreCard(komi float64, resigned gamestate.Color, ended bool, leftName, rightName string, leftIsBlack bool) {
	gs.mu.RLock()
	result := scoring.CalculateJapanese(gs.game.Board, gs.game.DeadStones, komi)
	tmap := scoring.TerritoryMap(gs.game.Board, gs.game.DeadStones)
	opponentLeft := gs.opponentLeft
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

	// Full words, no abbreviations
	gs.scoreBlackLbl.SetText(
		fmt.Sprintf("Black: %.1f  (Territory %d + Captures %d)", result.BlackScore, blackTerr, result.BlackCaptures),
	)
	gs.scoreWhiteLbl.SetText(
		fmt.Sprintf("White: %.1f  (Territory %d + Captures %d + Komi %.1f)", result.WhiteScore, whiteTerr, result.WhiteCaptures, komi),
	)
	gs.scoreLine.SetText(fmt.Sprintf("Black %.1f   White %.1f", result.BlackScore, result.WhiteScore))

	if ended {
		if resigned != gamestate.Empty {
			loserColor := gamestate.Black
			if resigned == gamestate.White {
				loserColor = gamestate.White
			}
			var loserName, winnerName string
			if loserColor == gamestate.Black {
				if leftIsBlack {
					loserName = leftName
					winnerName = rightName
				} else {
					loserName = rightName
					winnerName = leftName
				}
			} else {
				if leftIsBlack {
					loserName = rightName
					winnerName = leftName
				} else {
					loserName = leftName
					winnerName = rightName
				}
			}
			verb := "resigned"
			if opponentLeft {
				verb = "left the game"
			}
			gs.scoreWinnerLbl.SetText(fmt.Sprintf("%s %s — %s wins", loserName, verb, winnerName))
		} else {
			var winnerName string
			if result.Winner == gamestate.Black {
				if leftIsBlack {
					winnerName = leftName
				} else {
					winnerName = rightName
				}
			} else {
				if leftIsBlack {
					winnerName = rightName
				} else {
					winnerName = leftName
				}
			}
			gs.scoreWinnerLbl.SetText(fmt.Sprintf("%s wins (+%.1f)", winnerName, result.Margin))
		}
	} else {
		gs.scoreWinnerLbl.SetText("")
	}
}
