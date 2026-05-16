// Package signaling provides a WebSocket client for the GonzaGo signaling server.
package signaling

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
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
	// Game result — sent by client in game_over message.
	WinnerColor string  `json:"winner_color,omitempty"`
	BlackScore  float64 `json:"black_score,omitempty"`
	WhiteScore  float64 `json:"white_score,omitempty"`
	BoardSize   int     `json:"board_size,omitempty"`
	Komi        float64 `json:"komi,omitempty"`
}

// Client is a thread-safe WebSocket client to the signaling server.
type Client struct {
	conn   *websocket.Conn
	send   chan Message
	recv   chan Message
	done   chan struct{}
	once   sync.Once
	cancel context.CancelFunc
}

// Connect dials the signaling server at serverURL (e.g. "ws://localhost:8080/ws").
func Connect(serverURL string) (*Client, error) {
	conn, _, err := websocket.Dial(context.Background(), serverURL, nil)
	if err != nil {
		return nil, fmt.Errorf("signaling dial %s: %w", serverURL, err)
	}
	conn.SetReadLimit(1 << 20) // 1 MB — suficiente para SDP/ICE

	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{
		conn:   conn,
		send:   make(chan Message, 32),
		recv:   make(chan Message, 32),
		done:   make(chan struct{}),
		cancel: cancel,
	}
	go c.readPump(ctx)
	go c.writePump(ctx)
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
		c.cancel()
		c.conn.Close(websocket.StatusNormalClosure, "")
		close(c.done)
	})
}

func (c *Client) readPump(ctx context.Context) {
	defer func() {
		c.Close()
		close(c.recv)
	}()
	for {
		var m Message
		if err := wsjson.Read(ctx, c.conn, &m); err != nil {
			return
		}
		select {
		case c.recv <- m:
		case <-ctx.Done():
			return
		}
	}
}

func (c *Client) writePump(ctx context.Context) {
	for {
		select {
		case m, ok := <-c.send:
			if !ok {
				c.conn.Close(websocket.StatusNormalClosure, "")
				return
			}
			if err := wsjson.Write(ctx, c.conn, m); err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}
