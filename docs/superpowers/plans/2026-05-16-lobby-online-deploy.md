# Lobby Online & Despliegue fly.io — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the room-code signaling system with a real-time player lobby, and deploy the signaling server to fly.io.

**Architecture:** The Hub is rewritten to manage a player store (waiting/playing states) and a challenge map instead of rooms. The signaling client Message struct mirrors the new protocol. The UI gains a ShowLobby screen; game.go sends `game_over` on PhaseEnded and returns to lobby.

**Tech Stack:** Go 1.24, gorilla/websocket, pion/webrtc/v4, fyne v2.7.4, fly.io (Docker, alpine:3.20)

---

## File map

| File | Action |
|------|--------|
| `internal/server/player.go` | **Create** — Player types + playerStore |
| `internal/server/hub.go` | **Rewrite** — new SignalMessage, Hub, handlers |
| `internal/server/room.go` | **Delete** |
| `internal/server/hub_test.go` | **Rewrite** — lobby protocol tests |
| `internal/server/room_test.go` | **Delete** |
| `internal/signaling/client.go` | **Update** — new Message + PlayerInfo types |
| `internal/ui/lobby.go` | **Rewrite** — ShowMenu (Online btn) + ShowLobby |
| `internal/ui/game.go` | **Update** — sig field, game_over on PhaseEnded |
| `Dockerfile` | **Create** |
| `.dockerignore` | **Create** |
| `fly.toml` | **Create** |

---

## Task 1 — Server: player.go + hub.go rewrite

**Files:**
- Create: `internal/server/player.go`
- Rewrite: `internal/server/hub.go`
- Delete: `internal/server/room.go`
- Delete: `internal/server/room_test.go`

- [ ] **Step 1.1 — Delete room files**

```powershell
Remove-Item internal/server/room.go
Remove-Item internal/server/room_test.go
```

- [ ] **Step 1.2 — Create `internal/server/player.go`**

```go
package server

import "sync"

type PlayerStatus = string

const (
	StatusWaiting PlayerStatus = "waiting"
	StatusPlaying PlayerStatus = "playing"
)

// PlayerInfo is the wire representation of a player sent to clients.
type PlayerInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Player holds server-side state for a connected player.
type Player struct {
	ID        string
	Name      string
	Status    PlayerStatus
	Client    *Client
	PartnerID string
}

type playerStore struct {
	mu       sync.RWMutex
	players  map[string]*Player
	byClient map[*Client]*Player
}

func newPlayerStore() *playerStore {
	return &playerStore{
		players:  make(map[string]*Player),
		byClient: make(map[*Client]*Player),
	}
}

func (s *playerStore) add(p *Player) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.players[p.ID] = p
	s.byClient[p.Client] = p
}

func (s *playerStore) get(id string) *Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.players[id]
}

func (s *playerStore) getByClient(c *Client) *Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byClient[c]
}

func (s *playerStore) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.players[id]; ok {
		delete(s.byClient, p.Client)
		delete(s.players, id)
	}
}

func (s *playerStore) list() []PlayerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PlayerInfo, 0, len(s.players))
	for _, p := range s.players {
		out = append(out, PlayerInfo{ID: p.ID, Name: p.Name, Status: p.Status})
	}
	return out
}

func (s *playerStore) all() []*Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Player, 0, len(s.players))
	for _, p := range s.players {
		out = append(out, p)
	}
	return out
}

// pair marks both players as playing and sets their PartnerID.
func (s *playerStore) pair(aID, bID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.players[aID]; ok {
		a.Status = StatusPlaying
		a.PartnerID = bID
	}
	if b, ok := s.players[bID]; ok {
		b.Status = StatusPlaying
		b.PartnerID = aID
	}
}

// unpair marks both partners as waiting. Idempotent.
func (s *playerStore) unpair(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[id]
	if !ok {
		return
	}
	partnerID := p.PartnerID
	p.Status = StatusWaiting
	p.PartnerID = ""
	if partnerID != "" {
		if partner, ok2 := s.players[partnerID]; ok2 {
			partner.Status = StatusWaiting
			partner.PartnerID = ""
		}
	}
}
```

- [ ] **Step 1.3 — Rewrite `internal/server/hub.go`**

```go
package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = 50 * time.Second
	maxMsg     = 10 * 1024 * 1024
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// SignalMessage is the envelope exchanged between clients and the hub.
// Type values (client→server): "register", "challenge", "challenge_response",
//   "game_over", "offer", "answer", "ice_candidate"
// Type values (server→client): "welcome", "lobby_update", "challenge_received",
//   "challenge_accepted", "challenge_rejected", "game_start", "opponent_left", "error"
type SignalMessage struct {
	Type         string          `json:"type"`
	PlayerID     string          `json:"player_id,omitempty"`
	Name         string          `json:"name,omitempty"`
	TargetID     string          `json:"target_id,omitempty"`
	ChallengerID string          `json:"challenger_id,omitempty"`
	Accept       bool            `json:"accept,omitempty"`
	Role         string          `json:"role,omitempty"`
	Players      []PlayerInfo    `json:"players,omitempty"`
	Payload      json.RawMessage `json:"payload,omitempty"`
	ErrorText    string          `json:"error,omitempty"`
}

// Client wraps a single WebSocket connection.
type Client struct {
	conn *websocket.Conn
	send chan []byte
	once sync.Once
}

func newClient(conn *websocket.Conn) *Client {
	return &Client{conn: conn, send: make(chan []byte, 64)}
}

func (c *Client) writeJSON(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	select {
	case c.send <- data:
	default:
		log.Printf("hub: send queue full, dropping message")
	}
}

func (c *Client) close() {
	c.once.Do(func() { close(c.send) })
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Hub manages all connected players and pending challenges.
type Hub struct {
	players     *playerStore
	challengeMu sync.Mutex
	challenges  map[string]string // challengerID → targetID
}

// NewHub returns a ready Hub.
func NewHub() *Hub {
	return &Hub{
		players:    newPlayerStore(),
		challenges: make(map[string]string),
	}
}

// Run is a no-op kept for API compatibility with cmd/server.
func (h *Hub) Run() {}

// ServeWS is the HTTP handler for /ws.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("hub: upgrade: %v", err)
		return
	}
	c := newClient(conn)
	go c.writePump()
	h.readPump(c)
}

func (h *Hub) readPump(c *Client) {
	defer func() {
		h.handleDisconnect(c)
		c.close()
		c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMsg)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		var msg SignalMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "register":
			h.handleRegister(c, msg)
		case "challenge":
			h.handleChallenge(c, msg)
		case "challenge_response":
			h.handleChallengeResponse(c, msg)
		case "game_over":
			h.handleGameOver(c)
		case "offer", "answer", "ice_candidate":
			h.handleRelay(c, msg)
		default:
			log.Printf("hub: unknown message type %q", msg.Type)
		}
	}
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (h *Hub) handleRegister(c *Client, msg SignalMessage) {
	id := newID()
	p := &Player{ID: id, Name: msg.Name, Status: StatusWaiting, Client: c}
	h.players.add(p)
	c.writeJSON(SignalMessage{Type: "welcome", PlayerID: id, Players: h.players.list()})
	h.broadcastLobbyUpdate(id)
}

func (h *Hub) handleChallenge(c *Client, msg SignalMessage) {
	challenger := h.players.getByClient(c)
	if challenger == nil {
		return
	}
	target := h.players.get(msg.TargetID)
	if target == nil || target.Status != StatusWaiting {
		c.writeJSON(SignalMessage{Type: "error", ErrorText: "jugador no disponible"})
		return
	}
	h.challengeMu.Lock()
	h.challenges[challenger.ID] = target.ID
	h.challengeMu.Unlock()
	target.Client.writeJSON(SignalMessage{
		Type: "challenge_received", ChallengerID: challenger.ID, Name: challenger.Name,
	})
}

func (h *Hub) handleChallengeResponse(c *Client, msg SignalMessage) {
	challenged := h.players.getByClient(c)
	if challenged == nil {
		return
	}
	challenger := h.players.get(msg.ChallengerID)
	if challenger == nil {
		return
	}
	h.challengeMu.Lock()
	delete(h.challenges, msg.ChallengerID)
	h.challengeMu.Unlock()

	if !msg.Accept {
		challenger.Client.writeJSON(SignalMessage{Type: "challenge_rejected", Name: challenged.Name})
		return
	}
	h.players.pair(challenger.ID, challenged.ID)
	challenger.Client.writeJSON(SignalMessage{Type: "game_start", Role: "black"})
	challenged.Client.writeJSON(SignalMessage{Type: "game_start", Role: "white"})
	h.broadcastLobbyUpdate("")
}

func (h *Hub) handleGameOver(c *Client) {
	p := h.players.getByClient(c)
	if p == nil || p.Status != StatusPlaying {
		return // idempotent: already waiting, ignore
	}
	h.players.unpair(p.ID)
	h.broadcastLobbyUpdate("")
}

func (h *Hub) handleRelay(c *Client, msg SignalMessage) {
	sender := h.players.getByClient(c)
	if sender == nil || sender.PartnerID == "" {
		return
	}
	partner := h.players.get(sender.PartnerID)
	if partner == nil {
		return
	}
	partner.Client.writeJSON(msg)
}

func (h *Hub) handleDisconnect(c *Client) {
	p := h.players.getByClient(c)
	if p == nil {
		return
	}
	if p.PartnerID != "" {
		if partner := h.players.get(p.PartnerID); partner != nil {
			h.players.unpair(p.ID)
			partner.Client.writeJSON(SignalMessage{Type: "opponent_left"})
		}
	}
	h.players.remove(p.ID)
	h.broadcastLobbyUpdate("")
}

func (h *Hub) broadcastLobbyUpdate(excludeID string) {
	players := h.players.list()
	msg := SignalMessage{Type: "lobby_update", Players: players}
	for _, p := range h.players.all() {
		if p.ID != excludeID {
			p.Client.writeJSON(msg)
		}
	}
}
```

- [ ] **Step 1.4 — Verify build**

```powershell
go build ./internal/server/...
```

Expected: no errors.

- [ ] **Step 1.5 — Commit**

```bash
git add internal/server/player.go internal/server/hub.go
git rm internal/server/room.go internal/server/room_test.go
git commit -m "feat(server): replace room-code system with player lobby hub"
```

---

## Task 2 — Hub tests (replace hub_test.go)

**Files:**
- Rewrite: `internal/server/hub_test.go`

- [ ] **Step 2.1 — Replace `internal/server/hub_test.go`**

```go
package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gonzabobillo/gonzago/internal/server"
	"github.com/gorilla/websocket"
)

// newTestHub starts a Hub and returns its test HTTP server.
func newTestHub(t *testing.T) *httptest.Server {
	t.Helper()
	hub := server.NewHub()
	go hub.Run()
	srv := httptest.NewServer(http.HandlerFunc(hub.ServeWS))
	t.Cleanup(srv.Close)
	return srv
}

func dialWS(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func readMsg(t *testing.T, conn *websocket.Conn) server.SignalMessage {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	var m server.SignalMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	return m
}

func sendMsg(t *testing.T, conn *websocket.Conn, m server.SignalMessage) {
	t.Helper()
	if err := conn.WriteJSON(m); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
}

// recvType drains messages until one with the matching type arrives.
func recvType(t *testing.T, conn *websocket.Conn, msgType string) server.SignalMessage {
	t.Helper()
	for {
		msg := readMsg(t, conn)
		if msg.Type == msgType {
			return msg
		}
	}
}

// setupPairedGame registers Alice and Bob, has Alice challenge Bob, Bob accepts.
// Returns (connA, aliceID, connB, bobID).
func setupPairedGame(t *testing.T, srv *httptest.Server) (*websocket.Conn, string, *websocket.Conn, string) {
	t.Helper()
	connA := dialWS(t, srv)
	connB := dialWS(t, srv)

	sendMsg(t, connA, server.SignalMessage{Type: "register", Name: "Alice"})
	welcomeA := recvType(t, connA, "welcome")
	aliceID := welcomeA.PlayerID

	sendMsg(t, connB, server.SignalMessage{Type: "register", Name: "Bob"})
	welcomeB := recvType(t, connB, "welcome")
	bobID := welcomeB.PlayerID
	recvType(t, connA, "lobby_update") // Alice sees Bob join

	sendMsg(t, connA, server.SignalMessage{Type: "challenge", TargetID: bobID})
	recvType(t, connB, "challenge_received")
	sendMsg(t, connB, server.SignalMessage{Type: "challenge_response", ChallengerID: aliceID, Accept: true})
	recvType(t, connA, "game_start")
	recvType(t, connB, "game_start")

	return connA, aliceID, connB, bobID
}

func TestRegister_WelcomeAndLobbyUpdate(t *testing.T) {
	srv := newTestHub(t)

	connA := dialWS(t, srv)
	sendMsg(t, connA, server.SignalMessage{Type: "register", Name: "Alice"})
	welcome := recvType(t, connA, "welcome")

	if welcome.PlayerID == "" {
		t.Fatal("PlayerID vacío en welcome")
	}
	if len(welcome.Players) != 1 || welcome.Players[0].Name != "Alice" {
		t.Fatalf("Players inesperado: %v", welcome.Players)
	}
	if welcome.Players[0].Status != "waiting" {
		t.Errorf("Status = %s, want waiting", welcome.Players[0].Status)
	}

	// Second client registers; Alice should receive a lobby_update with 2 players.
	connB := dialWS(t, srv)
	sendMsg(t, connB, server.SignalMessage{Type: "register", Name: "Bob"})
	recvType(t, connB, "welcome")

	update := recvType(t, connA, "lobby_update")
	if len(update.Players) != 2 {
		t.Errorf("lobby_update: want 2 players, got %d", len(update.Players))
	}
}

func TestChallenge_SendsChallengeReceived(t *testing.T) {
	srv := newTestHub(t)

	connA := dialWS(t, srv)
	sendMsg(t, connA, server.SignalMessage{Type: "register", Name: "Alice"})
	welcomeA := recvType(t, connA, "welcome")
	aliceID := welcomeA.PlayerID

	connB := dialWS(t, srv)
	sendMsg(t, connB, server.SignalMessage{Type: "register", Name: "Bob"})
	welcomeB := recvType(t, connB, "welcome")
	bobID := welcomeB.PlayerID
	recvType(t, connA, "lobby_update")

	sendMsg(t, connA, server.SignalMessage{Type: "challenge", TargetID: bobID})

	msg := recvType(t, connB, "challenge_received")
	if msg.ChallengerID != aliceID {
		t.Errorf("ChallengerID = %s, want %s", msg.ChallengerID, aliceID)
	}
	if msg.Name != "Alice" {
		t.Errorf("Name = %s, want Alice", msg.Name)
	}
}

func TestChallengeAccept_StartsGame(t *testing.T) {
	srv := newTestHub(t)

	connA := dialWS(t, srv)
	sendMsg(t, connA, server.SignalMessage{Type: "register", Name: "Alice"})
	welcomeA := recvType(t, connA, "welcome")
	aliceID := welcomeA.PlayerID

	connB := dialWS(t, srv)
	sendMsg(t, connB, server.SignalMessage{Type: "register", Name: "Bob"})
	welcomeB := recvType(t, connB, "welcome")
	bobID := welcomeB.PlayerID
	recvType(t, connA, "lobby_update")

	sendMsg(t, connA, server.SignalMessage{Type: "challenge", TargetID: bobID})
	recvType(t, connB, "challenge_received")
	sendMsg(t, connB, server.SignalMessage{Type: "challenge_response", ChallengerID: aliceID, Accept: true})

	gameStartA := recvType(t, connA, "game_start")
	gameStartB := recvType(t, connB, "game_start")

	if gameStartA.Role != "black" {
		t.Errorf("challenger (Alice) role = %s, want black", gameStartA.Role)
	}
	if gameStartB.Role != "white" {
		t.Errorf("challenged (Bob) role = %s, want white", gameStartB.Role)
	}
}

func TestChallengeReject_NotifiesChallenger(t *testing.T) {
	srv := newTestHub(t)

	connA := dialWS(t, srv)
	sendMsg(t, connA, server.SignalMessage{Type: "register", Name: "Alice"})
	welcomeA := recvType(t, connA, "welcome")
	aliceID := welcomeA.PlayerID

	connB := dialWS(t, srv)
	sendMsg(t, connB, server.SignalMessage{Type: "register", Name: "Bob"})
	welcomeB := recvType(t, connB, "welcome")
	bobID := welcomeB.PlayerID
	recvType(t, connA, "lobby_update")

	sendMsg(t, connA, server.SignalMessage{Type: "challenge", TargetID: bobID})
	recvType(t, connB, "challenge_received")
	sendMsg(t, connB, server.SignalMessage{Type: "challenge_response", ChallengerID: aliceID, Accept: false})

	msg := recvType(t, connA, "challenge_rejected")
	if msg.Name != "Bob" {
		t.Errorf("Name = %s, want Bob", msg.Name)
	}
}

func TestGameOver_ReturnsBothToWaiting(t *testing.T) {
	srv := newTestHub(t)
	connA, _, connB, _ := setupPairedGame(t, srv)

	sendMsg(t, connA, server.SignalMessage{Type: "game_over"})

	update := recvType(t, connA, "lobby_update")
	for _, p := range update.Players {
		if p.Status != "waiting" {
			t.Errorf("player %s status = %s, want waiting", p.Name, p.Status)
		}
	}
	_ = connB
}

func TestRelay_OfferRoutedToPartner(t *testing.T) {
	srv := newTestHub(t)
	connA, _, connB, _ := setupPairedGame(t, srv)

	sendMsg(t, connA, server.SignalMessage{Type: "offer", Payload: json.RawMessage(`"sdp-data"`)})

	msg := recvType(t, connB, "offer")
	if msg.Type != "offer" {
		t.Errorf("want offer, got %s", msg.Type)
	}
}

func TestDisconnect_NotifiesPartner(t *testing.T) {
	srv := newTestHub(t)
	connA, _, connB, _ := setupPairedGame(t, srv)

	connA.Close()

	msg := recvType(t, connB, "opponent_left")
	if msg.Type != "opponent_left" {
		t.Errorf("want opponent_left, got %s", msg.Type)
	}
}
```

- [ ] **Step 2.2 — Run tests (must all pass)**

```powershell
go test ./internal/server/... -v -timeout 30s
```

Expected: all tests PASS. If any fail, fix the handler in hub.go before continuing.

- [ ] **Step 2.3 — Commit**

```bash
git add internal/server/hub_test.go
git commit -m "test(server): replace room tests with lobby protocol tests"
```

---

## Task 3 — signaling/client.go: update Message struct

**Files:**
- Modify: `internal/signaling/client.go`

- [ ] **Step 3.1 — Replace the `Message` struct and add `PlayerInfo`**

Replace lines 21-27 in `internal/signaling/client.go` (the `Message` type block) with:

```go
// PlayerInfo mirrors server.PlayerInfo (kept in sync manually to avoid import cycle).
type PlayerInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Message mirrors server.SignalMessage (kept in sync manually to avoid import cycle).
type Message struct {
	Type         string          `json:"type"`
	PlayerID     string          `json:"player_id,omitempty"`
	Name         string          `json:"name,omitempty"`
	TargetID     string          `json:"target_id,omitempty"`
	ChallengerID string          `json:"challenger_id,omitempty"`
	Accept       bool            `json:"accept,omitempty"`
	Role         string          `json:"role,omitempty"`
	Players      []PlayerInfo    `json:"players,omitempty"`
	Payload      json.RawMessage `json:"payload,omitempty"`
	ErrorText    string          `json:"error,omitempty"`
}
```

- [ ] **Step 3.2 — Verify build (signaling + anything that imports it)**

```powershell
go build ./internal/signaling/... ./internal/ui/...
```

The UI build will fail because `lobby.go` still uses `RoomCode` and old message types — that's expected. Fix the signaling package errors only; UI errors are fixed in Task 4.

If `go build ./internal/signaling/...` alone fails, fix those errors first.

- [ ] **Step 3.3 — Commit**

```bash
git add internal/signaling/client.go
git commit -m "feat(signaling): update Message to lobby protocol"
```

---

## Task 4 — UI: lobby.go rewrite

**Files:**
- Rewrite: `internal/ui/lobby.go`

- [ ] **Step 4.1 — Rewrite `internal/ui/lobby.go`**

```go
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

	onlineBtn := widget.NewButton("Jugar Online", func() {
		size := 9
		switch sizeSelect.Selected {
		case "13×13":
			size = 13
		case "19×19":
			size = 19
		}
		komi := parseKomi(komiEntry.Text)

		nameEntry := widget.NewEntry()
		nameEntry.SetPlaceHolder("Tu nombre")
		dialog.ShowCustomConfirm(
			"Partida Online", "Conectar", "Cancelar",
			container.NewVBox(widget.NewLabel("¿Cómo te llamas?"), nameEntry),
			func(ok bool) {
				if !ok || nameEntry.Text == "" {
					return
				}
				playerName := nameEntry.Text
				go func() {
					sc, err := signaling.Connect(a.ServerURL)
					if err != nil {
						fyne.Do(func() { dialog.ShowError(err, a.win) })
						return
					}
					sc.Send(signaling.Message{Type: "register", Name: playerName})
					for msg := range sc.Recv() {
						if msg.Type == "welcome" {
							myID := msg.PlayerID
							fyne.Do(func() {
								a.ShowLobby(sc, myID, playerName, size, komi)
							})
							return
						}
					}
				}()
			},
			a.win,
		)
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
		onlineBtn,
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
	screen := newGameScreen(a, g, gamestate.Empty, nil, nil, "", "")
	a.setContent(screen.canvas())
	screen.start()
}

// ShowLobby renders the player lobby and handles signaling messages until game_start.
func (a *App) ShowLobby(sc *signaling.Client, myID, myName string, boardSize int, komi float64) {
	myLabel := widget.NewLabelWithStyle(
		"Tú: "+myName+" [esperando]",
		fyne.TextAlignCenter, fyne.TextStyle{Bold: true},
	)

	playersVBox := container.NewVBox()

	buildPlayerList := func(players []signaling.PlayerInfo) {
		playersVBox.RemoveAll()
		for _, p := range players {
			p := p
			if p.ID == myID {
				continue
			}
			nameLabel := widget.NewLabel(p.Name)
			statusLabel := widget.NewLabel("[" + p.Status + "]")
			row := container.NewHBox(nameLabel, statusLabel)
			if p.Status == "waiting" {
				btn := widget.NewButton("Retar", func() {
					sc.Send(signaling.Message{Type: "challenge", TargetID: p.ID})
				})
				row.Add(btn)
			}
			playersVBox.Add(row)
		}
		playersVBox.Refresh()
	}

	backBtn := widget.NewButton("← Menú", func() {
		sc.Close()
		a.ShowMenu()
	})

	content := container.NewBorder(
		container.NewVBox(
			widget.NewLabelWithStyle("GonzaGo — Lobby", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
			myLabel,
			widget.NewSeparator(),
		),
		backBtn,
		nil, nil,
		container.NewVScroll(playersVBox),
	)
	a.setContent(content)

	go func() {
		for {
			select {
			case msg, ok := <-sc.Recv():
				if !ok {
					return
				}
				switch msg.Type {
				case "lobby_update":
					players := msg.Players
					fyne.Do(func() { buildPlayerList(players) })
				case "challenge_received":
					challengerID := msg.ChallengerID
					challengerName := msg.Name
					fyne.Do(func() {
						dialog.ShowConfirm(
							"Reto recibido",
							challengerName+" te reta. ¿Aceptar?",
							func(accept bool) {
								sc.Send(signaling.Message{
									Type:         "challenge_response",
									ChallengerID: challengerID,
									Accept:       accept,
								})
							},
							a.win,
						)
					})
				case "game_start":
					role := msg.Role
					fyne.Do(func() {
						color := gamestate.Black
						if role == "white" {
							color = gamestate.White
						}
						a.doWebRTCHandshake(sc, color, myID, myName, boardSize, komi)
					})
					return // hand off sc to the handshake goroutines
				}
			case <-sc.Done():
				return
			}
		}
	}()
}

// doWebRTCHandshake orchestrates the WebRTC offer/answer/ICE exchange
// via the signaling channel and launches the game screen when the DataChannel opens.
// sc is NOT closed here; it stays open so the game can send game_over.
// sigDone is closed when peer.Ready() fires to stop all signaling read goroutines,
// so that when the game ends and ShowLobby is called, no stale goroutine competes
// for messages on sc.Recv().
func (a *App) doWebRTCHandshake(sc *signaling.Client, myColor gamestate.Color, myID, myName string, boardSize int, komi float64) {
	peer, err := p2p.NewPeer(nil)
	if err != nil {
		a.ShowMenu()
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
				sc.Send(signaling.Message{Type: "ice_candidate", Payload: data})
			case <-sigDone:
				return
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
		sc.Send(signaling.Message{Type: "offer", Payload: sdpJSON})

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
						sc.Send(signaling.Message{Type: "answer", Payload: ansJSON})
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
		<-peer.Ready()
		close(sigDone) // stop all signaling read goroutines before game starts

		cfg := gamestate.Config{BoardSize: boardSize, Komi: komi, Superko: false}
		if myColor == gamestate.Black {
			peer.Send(p2p.GameMessage{
				Type:      p2p.MsgGameConfig,
				BoardSize: boardSize,
				Komi:      komi,
			})
		} else {
			msg := <-peer.Recv()
			if msg.Type == p2p.MsgGameConfig && msg.BoardSize > 0 {
				cfg.BoardSize = msg.BoardSize
				cfg.Komi = msg.Komi
			}
		}

		g, _ := gamestate.NewGame(cfg)
		fyne.Do(func() {
			screen := newGameScreen(a, g, myColor, peer, sc, myID, myName)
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
```

- [ ] **Step 4.2 — Build UI package (expect game.go errors about newGameScreen signature)**

```powershell
go build ./internal/ui/...
```

Expected: compile error in game.go because `newGameScreen` signature changed. That's fine — fixed in Task 5.

- [ ] **Step 4.3 — Commit lobby.go now (before fixing game.go)**

```bash
git add internal/ui/lobby.go
git commit -m "feat(ui): replace room-code screens with player lobby"
```

---

## Task 5 — UI: game.go — add sig field + send game_over

**Files:**
- Modify: `internal/ui/game.go`

- [ ] **Step 5.1 — Update `GameScreen` struct** (add sig, myID, myName, gameOverOnce)

Replace the struct definition (lines 16-34):

```go
// GameScreen manages one full game (local or P2P).
type GameScreen struct {
	app     *App
	game    *gamestate.Game
	myColor gamestate.Color  // Empty = local two-player
	peer    *p2p.Peer        // nil = local
	sig     *signaling.Client // nil = local; kept open for game_over
	myID    string
	myName  string

	gameOverOnce sync.Once

	mu       sync.RWMutex
	lastMove *gamestate.Point

	board      *BoardWidget
	statusLbl  *widget.Label
	captureLbl *widget.Label
	phaseLbl   *widget.Label
	scoreLbl   *widget.Label
	passBtn    *widget.Button
	resignBtn  *widget.Button
	acceptBtn  *widget.Button
	rejectBtn  *widget.Button
}
```

- [ ] **Step 5.2 — Update `newGameScreen` constructor**

Replace the function signature and body (lines 36-45):

```go
func newGameScreen(app *App, g *gamestate.Game, myColor gamestate.Color, peer *p2p.Peer, sig *signaling.Client, myID, myName string) *GameScreen {
	gs := &GameScreen{
		app:     app,
		game:    g,
		myColor: myColor,
		peer:    peer,
		sig:     sig,
		myID:    myID,
		myName:  myName,
	}
	gs.buildWidgets()
	return gs
}
```

- [ ] **Step 5.3 — Update `canvas()` back button to close sig**

Replace the `backBtn` definition in `canvas()` (lines 79-83):

```go
backBtn := widget.NewButton("← Menú", func() {
    if gs.peer != nil {
        gs.peer.Close()
    }
    if gs.sig != nil {
        gs.sig.Close()
    }
    gs.app.ShowMenu()
})
```

- [ ] **Step 5.4 — Add game_over + return-to-lobby logic in `refreshUI()`**

In the `case gamestate.PhaseEnded:` block inside `refreshUI()`, add the following right after the existing `gs.passBtn.Hide() / gs.resignBtn.Hide() / gs.acceptBtn.Hide() / gs.rejectBtn.Hide()` calls:

```go
		// For online games: send game_over once and return to lobby after 4 s.
		if gs.sig != nil {
			gs.gameOverOnce.Do(func() {
				gs.sig.Send(signaling.Message{Type: "game_over"})
				time.AfterFunc(4*time.Second, func() {
					fyne.Do(func() {
						if gs.peer != nil {
							gs.peer.Close()
						}
						gs.app.ShowLobby(gs.sig, gs.myID, gs.myName,
							gs.game.Config.BoardSize, gs.game.Config.Komi)
					})
				})
			})
		}
```

- [ ] **Step 5.5 — Add missing imports to game.go**

The `import` block in game.go needs `"time"` and `"github.com/gonzabobillo/gonzago/internal/signaling"`. Add them:

```go
import (
	"fmt"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/gonzabobillo/gonzago/internal/gamestate"
	"github.com/gonzabobillo/gonzago/internal/p2p"
	"github.com/gonzabobillo/gonzago/internal/scoring"
	"github.com/gonzabobillo/gonzago/internal/signaling"
)
```

- [ ] **Step 5.6 — Build the full UI package**

```powershell
go build ./internal/ui/...
```

Expected: no errors.

- [ ] **Step 5.7 — Run all server tests to confirm nothing broke**

```powershell
go test ./internal/server/... ./internal/gamestate/... ./internal/scoring/... -v -timeout 30s
```

Expected: all PASS.

- [ ] **Step 5.8 — Commit**

```bash
git add internal/ui/game.go
git commit -m "feat(ui): send game_over and return to lobby when game ends"
```

---

## Task 6 — Deployment: Dockerfile, .dockerignore, fly.toml

**Files:**
- Create: `Dockerfile`
- Create: `.dockerignore`
- Create: `fly.toml`

- [ ] **Step 6.1 — Create `Dockerfile`**

```dockerfile
FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o server ./cmd/server

FROM alpine:3.20
RUN adduser -D app
USER app
COPY --from=builder /app/server /usr/local/bin/server
EXPOSE 8080
ENTRYPOINT ["server"]
```

- [ ] **Step 6.2 — Create `.dockerignore`**

```
.git
.claude
*.exe
docs
```

- [ ] **Step 6.3 — Create `fly.toml`**

```toml
app = "gonzago-server"
primary_region = "mad"

[build]

[env]
  GOMEMLIMIT = "200MiB"

[http_service]
  internal_port = 8080
  force_https = true
  auto_stop_machines = true
  auto_start_machines = true

  [[http_service.checks]]
    path = "/health"
    interval = "30s"
    timeout = "5s"

[[vm]]
  memory = "256mb"
  cpu_kind = "shared"
  cpus = 1
```

- [ ] **Step 6.4 — Test Docker build locally**

```bash
docker build -t gonzago-server .
```

Expected: image builds successfully (two stages, final image based on alpine:3.20).

- [ ] **Step 6.5 — Commit**

```bash
git add Dockerfile .dockerignore fly.toml
git commit -m "feat: add Dockerfile and fly.toml for fly.io deployment"
```

- [ ] **Step 6.6 — Deploy to fly.io**

```bash
fly deploy
```

Expected: deployment succeeds. Check with:

```bash
fly status
fly logs
```

Health check at `https://gonzago-server.fly.dev/health` should return `ok`.

---

## Verification end-to-end

- [ ] **Local test (3 terminals)**

Terminal 1:
```powershell
go run ./cmd/server
```

Terminal 2:
```powershell
go run ./cmd/client
```

Terminal 3:
```powershell
go run ./cmd/client
```

Verify:
1. Both clients show the main menu
2. Both click "Jugar Online", enter different names → lobby appears with 1 other player
3. One player clicks "Retar" → challenge dialog appears on the other
4. Other accepts → game starts (Black vs White)
5. Play a few moves, then resign or accept score
6. After ~4 seconds, both clients return to the lobby showing both players as "waiting"

- [ ] **Production test**

```powershell
$env:SERVER_URL = "wss://gonzago-server.fly.dev/ws"
go run ./cmd/client
```

Open a second client with the same env var from another machine or terminal. Repeat the lobby flow.
