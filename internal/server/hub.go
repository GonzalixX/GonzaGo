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
	maxMsg     = 1 * 1024 * 1024
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// SignalMessage is the envelope exchanged between clients and the hub.
// Type values (client→server): "register", "challenge", "challenge_response",
//
//	"game_over", "offer", "answer", "ice_candidate"
//
// Type values (server→client): "welcome", "lobby_update", "challenge_received",
//
//	"challenge_rejected", "game_start", "opponent_left", "error"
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
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func (h *Hub) handleRegister(c *Client, msg SignalMessage) {
	if h.players.getByClient(c) != nil {
		return // already registered — ignore duplicate
	}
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
	// Hold challengeMu while checking target status to prevent TOCTOU.
	// Lock order is always: challengeMu → playerStore.RLock (consistent with handleChallengeResponse).
	h.challengeMu.Lock()
	target := h.players.get(msg.TargetID) // acquires/releases playerStore.RLock inside
	if target == nil || target.Status != StatusWaiting {
		h.challengeMu.Unlock()
		c.writeJSON(SignalMessage{Type: "error", ErrorText: "jugador no disponible"})
		return
	}
	h.challenges[challenger.ID] = target.ID
	h.challengeMu.Unlock()
	// target.Client and target.Name are immutable after construction — safe to read without lock.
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
	storedTarget, ok := h.challenges[msg.ChallengerID]
	if ok {
		delete(h.challenges, msg.ChallengerID)
	}
	h.challengeMu.Unlock()
	if !ok || storedTarget != challenged.ID {
		return // stale or forged response — ignore
	}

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
	// Clean up any pending challenge this player is involved in.
	h.challengeMu.Lock()
	delete(h.challenges, p.ID) // remove if challenger
	for k, v := range h.challenges {
		if v == p.ID {
			delete(h.challenges, k) // remove if target
		}
	}
	h.challengeMu.Unlock()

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
	infos, players := h.players.snapshot()
	msg := SignalMessage{Type: "lobby_update", Players: infos}
	for _, p := range players {
		if p.ID != excludeID {
			p.Client.writeJSON(msg)
		}
	}
}
