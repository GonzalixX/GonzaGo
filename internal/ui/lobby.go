package ui

import (
	"encoding/json"
	"fmt"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/p2p"
	"github.com/gonzabobillo/gonzago/internal/signaling"
	"github.com/gonzabobillo/gonzago/internal/wire"
)

func parseKomi(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return 6.5
	}
	return v
}

// ShowMenu renders the main menu screen.
func (a *App) ShowMenu() {
	title := widget.NewLabelWithStyle("GonzaGo", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	subtitle := widget.NewLabelWithStyle("Go game for two players", fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	sizeSelect := widget.NewSelect([]string{"9×9", "13×13", "19×19"}, nil)
	sizeSelect.SetSelected("9×9")

	komiEntry := widget.NewEntry()
	komiEntry.SetText("6.5")
	komiEntry.SetPlaceHolder("komi (e.g. 6.5)")

	boardSize := func() int {
		switch sizeSelect.Selected {
		case "13×13":
			return 13
		case "19×19":
			return 19
		default:
			return 9
		}
	}

	localBtn := widget.NewButton("Play Local (2 players, same device)", func() {
		a.startLocalGame(boardSize(), parseKomi(komiEntry.Text))
	})
	localBtn.Importance = widget.HighImportance

	onlineBtn := widget.NewButton("Play Online", func() {
		size := boardSize()
		komi := parseKomi(komiEntry.Text)
		name := a.UserName
		go func() {
			wsURL := a.ServerURL
			if a.JWT != "" {
				wsURL += "?token=" + a.JWT
			}
			sc, err := signaling.Connect(wsURL)
			if err != nil {
				fyne.Do(func() {
					dialog.ShowError(err, a.win)
				})
				return
			}
			sc.Send(wire.Message{Type: "register", Name: name})
			// Wait for welcome
			for msg := range sc.Recv() {
				if msg.Type == "welcome" {
					myID := msg.PlayerID
					fyne.Do(func() {
						a.ShowLobby(sc, myID, name, size, komi, msg.Players)
					})
					return
				}
				if msg.Type == "error" {
					sc.Close()
					fyne.Do(func() {
						dialog.ShowError(fmt.Errorf("server error: %s", msg.ErrorText), a.win)
					})
					return
				}
			}
		}()
	})

	logoutBtn := widget.NewButton("Logout", func() {
		a.JWT = ""
		a.UserID = ""
		a.UserName = ""
		a.ShowLogin()
	})

	userLbl := widget.NewLabelWithStyle(fmt.Sprintf("Logged in as: %s", a.UserName), fyne.TextAlignCenter, fyne.TextStyle{Italic: true})
	serverLbl := widget.NewLabelWithStyle(fmt.Sprintf("Server: %s", a.ServerURL), fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	configRow := container.NewHBox(
		widget.NewLabel("Board:"), sizeSelect,
		widget.NewLabel("Komi:"), komiEntry,
	)

	content := container.NewCenter(container.NewVBox(
		title,
		subtitle,
		widget.NewSeparator(),
		configRow,
		localBtn,
		onlineBtn,
		widget.NewSeparator(),
		userLbl,
		serverLbl,
		logoutBtn,
	))

	a.setContent(content)
}

func (a *App) startLocalGame(boardSize int, komi float64) {
	cfg := gamestate.Config{BoardSize: boardSize, Komi: komi, Superko: false}
	g, err := gamestate.NewGame(cfg)
	if err != nil {
		return
	}
	screen := newGameScreen(a, g, gamestate.Empty, nil, nil, "", "", "")
	a.setContent(screen.canvas())
	screen.start()
}

// ShowLobby displays the player lobby and handles challenge/accept flow.
func (a *App) ShowLobby(sc *signaling.Client, myID, myName string, boardSize int, komi float64, initialPlayers []wire.PlayerInfo) {
	titleLbl := widget.NewLabelWithStyle("GonzaGo — Lobby", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	myLbl := widget.NewLabel(fmt.Sprintf("You: %s [waiting]", myName))

	playerList := container.NewVBox()

	backBtn := widget.NewButton("Menu", func() {
		sc.Close()
		a.ShowMenu()
	})

	renderPlayers := func(players []wire.PlayerInfo) {
		items := []fyne.CanvasObject{}
		for _, p := range players {
			if p.ID == myID {
				continue // don't show yourself
			}
			p := p // capture
			row := container.NewHBox(
				widget.NewLabel(p.Name),
				widget.NewLabel("["+p.Status+"]"),
			)
			if p.Status == "waiting" {
				btn := widget.NewButton("Challenge", func() {
					sc.Send(wire.Message{Type: "challenge", TargetID: p.ID})
				})
				row.Add(btn)
			}
			items = append(items, row)
		}
		playerList.Objects = items
		playerList.Refresh()
	}

	renderPlayers(initialPlayers)

	content := container.NewBorder(
		container.NewVBox(
			container.NewHBox(backBtn),
			titleLbl,
			myLbl,
			widget.NewSeparator(),
		),
		nil, nil, nil,
		container.NewVScroll(playerList),
	)

	a.setContent(content)

	go func() {
		for msg := range sc.Recv() {
			switch msg.Type {
			case "lobby_update":
				fyne.Do(func() { renderPlayers(msg.Players) })

			case "challenge_received":
				cID := msg.ChallengerID
				cName := msg.Name
				fyne.Do(func() {
					dialog.ShowConfirm(
						"Challenge received",
						cName+" challenges you. Accept?",
						func(accept bool) {
							sc.Send(wire.Message{
								Type:         "challenge_response",
								ChallengerID: cID,
								Accept:       accept,
							})
						},
						a.win,
					)
				})

			case "challenge_accepted":
				// handled via game_start

			case "game_start":
				role := msg.Role // "black" or "white"
				myColor := gamestate.Black
				if role == "white" {
					myColor = gamestate.White
				}
				opponentName := msg.Name
				go a.doWebRTCHandshake(sc, myColor, myID, myName, opponentName, boardSize, komi)
				return // exit lobby loop

			case "opponent_left":
				// refresh is handled by subsequent lobby_update

			case "error":
				errText := msg.ErrorText
				fyne.Do(func() {
					dialog.ShowError(fmt.Errorf("%s", errText), a.win)
				})
			}
		}
	}()
}

// doWebRTCHandshake orchestrates the WebRTC offer/answer/ICE exchange
// via the signaling channel and launches the game screen when the DataChannel opens.
func (a *App) doWebRTCHandshake(sc *signaling.Client, myColor gamestate.Color, myID, myName, opponentName string, boardSize int, komi float64) {
	peer, err := p2p.NewPeer(nil)
	if err != nil {
		fyne.Do(func() { a.ShowMenu() })
		return
	}

	sigDone := make(chan struct{})

	// Relay local ICE candidates to the peer via signaling.
	go func() {
		for {
			select {
			case cand, ok := <-peer.IceCand:
				if !ok {
					return
				}
				data, _ := json.Marshal(cand)
				sc.Send(wire.Message{Type: "ice_candidate", Payload: json.RawMessage(data)})
			case <-sc.Done():
				return
			case <-sigDone:
				return
			}
		}
	}()

	if myColor == gamestate.Black {
		sdp, err := peer.CreateOffer()
		if err != nil {
			return
		}
		sdpJSON, _ := json.Marshal(sdp)
		sc.Send(wire.Message{Type: "offer", Payload: json.RawMessage(sdpJSON)})

		// Listen for answer + ICE from White.
		go func() {
			for {
				select {
				case msg, ok := <-sc.Recv():
					if !ok {
						return
					}
					a.handleSignalingMsg(peer, msg)
				case <-sigDone:
					return
				}
			}
		}()
	} else {
		// White: wait for offer, then send answer.
		go func() {
			for {
				select {
				case msg, ok := <-sc.Recv():
					if !ok {
						return
					}
					if msg.Type == "offer" {
						var sdp string
						json.Unmarshal(msg.Payload, &sdp)
						answer, err := peer.HandleOffer(sdp)
						if err != nil {
							return
						}
						ansJSON, _ := json.Marshal(answer)
						sc.Send(wire.Message{Type: "answer", Payload: json.RawMessage(ansJSON)})
					} else {
						a.handleSignalingMsg(peer, msg)
					}
				case <-sigDone:
					return
				}
			}
		}()
	}

	// Wait for DataChannel to open, then launch the game.
	go func() {
		select {
		case <-peer.Ready():
			// DataChannel opened — proceed to game launch.
		case <-sc.Done():
			peer.Close()
			fyne.Do(func() {
				dialog.ShowError(fmt.Errorf("connection lost before game started"), a.win)
				a.ShowMenu()
			})
			return
		}
		close(sigDone) // stop all signaling read goroutines

		cfg := gamestate.Config{BoardSize: boardSize, Komi: komi, Superko: false}

		if myColor == gamestate.Black {
			// Black sends game config to White.
			if err := peer.Send(p2p.GameMessage{
				Type:      p2p.MsgGameConfig,
				BoardSize: boardSize,
				Komi:      komi,
			}); err != nil {
				fyne.Do(func() {
					dialog.ShowError(fmt.Errorf("failed to send game config: %v", err), a.win)
					a.ShowMenu()
				})
				return
			}
		} else {
			// White waits for game config from Black.
			msg, ok := <-peer.Recv()
			if !ok {
				// DataChannel closed before config arrived.
				fyne.Do(func() {
					dialog.ShowError(fmt.Errorf("connection lost before game config received"), a.win)
					a.ShowMenu()
				})
				return
			}
			if msg.Type == p2p.MsgGameConfig && msg.BoardSize > 0 {
				cfg.BoardSize = msg.BoardSize
				cfg.Komi = msg.Komi
			}
		}

		g, _ := gamestate.NewGame(cfg)
		fyne.Do(func() {
			screen := newGameScreen(a, g, myColor, peer, sc, myID, myName, opponentName)
			a.setContent(screen.canvas())
			screen.start()
		})
	}()
}

func (a *App) handleSignalingMsg(peer *p2p.Peer, msg wire.Message) {
	switch msg.Type {
	case "answer":
		var sdp string
		json.Unmarshal(msg.Payload, &sdp)
		peer.HandleAnswer(sdp)
	case "ice_candidate":
		var cand p2p.ICECandidateJSON
		json.Unmarshal(msg.Payload, &cand)
		peer.AddICECandidate(cand)
	}
}
