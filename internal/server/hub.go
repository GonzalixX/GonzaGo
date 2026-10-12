package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gonzabobillo/gonzago/internal/db"
	"github.com/gonzabobillo/gonzago/internal/wire"
	"github.com/gorilla/websocket"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = 50 * time.Second
	maxMsg     = 1 * 1024 * 1024
	maxNameLen = 24 // runes
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// Client wraps a single WebSocket connection.
type Client struct {
	conn     *websocket.Conn
	send     chan []byte
	mu       sync.Mutex // guards closed and send writes
	closed   bool
	userID   string // set from the session token on connect; empty if auth disabled
	userName string // account name from the session; empty if auth disabled
}

func newClient(conn *websocket.Conn) *Client {
	return &Client{conn: conn, send: make(chan []byte, 64)}
}

func (c *Client) writeJSON(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	select {
	case c.send <- data:
	default:
		log.Printf("hub: send queue full, dropping message")
	}
	c.mu.Unlock()
}

func (c *Client) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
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
	var userID, userName string
	if h.authEnabled {
		token := r.URL.Query().Get("token")
		if token == "" {
			http.Error(w, "missing token", http.StatusUnauthorized)
			return
		}
		var err error
		userID, _, userName, err = h.db.ValidateSession(token)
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
	c.userName = userName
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
		var msg wire.Message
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

func (h *Hub) handleRegister(c *Client, msg wire.Message) {
	if h.players.getByClient(c) != nil {
		return
	}
	// With auth the lobby shows the account name, so nobody can pose as
	// another user; without auth the client-chosen name is sanitized.
	name := c.userName
	if name == "" {
		name = sanitizeName(msg.Name)
	}
	id := newID()
	p := &Player{ID: id, Name: name, Status: StatusWaiting, Client: c, UserID: c.userID}
	h.players.add(p)
	c.writeJSON(wire.Message{Type: "welcome", PlayerID: id, Players: h.players.list()})
	h.broadcastLobbyUpdate(id)
}

func (h *Hub) handleChallenge(c *Client, msg wire.Message) {
	challenger := h.players.getByClient(c)
	if challenger == nil {
		return
	}
	h.challengeMu.Lock()
	target := h.players.get(msg.TargetID)
	if target == nil || target.ID == challenger.ID ||
		!h.players.isWaiting(target.ID) || !h.players.isWaiting(challenger.ID) {
		h.challengeMu.Unlock()
		c.writeJSON(wire.Message{Type: "error", ErrorText: "jugador no disponible"})
		return
	}
	h.challenges[challenger.ID] = target.ID
	h.challengeMu.Unlock()
	// Board size and komi are informational for the challenged player; the
	// authoritative config is sent P2P by Black once the DataChannel opens.
	target.Client.writeJSON(wire.Message{
		Type: "challenge_received", ChallengerID: challenger.ID, Name: challenger.Name,
		BoardSize: msg.BoardSize, Komi: msg.Komi,
	})
}

func (h *Hub) handleChallengeResponse(c *Client, msg wire.Message) {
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
		challenger.Client.writeJSON(wire.Message{Type: "challenge_rejected", Name: challenged.Name})
		return
	}
	if !h.players.pairIfWaiting(challenger.ID, challenged.ID) {
		c.writeJSON(wire.Message{Type: "error", ErrorText: "jugador no disponible"})
		return
	}
	challenger.Client.writeJSON(wire.Message{Type: "game_start", Role: "black", Name: challenged.Name})
	challenged.Client.writeJSON(wire.Message{Type: "game_start", Role: "white", Name: challenger.Name})
	h.broadcastLobbyUpdate("")
}

func (h *Hub) handleGameOver(c *Client, msg wire.Message) {
	p := h.players.getByClient(c)
	if p == nil {
		return
	}
	// The result is trusted from whichever client reports first. That is fine
	// for a small app among friends, but a modified client (or a script using
	// the session token) can report any winner. Hardening, if ever needed:
	//   1. Keep the first report pending and only save when the partner sends
	//      an identical one (winner, scores); drop mismatches.
	//   2. Record a disconnect while playing as a loss for the leaver
	//      (handleDisconnect), so quitting a lost game does not avoid it.
	//   3. Refuse to pair two connections with the same UserID, and rate-limit
	//      games between the same two accounts to stop win farming.
	//   4. Ultimately, replay the move list server-side with gamestate+scoring
	//      instead of trusting reported scores.
	role, userID, partnerUserID := h.players.unpairIfPlaying(p.ID)
	if role == "" {
		// Already handled by the other player's game_over. That broadcast may
		// have been consumed by this client before it returned to the lobby,
		// so send it the current list again.
		c.writeJSON(wire.Message{Type: "lobby_update", Players: h.players.list()})
		return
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

func (h *Hub) handleRelay(c *Client, msg wire.Message) {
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
			partner.Client.writeJSON(wire.Message{Type: "opponent_left"})
		}
	}
	h.players.remove(p.ID)
	h.broadcastLobbyUpdate("")
}

func (h *Hub) broadcastLobbyUpdate(excludeID string) {
	infos, players := h.players.snapshot()
	msg := wire.Message{Type: "lobby_update", Players: infos}
	for _, p := range players {
		if p.ID != excludeID {
			p.Client.writeJSON(msg)
		}
	}
}

// sanitizeName trims whitespace, drops control characters and caps the length
// of a client-chosen display name.
func sanitizeName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if r := []rune(name); len(r) > maxNameLen {
		name = string(r[:maxNameLen])
	}
	if name == "" {
		return "Player"
	}
	return name
}
