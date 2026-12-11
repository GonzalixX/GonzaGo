package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/p2p"
	"github.com/gonzabobillo/gonzago/internal/signaling"
	"github.com/gonzabobillo/gonzago/internal/wire"
)

// handshakeTimeout bounds the WebRTC connection attempt. Without a TURN
// server some NAT combinations (e.g. mobile CGNAT) never connect.
const handshakeTimeout = 30 * time.Second

func parseKomi(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return 6.5
	}
	return v
}

func showGameConfigDialog(win fyne.Window, onConfirm func(boardSize int, komi float64)) {
	sizeSelect := widget.NewSelect([]string{"9×9", "13×13", "19×19"}, nil)
	sizeSelect.SetSelected("19×19")
	komiEntry := widget.NewEntry()
	komiEntry.SetText("6.5")
	items := []*widget.FormItem{
		widget.NewFormItem("Board size", sizeSelect),
		widget.NewFormItem("Komi", komiEntry),
	}
	dialog.ShowForm("Game settings", "Start", "Cancel", items, func(ok bool) {
		if !ok {
			return
		}
		size := 19
		switch sizeSelect.Selected {
		case "9×9":
			size = 9
		case "13×13":
			size = 13
		}
		onConfirm(size, parseKomi(komiEntry.Text))
	}, win)
}

// ShowMenu renders the main menu screen.
func (a *App) ShowMenu() {
	localBtn := widget.NewButton("Play Local  —  2 players, same device", func() {
		showGameConfigDialog(a.win, func(boardSize int, komi float64) {
			a.startLocalGame(boardSize, komi)
		})
	})
	localBtn.Importance = widget.HighImportance

	onlineBtn := widget.NewButton("Play Online", func() {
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
			for msg := range sc.Recv() {
				if msg.Type == "welcome" {
					myID := msg.PlayerID
					fyne.Do(func() {
						a.ShowLobby(sc, myID, name, msg.Players)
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

	userLbl := widget.NewLabelWithStyle(
		fmt.Sprintf("Logged in as  %s", a.UserName),
		fyne.TextAlignCenter, fyne.TextStyle{Italic: true},
	)
	serverLbl := widget.NewLabelWithStyle(
		fmt.Sprintf("Server: %s", a.ServerURL),
		fyne.TextAlignCenter, fyne.TextStyle{Italic: true},
	)

	menuBox := container.NewVBox(
		widthEnforcer(420),
		localBtn,
		vSpacer(16),
		onlineBtn,
	)

	footer := container.NewVBox(
		widget.NewSeparator(),
		vSpacer(12),
		container.NewCenter(userLbl),
		container.NewCenter(serverLbl),
		vSpacer(8),
		container.NewCenter(logoutBtn),
		vSpacer(16),
	)

	content := container.NewBorder(
		nil, footer, nil, nil,
		container.NewVBox(
			layout.NewSpacer(),
			container.NewCenter(bigTitle("GonzaGo")),
			vSpacer(10),
			container.NewCenter(screenSubtitle("Play Go against a friend — local or online")),
			vSpacer(60),
			container.NewCenter(menuBox),
			layout.NewSpacer(),
		),
	)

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
func (a *App) ShowLobby(sc *signaling.Client, myID, myName string, initialPlayers []wire.PlayerInfo) {
	titleLbl := widget.NewLabelWithStyle("GonzaGo — Lobby", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	myLbl := widget.NewLabel(fmt.Sprintf("You: %s [waiting]", myName))

	playerList := container.NewVBox()

	var leaving atomic.Bool // set when the user goes back on purpose
	backBtn := widget.NewButton("Menu", func() {
		leaving.Store(true)
		sc.Close()
		a.ShowMenu()
	})

	// Pending game config set by the challenge modal, read on game_start.
	var cfgMu sync.Mutex
	pendingSize := 19
	pendingKomi := 6.5

	renderPlayers := func(players []wire.PlayerInfo) {
		items := []fyne.CanvasObject{}
		for _, p := range players {
			if p.ID == myID {
				continue
			}
			p := p
			row := container.NewHBox(
				widget.NewLabel(p.Name),
				widget.NewLabel("["+p.Status+"]"),
			)
			if p.Status == "waiting" {
				btn := widget.NewButton("Challenge", func() {
					showGameConfigDialog(a.win, func(size int, komi float64) {
						cfgMu.Lock()
						pendingSize = size
						pendingKomi = komi
						cfgMu.Unlock()
						sc.Send(wire.Message{Type: "challenge", TargetID: p.ID, BoardSize: size, Komi: komi})
					})
				})
				row.Add(btn)
			}
			items = append(items, row)
		}
		playerList.Objects = items
		playerList.Refresh()
	}

	renderPlayers(initialPlayers)

	// Rankings section — two columns, loaded once asynchronously.
	rankingsLeft := widget.NewLabel("Loading rankings…")
	rankingsRight := widget.NewLabel("")
	rankingsRow := container.NewGridWithColumns(2,
		container.NewVBox(rankingsLeft),
		container.NewVBox(rankingsRight),
	)

	content := container.NewBorder(
		container.NewVBox(
			container.NewHBox(backBtn),
			titleLbl,
			myLbl,
			widget.NewSeparator(),
		),
		nil, nil, nil,
		container.NewVBox(
			container.NewVScroll(playerList),
			widget.NewSeparator(),
			rankingsRow,
		),
	)

	a.setContent(content)

	go func() {
		r, err := fetchRankings(a.ServerURL, a.UserID)
		fyne.Do(func() {
			if err != nil {
				rankingsLeft.SetText("Rankings unavailable")
				return
			}
			rankingsLeft.SetText(renderTopWinners(r.TopWinners))
			if a.UserID == "" {
				rankingsRight.SetText("Log in to see your history")
			} else {
				rankingsRight.SetText(renderMyOpponents(r.MyOpponents))
			}
		})
	}()

	go func() {
		for msg := range sc.Recv() {
			switch msg.Type {
			case "lobby_update":
				fyne.Do(func() { renderPlayers(msg.Players) })

			case "challenge_received":
				cID := msg.ChallengerID
				text := msg.Name + " challenges you"
				if msg.BoardSize > 0 {
					text += fmt.Sprintf(" (%d×%d, komi %.1f)", msg.BoardSize, msg.BoardSize, msg.Komi)
				}
				fyne.Do(func() {
					// Explicit labels: ShowConfirm's Yes/No follow the browser language.
					dialog.ShowCustomConfirm(
						"Challenge received",
						"Accept", "Decline",
						widget.NewLabel(text+". Accept?"),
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

			case "challenge_rejected":
				name := msg.Name
				fyne.Do(func() {
					dialog.ShowInformation("Challenge declined", name+" declined your challenge.", a.win)
				})

			case "game_start":
				role := msg.Role
				myColor := gamestate.Black
				if role == "white" {
					myColor = gamestate.White
				}
				cfgMu.Lock()
				size := pendingSize
				komi := pendingKomi
				cfgMu.Unlock()
				opponentName := msg.Name
				go a.doWebRTCHandshake(sc, myColor, myID, myName, opponentName, size, komi)
				return

			case "opponent_left":
				// refresh handled by subsequent lobby_update

			case "error":
				errText := msg.ErrorText
				fyne.Do(func() {
					dialog.ShowError(fmt.Errorf("%s", errText), a.win)
				})
			}
		}
		// Recv is closed: the connection is gone (server restart, network).
		if !leaving.Load() {
			fyne.Do(func() {
				dialog.ShowError(fmt.Errorf("connection to the server was lost"), a.win)
				a.ShowMenu()
			})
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

	go func() {
		select {
		case <-peer.Ready():
		case <-sc.Done():
			peer.Close()
			fyne.Do(func() {
				dialog.ShowError(fmt.Errorf("connection lost before game started"), a.win)
				a.ShowMenu()
			})
			return
		case <-peer.Done():
			close(sigDone)
			a.abortHandshake(sc, peer, myID, myName, errNoP2P)
			return
		case <-time.After(handshakeTimeout):
			close(sigDone)
			a.abortHandshake(sc, peer, myID, myName, errNoP2P)
			return
		}
		close(sigDone)

		cfg := gamestate.Config{BoardSize: boardSize, Komi: komi, Superko: false}

		if myColor == gamestate.Black {
			if err := peer.Send(p2p.GameMessage{
				Type:      p2p.MsgGameConfig,
				BoardSize: boardSize,
				Komi:      komi,
			}); err != nil {
				a.abortHandshake(sc, peer, myID, myName, fmt.Errorf("failed to send game config: %v", err))
				return
			}
		} else {
			var msg p2p.GameMessage
			select {
			case msg = <-peer.Recv():
			case <-peer.Done():
				a.abortHandshake(sc, peer, myID, myName, errNoP2P)
				return
			case <-time.After(handshakeTimeout):
				a.abortHandshake(sc, peer, myID, myName, errNoP2P)
				return
			}
			if msg.Type != p2p.MsgGameConfig || !msg.Valid() || msg.Komi < 0 || msg.Komi > 100 {
				a.abortHandshake(sc, peer, myID, myName, fmt.Errorf("invalid game config received from opponent"))
				return
			}
			cfg.BoardSize = msg.BoardSize
			cfg.Komi = msg.Komi
		}

		g, _ := gamestate.NewGame(cfg)
		fyne.Do(func() {
			screen := newGameScreen(a, g, myColor, peer, sc, myID, myName, opponentName)
			a.setContent(screen.canvas())
			screen.start()
		})
	}()
}

var errNoP2P = fmt.Errorf("could not establish a P2P connection with your opponent")

// abortHandshake gives up on a game that could not start (P2P link failed or
// never opened, bad config), frees both players on the server (game_over
// without a winner is not recorded) and returns to the lobby on the same
// signaling connection. The handshake's signaling readers must be stopped.
func (a *App) abortHandshake(sc *signaling.Client, peer *p2p.Peer, myID, myName string, err error) {
	peer.Close()
	sc.Send(wire.Message{Type: "game_over"})
	fyne.Do(func() {
		dialog.ShowError(err, a.win)
		a.ShowLobby(sc, myID, myName, nil)
	})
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

// Rankings types and helpers.

type topWinner struct {
	Name string `json:"name"`
	Wins int    `json:"wins"`
}

type opponentRecord struct {
	Name       string `json:"name"`
	TotalGames int    `json:"total_games"`
	MyWins     int    `json:"my_wins"`
	MyLosses   int    `json:"my_losses"`
}

type rankingsResponse struct {
	TopWinners  []topWinner      `json:"top_winners"`
	MyOpponents []opponentRecord `json:"my_opponents"`
}

func httpBaseURL(wsURL string) string {
	s := strings.TrimSuffix(wsURL, "/ws")
	if strings.HasPrefix(s, "wss://") {
		return "https://" + s[6:]
	}
	if strings.HasPrefix(s, "ws://") {
		return "http://" + s[5:]
	}
	return s
}

func fetchRankings(wsURL, userID string) (*rankingsResponse, error) {
	url := httpBaseURL(wsURL) + "/api/stats/rankings"
	if userID != "" {
		url += "?userID=" + userID
	}
	resp, err := http.Get(url) //nolint:noctx
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r rankingsResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

func renderTopWinners(winners []topWinner) string {
	if len(winners) == 0 {
		return "Top Winners\n—\nNo data yet"
	}
	s := "Top Winners\n"
	for i, w := range winners {
		s += fmt.Sprintf("%d. %s — %d wins\n", i+1, w.Name, w.Wins)
	}
	return strings.TrimRight(s, "\n")
}

func renderMyOpponents(opps []opponentRecord) string {
	if len(opps) == 0 {
		return "My Opponents\n—\nNo games yet"
	}
	s := "My Opponents\n"
	for _, o := range opps {
		s += fmt.Sprintf("%s — %d games (%dW / %dL)\n", o.Name, o.TotalGames, o.MyWins, o.MyLosses)
	}
	return strings.TrimRight(s, "\n")
}
