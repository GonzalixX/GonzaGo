package server

import (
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
	maxMsg     = 64 * 1024
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// SignalMessage is the envelope exchanged between clients and the hub.
// Type values: "create", "created", "join", "joined", "full", "not_found",
//
//	"offer", "answer", "ice_candidate", "error"
type SignalMessage struct {
	Type      string          `json:"type"`
	RoomCode  string          `json:"room_code,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	Role      string          `json:"role,omitempty"` // "black" or "white"
	ErrorText string          `json:"error,omitempty"`
}

// Client wraps a single WebSocket connection.
type Client struct {
	conn  *websocket.Conn
	send  chan []byte
	once  sync.Once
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
		// Slow client: drop the message to avoid blocking.
	}
}

func (c *Client) close() {
	c.once.Do(func() { close(c.send) })
}

// writePump serialises all writes to the connection.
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

// Hub handles all incoming WebSocket connections.
type Hub struct {
	rooms *RoomStore
}

// NewHub creates a Hub with an empty room store.
func NewHub() *Hub {
	return &Hub{rooms: NewRoomStore()}
}

// ServeWS is the HTTP handler for /ws.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade: %v", err)
		return
	}
	c := newClient(conn)
	go c.writePump()
	h.readPump(c)
}

func (h *Hub) readPump(c *Client) {
	defer func() {
		// Clean up room if this client was in one.
		if room := h.rooms.FindByClient(c); room != nil {
			// Notify the peer if present.
			peer := room.Black
			if room.Black == c {
				peer = room.White
			}
			if peer != nil {
				peer.writeJSON(SignalMessage{Type: "peer_left"})
			}
			h.rooms.Remove(room.Code)
		}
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
		h.dispatch(c, msg)
	}
}

func (h *Hub) dispatch(c *Client, msg SignalMessage) {
	switch msg.Type {
	case "create":
		room := h.rooms.Create(c)
		c.writeJSON(SignalMessage{Type: "created", RoomCode: room.Code, Role: "black"})

	case "join":
		room := h.rooms.Join(msg.RoomCode, c)
		if room == nil {
			c.writeJSON(SignalMessage{Type: "not_found", ErrorText: "sala no encontrada o llena"})
			return
		}
		// Notify both players.
		c.writeJSON(SignalMessage{Type: "joined", RoomCode: room.Code, Role: "white"})
		room.Black.writeJSON(SignalMessage{Type: "joined", RoomCode: room.Code, Role: "black"})

	case "offer", "answer", "ice_candidate":
		// Relay to the peer in the same room.
		room := h.rooms.FindByClient(c)
		if room == nil {
			return
		}
		peer := room.White
		if room.White == c {
			peer = room.Black
		}
		if peer != nil {
			peer.writeJSON(msg)
		}

	default:
		log.Printf("hub: unknown message type %q", msg.Type)
	}
}
