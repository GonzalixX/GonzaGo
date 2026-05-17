package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gonzabobillo/gonzago/internal/db"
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
	// Game result fields — sent by client in game_over, used by server to save to DB.
	WinnerColor string  `json:"winner_color,omitempty"`
	BlackScore  float64 `json:"black_score,omitempty"`
	WhiteScore  float64 `json:"white_score,omitempty"`
	BoardSize   int     `json:"board_size,omitempty"`
	Komi        float64 `json:"komi,omitempty"`
}

// Client wraps a single WebSocket connection.
type Client struct {
	conn   *websocket.Conn
	send   chan []byte
	once   sync.Once
	userID string // set from JWT on connect; empty if auth disabled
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
	db          *db.DB            // nil if DATABASE_URL not set
	authEnabled bool              // true when NEON_AUTH_URL is configured
}

// NewHub returns a ready Hub. database may be nil (persistence disabled).
// authEnabled should be true when NEON_AUTH_URL is set; the hub will then require
// a valid session token on every WebSocket connection.
func NewHub(database *db.DB, authEnabled bool) *Hub {
	return &Hub{
		players:     newPlayerStore(),
		challenges:  make(map[string]string),
		db:          database,
		authEnabled: authEnabled,
	}
}


// ServeWS is the HTTP handler for /ws.
// If auth is enabled, requires a valid Neon Auth session token in the ?token= query parameter.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	var userID string
	if h.authEnabled {
		token := r.URL.Query().Get("token")
		if token == "" {
			http.Error(w, "missing token", http.StatusUnauthorized)
			return
		}
		var err error
		userID, _, _, err = h.db.ValidateSession(token)
		if err != nil {
			log.Printf("hub: invalid token: %v", err)
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("hub: upgrade: %v", err)
		return
	}
	c := newClient(conn)
	c.userID = userID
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
			h.handleGameOver(c, msg)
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
		return
	}
	id := newID()
	p := &Player{ID: id, Name: msg.Name, Status: StatusWaiting, Client: c, UserID: c.userID}
	h.players.add(p)
	c.writeJSON(SignalMessage{Type: "welcome", PlayerID: id, Players: h.players.list()})
	h.broadcastLobbyUpdate(id)
}

func (h *Hub) handleChallenge(c *Client, msg SignalMessage) {
	challenger := h.players.getByClient(c)
	if challenger == nil {
		return
	}
	h.challengeMu.Lock()
	target := h.players.get(msg.TargetID)
	if target == nil || target.Status != StatusWaiting {
		h.challengeMu.Unlock()
		c.writeJSON(SignalMessage{Type: "error", ErrorText: "jugador no disponible"})
		return
	}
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
	storedTarget, ok := h.challenges[msg.ChallengerID]
	if ok {
		delete(h.challenges, msg.ChallengerID)
	}
	h.challengeMu.Unlock()
	if !ok || storedTarget != challenged.ID {
		return
	}

	if !msg.Accept {
		challenger.Client.writeJSON(SignalMessage{Type: "challenge_rejected", Name: challenged.Name})
		return
	}
	h.players.pair(challenger.ID, challenged.ID)
	challenger.Client.writeJSON(SignalMessage{Type: "game_start", Role: "black", Name: challenged.Name})
	challenged.Client.writeJSON(SignalMessage{Type: "game_start", Role: "white", Name: challenger.Name})
	h.broadcastLobbyUpdate("")
}

func (h *Hub) handleGameOver(c *Client, msg SignalMessage) {
	p := h.players.getByClient(c)
	if p == nil {
		return
	}
	role, userID, partnerUserID := h.players.unpairIfPlaying(p.ID)
	if role == "" {
		return // already handled by the other player's game_over
	}

	if h.db != nil && msg.WinnerColor != "" && userID != "" && partnerUserID != "" {
		var blackID, whiteID string
		if role == "black" {
			blackID, whiteID = userID, partnerUserID
		} else {
			blackID, whiteID = partnerUserID, userID
		}
		record := db.GameRecord{
			BlackPlayerID: blackID,
			WhitePlayerID: whiteID,
			WinnerColor:   msg.WinnerColor,
			BoardSize:     msg.BoardSize,
			Komi:          msg.Komi,
			BlackScore:    msg.BlackScore,
			WhiteScore:    msg.WhiteScore,
		}
		go func() {
			if err := h.db.SaveGame(record); err != nil {
				log.Printf("hub: save game: %v", err)
			}
		}()
	}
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
	h.challengeMu.Lock()
	delete(h.challenges, p.ID)
	for k, v := range h.challenges {
		if v == p.ID {
			delete(h.challenges, k)
		}
	}
	h.challengeMu.Unlock()

	// Read PartnerID under lock before unpair clears it.
	partnerID := h.players.partnerID(p.ID)
	if partnerID != "" {
		if partner := h.players.get(partnerID); partner != nil {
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
