// Package signaling provides a WebSocket client for the GonzaGo signaling server.
package signaling

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/gonzabobillo/gonzago/internal/wire"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

// Client is a thread-safe WebSocket client to the signaling server.
type Client struct {
	conn   *websocket.Conn
	send   chan wire.Message
	recv   chan wire.Message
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
		send:   make(chan wire.Message, 32),
		recv:   make(chan wire.Message, 32),
		done:   make(chan struct{}),
		cancel: cancel,
	}
	go c.readPump(ctx)
	go c.writePump(ctx)
	return c, nil
}

// Send queues a message for transmission. Non-blocking; drops if queue is full.
func (c *Client) Send(m wire.Message) {
	select {
	case c.send <- m:
	case <-c.done:
	default:
		log.Println("signaling: send queue full, dropping message")
	}
}

// Recv returns the channel on which incoming messages from the server arrive.
func (c *Client) Recv() <-chan wire.Message {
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
		var m wire.Message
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
