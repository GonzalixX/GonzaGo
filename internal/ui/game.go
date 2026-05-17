package ui

import (
	"fmt"
	"log"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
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
	sig          *signaling.Client // nil for local games
	myID         string
	myName       string
	opponentName string
	gameOverOnce sync.Once // ensures game_over is sent only once
	cachedScore  *scoring.ScoreResult // set once when PhaseEnded is first reached

	mu       sync.RWMutex
	lastMove *gamestate.Point

	board       *BoardWidget
	opponentLbl *widget.Label
	myLbl       *widget.Label
	captureLbl  *widget.Label
	komiLbl     *widget.Label
	phaseLbl    *widget.Label
	scoreLbl    *widget.Label
	passBtn     *widget.Button
	resignBtn   *widget.Button
	acceptBtn   *widget.Button
	rejectBtn   *widget.Button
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

	gs.opponentLbl = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	gs.myLbl = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	gs.captureLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	gs.komiLbl = widget.NewLabelWithStyle(fmt.Sprintf("Komi: %.1f", gs.game.Config.Komi), fyne.TextAlignCenter, fyne.TextStyle{})
	gs.phaseLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	gs.scoreLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	gs.passBtn = widget.NewButton("Pass", gs.doPass)
	gs.resignBtn = widget.NewButton("Resign", gs.doResign)
	gs.resignBtn.Importance = widget.DangerImportance

	gs.acceptBtn = widget.NewButton("✓ Accept Score", gs.doAcceptScore)
	gs.acceptBtn.Importance = widget.HighImportance
	gs.rejectBtn = widget.NewButton("✗ Reject / Continue", gs.doRejectScore)
}

// canvas builds and returns the complete fyne layout for this screen.
func (gs *GameScreen) canvas() fyne.CanvasObject {
	backBtn := widget.NewButton("Menu", func() {
		if gs.peer != nil {
			gs.peer.Close()
		}
		if gs.sig != nil {
			gs.sig.Close()
		}
		gs.app.ShowMenu()
	})

	sidebar := container.NewVBox(
		gs.captureLbl,
		widget.NewSeparator(),
		gs.komiLbl,
		widget.NewSeparator(),
		gs.passBtn,
		gs.resignBtn,
		gs.acceptBtn,
		gs.rejectBtn,
		gs.phaseLbl,
		gs.scoreLbl,
	)

	layout := container.NewBorder(
		container.NewVBox(container.NewHBox(backBtn), gs.opponentLbl),
		gs.myLbl,
		nil,
		container.NewPadded(container.NewVBox(sidebar)),
		container.NewPadded(gs.board),
	)

	gs.refreshUI()
	return layout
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

// sendMsg sends a P2P message and handles connection failure.
// Returns false if the send failed; the caller should stop processing.
func (gs *GameScreen) sendMsg(m p2p.GameMessage) bool {
	if err := gs.peer.Send(m); err != nil {
		fyne.Do(func() {
			dialog.ShowError(fmt.Errorf("connection lost: %v", err), gs.app.win)
			if gs.sig != nil {
				gs.sig.Close()
			}
			gs.app.ShowMenu()
		})
		return false
	}
	return true
}

// handleNetMsg applies a message received from the remote peer.
func (gs *GameScreen) handleNetMsg(msg p2p.GameMessage) {
	if !msg.Valid() {
		log.Printf("p2p: dropping invalid message type=%q", msg.Type)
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
				if !gs.sendMsg(p2p.GameMessage{Type: p2p.MsgDeadMark, X: x, Y: y}) {
					return
				}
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
				if !gs.sendMsg(p2p.GameMessage{Type: p2p.MsgMove, X: x, Y: y}) {
					return
				}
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
		gs.sendMsg(p2p.GameMessage{Type: p2p.MsgPass})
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
		gs.sendMsg(p2p.GameMessage{Type: p2p.MsgResign})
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
		gs.sendMsg(p2p.GameMessage{Type: p2p.MsgScoreAccept})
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
		gs.sendMsg(p2p.GameMessage{Type: p2p.MsgScoreReject})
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
	gs.mu.RUnlock()

	// Player name labels.
	if gs.peer != nil {
		// Online game: opponent above, me below.
		myColorStr := "Black"
		opponentColor := "White"
		if gs.myColor == gamestate.White {
			myColorStr = "White"
			opponentColor = "Black"
		}
		gs.opponentLbl.SetText(fmt.Sprintf("%s (%s)", gs.opponentName, opponentColor))
		myText := fmt.Sprintf("%s (%s)", gs.myName, myColorStr)
		if phase == gamestate.PhasePlaying && toMove == gs.myColor {
			myText += "   ● Your turn"
		}
		gs.myLbl.SetText(myText)
	} else {
		// Local game: Black above, White below, turn indicator on active player.
		blackText := "Black"
		whiteText := "White"
		if phase == gamestate.PhasePlaying {
			if toMove == gamestate.Black {
				blackText += "   ● Your turn"
			} else {
				whiteText += "   ● Your turn"
			}
		}
		gs.opponentLbl.SetText(blackText)
		gs.myLbl.SetText(whiteText)
	}

	gs.captureLbl.SetText(fmt.Sprintf("Captures\nBlack: %d   White: %d", blackCap, whiteCap))

	switch phase {
	case gamestate.PhasePlaying:
		gs.phaseLbl.SetText("")
		gs.scoreLbl.SetText("")
		gs.board.TerritoryMap = nil
		gs.passBtn.Show()
		gs.resignBtn.Show()
		gs.acceptBtn.Hide()
		gs.rejectBtn.Hide()

	case gamestate.PhaseScoring:
		accepted := ""
		if blackAccepted {
			accepted += "Black ✓\n"
		}
		if whiteAccepted {
			accepted += "White ✓"
		}
		if accepted == "" {
			gs.phaseLbl.SetText("Mark dead stones\nthen accept the score.")
		} else {
			gs.phaseLbl.SetText("Waiting for both:\n" + accepted)
		}

		gs.mu.RLock()
		result := scoring.CalculateJapanese(g.Board, g.DeadStones, komi)
		tmap := scoring.TerritoryMap(g.Board, g.DeadStones)
		gs.mu.RUnlock()

		gs.scoreLbl.SetText(fmt.Sprintf("Black: %.1f  White: %.1f", result.BlackScore, result.WhiteScore))
		gs.board.TerritoryMap = func(x, y int) int {
			return int(tmap[gamestate.Point{X: x, Y: y}])
		}

		gs.passBtn.Hide()
		gs.resignBtn.Hide()
		gs.acceptBtn.Show()
		gs.rejectBtn.Show()

		// In local mode, label the accept button to show whose turn it is to accept.
		if gs.peer == nil {
			if !blackAccepted {
				gs.acceptBtn.SetText("Accept Score (Black)")
			} else {
				gs.acceptBtn.SetText("Accept Score (White)")
			}
		} else {
			gs.acceptBtn.SetText("✓ Accept Score")
		}

	case gamestate.PhaseEnded:
		gs.mu.Lock()
		if gs.cachedScore == nil {
			r := scoring.CalculateJapanese(g.Board, g.DeadStones, komi)
			gs.cachedScore = &r
		}
		result := *gs.cachedScore
		gs.mu.Unlock()

		winner := "Black"
		if result.Winner == gamestate.White {
			winner = "White"
		}
		if resigned != gamestate.Empty {
			loser := "Black"
			if resigned == gamestate.White {
				loser = "White"
			}
			gs.phaseLbl.SetText(fmt.Sprintf("%s resigned.\n%s wins.", loser, winner))
		} else {
			gs.phaseLbl.SetText(fmt.Sprintf("Winner: %s (+%.1f)", winner, result.Margin))
		}
		gs.scoreLbl.SetText(fmt.Sprintf("Black: %.1f  White: %.1f", result.BlackScore, result.WhiteScore))

		gs.passBtn.Hide()
		gs.resignBtn.Hide()
		gs.acceptBtn.Hide()
		gs.rejectBtn.Hide()

		// For online games: send game_over once and return to lobby.
		if gs.peer != nil && gs.sig != nil {
			gs.gameOverOnce.Do(func() {
				gs.mu.Lock()
				result := *gs.cachedScore // already computed above
				resigned := gs.game.Resigned
				boardSize := gs.game.Config.BoardSize
				komi := gs.game.Config.Komi
				gs.mu.Unlock()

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
