package ui

import (
	"encoding/json"
	"fmt"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/p2p"
	"github.com/gonzabobillo/gonzago/internal/signaling"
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
	subtitle := widget.NewLabelWithStyle("Juego de Go para dos jugadores", fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	sizeSelect := widget.NewSelect([]string{"9×9", "13×13", "19×19"}, nil)
	sizeSelect.SetSelected("9×9")

	komiEntry := widget.NewEntry()
	komiEntry.SetText("6.5")
	komiEntry.SetPlaceHolder("komi (ej. 6.5)")

	localBtn := widget.NewButton("Jugar Local  (2 jugadores, mismo equipo)", func() {
		size := 9
		switch sizeSelect.Selected {
		case "13×13":
			size = 13
		case "19×19":
			size = 19
		}
		a.startLocalGame(size, parseKomi(komiEntry.Text))
	})
	localBtn.Importance = widget.HighImportance

	createBtn := widget.NewButton("Crear Partida Online", func() {
		size := 9
		switch sizeSelect.Selected {
		case "13×13":
			size = 13
		case "19×19":
			size = 19
		}
		a.ShowCreateOnline(size, parseKomi(komiEntry.Text))
	})

	joinBtn := widget.NewButton("Unirse a Partida Online", func() {
		a.ShowJoinOnline()
	})

	serverLbl := widget.NewLabelWithStyle(fmt.Sprintf("Servidor: %s", a.ServerURL), fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	configRow := container.NewHBox(
		widget.NewLabel("Tablero:"), sizeSelect,
		widget.NewLabel("Komi:"), komiEntry,
	)

	content := container.NewCenter(container.NewVBox(
		title,
		subtitle,
		widget.NewSeparator(),
		configRow,
		localBtn,
		createBtn,
		joinBtn,
		widget.NewSeparator(),
		serverLbl,
	))

	a.setContent(content)
}

func (a *App) startLocalGame(boardSize int, komi float64) {
	cfg := gamestate.Config{BoardSize: boardSize, Komi: komi, Superko: false}
	g, err := gamestate.NewGame(cfg)
	if err != nil {
		return
	}
	screen := newGameScreen(a, g, gamestate.Empty, nil, nil)
	a.setContent(screen.canvas())
	screen.start()
}

// ShowCreateOnline shows the "Create game" screen: connects to signaling, gets room code.
func (a *App) ShowCreateOnline(boardSize int, komi float64) {
	status := widget.NewLabelWithStyle("Conectando...", fyne.TextAlignCenter, fyne.TextStyle{})
	backBtn := widget.NewButton("← Volver", func() { a.ShowMenu() })

	content := container.NewBorder(
		container.NewHBox(backBtn), nil, nil, nil,
		container.NewCenter(container.NewVBox(
			widget.NewLabelWithStyle("Crear Partida Online", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
			widget.NewSeparator(),
			status,
		)),
	)
	a.setContent(content)

	go func() {
		sc, err := signaling.Connect(a.ServerURL)
		if err != nil {
			fyne.Do(func() {
				status.SetText("Error al conectar:\n" + err.Error())
			})
			return
		}
		sc.Send(signaling.Message{Type: "create"})

		for msg := range sc.Recv() {
			switch msg.Type {
			case "created":
				code := msg.RoomCode
				fyne.Do(func() {
					status.SetText("Código de sala:\n\n" + code + "\n\nEsperando al oponente...")
				})
			case "joined":
				fyne.Do(func() {
					status.SetText("Oponente conectado. Iniciando WebRTC...")
				})
				a.doWebRTCHandshake(sc, gamestate.Black, boardSize, komi)
				return
			case "peer_left":
				fyne.Do(func() {
					status.SetText("El oponente se desconectó.")
				})
				return
			}
		}
	}()
}

// ShowJoinOnline shows the "Join game" screen with a room-code entry.
func (a *App) ShowJoinOnline() {
	entry := widget.NewEntry()
	entry.SetPlaceHolder("alfa-bravo-cobra-delta")

	status := widget.NewLabel("")
	backBtn := widget.NewButton("← Volver", func() { a.ShowMenu() })

	joinBtn := widget.NewButton("Unirse", nil)
	joinBtn.Importance = widget.HighImportance
	joinBtn.OnTapped = func() {
		code := entry.Text
		if code == "" {
			status.SetText("Introduce un código de sala.")
			return
		}
		status.SetText("Conectando...")
		joinBtn.Disable()

		go func() {
			sc, err := signaling.Connect(a.ServerURL)
			if err != nil {
				fyne.Do(func() {
					status.SetText("Error: " + err.Error())
					joinBtn.Enable()
				})
				return
			}
			sc.Send(signaling.Message{Type: "join", RoomCode: code})

			for msg := range sc.Recv() {
				switch msg.Type {
				case "joined":
					fyne.Do(func() { status.SetText("Conectado. Esperando oferta WebRTC...") })
					a.doWebRTCHandshake(sc, gamestate.White, 9, 6.5)
					return
				case "not_found":
					fyne.Do(func() {
						status.SetText("Sala no encontrada o llena.")
						joinBtn.Enable()
					})
					sc.Close()
					return
				}
			}
		}()
	}

	form := container.NewVBox(
		widget.NewLabelWithStyle("Código de sala:", fyne.TextAlignLeading, fyne.TextStyle{}),
		entry,
		joinBtn,
		status,
	)

	content := container.NewBorder(
		container.NewHBox(backBtn), nil, nil, nil,
		container.NewCenter(form),
	)
	a.setContent(content)
}

// doWebRTCHandshake orchestrates the WebRTC offer/answer/ICE exchange
// via the signaling channel and launches the game screen when the DataChannel opens.
func (a *App) doWebRTCHandshake(sc *signaling.Client, myColor gamestate.Color, boardSize int, komi float64) {
	peer, err := p2p.NewPeer(nil)
	if err != nil {
		fyne.Do(func() { a.ShowMenu() })
		return
	}

	// Relay local ICE candidates to the peer via signaling.
	go func() {
		for {
			select {
			case cand, ok := <-peer.IceCand:
				if !ok {
					return
				}
				data, _ := json.Marshal(cand)
				sc.Send(signaling.Message{Type: "ice_candidate", Payload: json.RawMessage(data)})
			case <-sc.Done():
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
		sc.Send(signaling.Message{Type: "offer", Payload: json.RawMessage(sdpJSON)})

		// Listen for answer + ICE from White.
		go func() {
			for msg := range sc.Recv() {
				a.handleSignalingMsg(peer, msg)
			}
		}()
	} else {
		// White: wait for offer, then send answer.
		go func() {
			for msg := range sc.Recv() {
				if msg.Type == "offer" {
					var sdp string
					json.Unmarshal(msg.Payload, &sdp)
					answer, err := peer.HandleOffer(sdp)
					if err != nil {
						return
					}
					ansJSON, _ := json.Marshal(answer)
					sc.Send(signaling.Message{Type: "answer", Payload: json.RawMessage(ansJSON)})
				} else {
					a.handleSignalingMsg(peer, msg)
				}
			}
		}()
	}

	// Wait for DataChannel to open, then launch the game.
	go func() {
		<-peer.Ready()
		sc.Close()

		cfg := gamestate.Config{BoardSize: boardSize, Komi: komi, Superko: false}

		if myColor == gamestate.Black {
			// Black sends game config to White.
			peer.Send(p2p.GameMessage{
				Type:      p2p.MsgGameConfig,
				BoardSize: boardSize,
				Komi:      komi,
			})
		} else {
			// White waits for game config from Black.
			msg := <-peer.Recv()
			if msg.Type == p2p.MsgGameConfig && msg.BoardSize > 0 {
				cfg.BoardSize = msg.BoardSize
				cfg.Komi = msg.Komi
			}
		}

		g, _ := gamestate.NewGame(cfg)
		fyne.Do(func() {
			screen := newGameScreen(a, g, myColor, peer, nil)
			a.setContent(screen.canvas())
			screen.start()
		})
	}()
}

func (a *App) handleSignalingMsg(peer *p2p.Peer, msg signaling.Message) {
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
