// Package signaling provides a WebSocket client for the GonzaGo signaling server.
package signaling

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait = 10 * time.Second
	pongWait  = 60 * time.Second
	pingPeriod = 50 * time.Second
)

// PlayerInfo represents a player in the lobby.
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

// Client is a thread-safe WebSocket client to the signaling server.
type Client struct {
	conn    *websocket.Conn
	send    chan Message
	recv    chan Message
	done    chan struct{}
	once    sync.Once
}

// Connect dials the signaling server at serverURL (e.g. "ws://localhost:8080/ws").
func Connect(serverURL string) (*Client, error) {
	conn, _, err := websocket.DefaultDialer.Dial(serverURL, nil)
	if err != nil {
		return nil, fmt.Errorf("signaling dial %s: %w", serverURL, err)
	}
	c := &Client{
		conn: conn,
		send: make(chan Message, 32),
		recv: make(chan Message, 32),
		done: make(chan struct{}),
	}
	go c.readPump()
	go c.writePump()
	return c, nil
}

// Send queues a message for transmission. Non-blocking; drops if queue is full.
func (c *Client) Send(m Message) {
	select {
	case c.send <- m:
	case <-c.done:
	default:
		log.Println("signaling: send queue full, dropping message")
	}
}

// Recv returns the channel on which incoming messages from the server arrive.
func (c *Client) Recv() <-chan Message {
	return c.recv
}

// Done returns a channel closed when the connection is terminated.
func (c *Client) Done() <-chan struct{} {
	return c.done
}

// Close tears down the connection.
func (c *Client) Close() {
	c.once.Do(func() {
		c.conn.Close()
		close(c.done)
	})
}

func (c *Client) readPump() {
	defer func() {
		c.Close()
		close(c.recv)
	}()
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var m Message
		if err := json.Unmarshal(data, &m); err != nil {
			log.Printf("signaling: unmarshal error: %v", err)
			continue
		}
		select {
		case c.recv <- m:
		case <-c.done:
			return
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case m, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteJSON(m); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case <-c.done:
			return
		}
	}
}
