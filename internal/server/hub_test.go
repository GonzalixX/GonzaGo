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

func dialWS(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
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

func TestHub_CreateAndJoin(t *testing.T) {
	hub := server.NewHub()
	srv := httptest.NewServer(http.HandlerFunc(hub.ServeWS))
	defer srv.Close()

	black := dialWS(t, srv)
	defer black.Close()

	// Create room.
	sendMsg(t, black, server.SignalMessage{Type: "create"})
	resp := readMsg(t, black)
	if resp.Type != "created" {
		t.Fatalf("tipo esperado 'created', got '%s'", resp.Type)
	}
	code := resp.RoomCode
	if code == "" {
		t.Fatal("código de sala vacío en la respuesta")
	}
	if resp.Role != "black" {
		t.Errorf("role = %q, want 'black'", resp.Role)
	}

	// Join room with second client.
	white := dialWS(t, srv)
	defer white.Close()

	sendMsg(t, white, server.SignalMessage{Type: "join", RoomCode: code})

	// White gets "joined".
	wResp := readMsg(t, white)
	if wResp.Type != "joined" || wResp.Role != "white" {
		t.Errorf("white: esperaba joined/white, got %s/%s", wResp.Type, wResp.Role)
	}

	// Black also gets "joined".
	bResp := readMsg(t, black)
	if bResp.Type != "joined" || bResp.Role != "black" {
		t.Errorf("black: esperaba joined/black, got %s/%s", bResp.Type, bResp.Role)
	}
}

func TestHub_JoinNotFound(t *testing.T) {
	hub := server.NewHub()
	srv := httptest.NewServer(http.HandlerFunc(hub.ServeWS))
	defer srv.Close()

	conn := dialWS(t, srv)
	defer conn.Close()

	sendMsg(t, conn, server.SignalMessage{Type: "join", RoomCode: "no-existe-sala-xyz"})
	resp := readMsg(t, conn)
	if resp.Type != "not_found" {
		t.Errorf("tipo esperado 'not_found', got '%s'", resp.Type)
	}
}

func TestHub_RelayOffer(t *testing.T) {
	hub := server.NewHub()
	srv := httptest.NewServer(http.HandlerFunc(hub.ServeWS))
	defer srv.Close()

	black := dialWS(t, srv)
	defer black.Close()
	white := dialWS(t, srv)
	defer white.Close()

	// Setup room.
	sendMsg(t, black, server.SignalMessage{Type: "create"})
	created := readMsg(t, black)
	sendMsg(t, white, server.SignalMessage{Type: "join", RoomCode: created.RoomCode})
	readMsg(t, white) // "joined" for white
	readMsg(t, black) // "joined" for black

	// Black sends an offer; white should receive it.
	sendMsg(t, black, server.SignalMessage{Type: "offer", RoomCode: created.RoomCode})
	got := readMsg(t, white)
	if got.Type != "offer" {
		t.Errorf("white debería recibir 'offer', got '%s'", got.Type)
	}
}
