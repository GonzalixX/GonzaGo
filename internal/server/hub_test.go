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
	hub := server.NewHub(nil, false)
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
	// Drain the lobby_update broadcast sent after pairing so it doesn't
	// interfere with tests that wait for a post-game_over lobby_update.
	recvType(t, connA, "lobby_update")
	recvType(t, connB, "lobby_update")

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
