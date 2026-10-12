package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gonzabobillo/gonzago/internal/server"
	"github.com/gonzabobillo/gonzago/internal/wire"
	"github.com/gorilla/websocket"
)

// newTestHub starts a Hub and returns its test HTTP server.
func newTestHub(t *testing.T) *httptest.Server {
	t.Helper()
	hub := server.NewHub(nil, false)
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

func readMsg(t *testing.T, conn *websocket.Conn) wire.Message {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	var m wire.Message
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	return m
}

func sendMsg(t *testing.T, conn *websocket.Conn, m wire.Message) {
	t.Helper()
	if err := conn.WriteJSON(m); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
}

// recvType drains messages until one with the matching type arrives.
func recvType(t *testing.T, conn *websocket.Conn, msgType string) wire.Message {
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

	sendMsg(t, connA, wire.Message{Type: "register", Name: "Alice"})
	welcomeA := recvType(t, connA, "welcome")
	aliceID := welcomeA.PlayerID

	sendMsg(t, connB, wire.Message{Type: "register", Name: "Bob"})
	welcomeB := recvType(t, connB, "welcome")
	bobID := welcomeB.PlayerID
	recvType(t, connA, "lobby_update") // Alice sees Bob join

	sendMsg(t, connA, wire.Message{Type: "challenge", TargetID: bobID})
	recvType(t, connB, "challenge_received")
	sendMsg(t, connB, wire.Message{Type: "challenge_response", ChallengerID: aliceID, Accept: true})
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
	sendMsg(t, connA, wire.Message{Type: "register", Name: "Alice"})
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
	sendMsg(t, connB, wire.Message{Type: "register", Name: "Bob"})
	recvType(t, connB, "welcome")

	update := recvType(t, connA, "lobby_update")
	if len(update.Players) != 2 {
		t.Errorf("lobby_update: want 2 players, got %d", len(update.Players))
	}
}

func TestChallenge_SendsChallengeReceived(t *testing.T) {
	srv := newTestHub(t)

	connA := dialWS(t, srv)
	sendMsg(t, connA, wire.Message{Type: "register", Name: "Alice"})
	welcomeA := recvType(t, connA, "welcome")
	aliceID := welcomeA.PlayerID

	connB := dialWS(t, srv)
	sendMsg(t, connB, wire.Message{Type: "register", Name: "Bob"})
	welcomeB := recvType(t, connB, "welcome")
	bobID := welcomeB.PlayerID
	recvType(t, connA, "lobby_update")

	sendMsg(t, connA, wire.Message{Type: "challenge", TargetID: bobID})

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
	sendMsg(t, connA, wire.Message{Type: "register", Name: "Alice"})
	welcomeA := recvType(t, connA, "welcome")
	aliceID := welcomeA.PlayerID

	connB := dialWS(t, srv)
	sendMsg(t, connB, wire.Message{Type: "register", Name: "Bob"})
	welcomeB := recvType(t, connB, "welcome")
	bobID := welcomeB.PlayerID
	recvType(t, connA, "lobby_update")

	sendMsg(t, connA, wire.Message{Type: "challenge", TargetID: bobID})
	recvType(t, connB, "challenge_received")
	sendMsg(t, connB, wire.Message{Type: "challenge_response", ChallengerID: aliceID, Accept: true})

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
	sendMsg(t, connA, wire.Message{Type: "register", Name: "Alice"})
	welcomeA := recvType(t, connA, "welcome")
	aliceID := welcomeA.PlayerID

	connB := dialWS(t, srv)
	sendMsg(t, connB, wire.Message{Type: "register", Name: "Bob"})
	welcomeB := recvType(t, connB, "welcome")
	bobID := welcomeB.PlayerID
	recvType(t, connA, "lobby_update")

	sendMsg(t, connA, wire.Message{Type: "challenge", TargetID: bobID})
	recvType(t, connB, "challenge_received")
	sendMsg(t, connB, wire.Message{Type: "challenge_response", ChallengerID: aliceID, Accept: false})

	msg := recvType(t, connA, "challenge_rejected")
	if msg.Name != "Bob" {
		t.Errorf("Name = %s, want Bob", msg.Name)
	}
}

func TestGameOver_ReturnsBothToWaiting(t *testing.T) {
	srv := newTestHub(t)
	connA, _, connB, _ := setupPairedGame(t, srv)

	sendMsg(t, connA, wire.Message{Type: "game_over"})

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

	sendMsg(t, connA, wire.Message{Type: "offer", Payload: json.RawMessage(`"sdp-data"`)})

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

// registerPlayer dials, registers with name and returns the conn and player ID.
func registerPlayer(t *testing.T, srv *httptest.Server, name string) (*websocket.Conn, string) {
	t.Helper()
	conn := dialWS(t, srv)
	sendMsg(t, conn, wire.Message{Type: "register", Name: name})
	return conn, recvType(t, conn, "welcome").PlayerID
}

func TestChallenge_SelfIsRejected(t *testing.T) {
	srv := newTestHub(t)
	connA, aliceID := registerPlayer(t, srv, "Alice")

	sendMsg(t, connA, wire.Message{Type: "challenge", TargetID: aliceID})
	if msg := recvType(t, connA, "error"); msg.ErrorText == "" {
		t.Error("expected an error for a self-challenge")
	}
}

func TestChallenge_PlayingChallengerIsRejected(t *testing.T) {
	srv := newTestHub(t)
	connA, _, _, _ := setupPairedGame(t, srv)
	_, carolID := registerPlayer(t, srv, "Carol")

	sendMsg(t, connA, wire.Message{Type: "challenge", TargetID: carolID})
	recvType(t, connA, "error")
}

// Bob receives two challenges and accepts both: only the first one may start
// a game, otherwise Alice would be left paired with a Bob who plays Carol.
func TestChallengeAccept_SecondAcceptFailsWhilePlaying(t *testing.T) {
	srv := newTestHub(t)
	connA, aliceID := registerPlayer(t, srv, "Alice")
	connB, bobID := registerPlayer(t, srv, "Bob")
	connC, carolID := registerPlayer(t, srv, "Carol")

	sendMsg(t, connA, wire.Message{Type: "challenge", TargetID: bobID})
	recvType(t, connB, "challenge_received")
	sendMsg(t, connC, wire.Message{Type: "challenge", TargetID: bobID})
	recvType(t, connB, "challenge_received")

	sendMsg(t, connB, wire.Message{Type: "challenge_response", ChallengerID: aliceID, Accept: true})
	recvType(t, connA, "game_start")
	recvType(t, connB, "game_start")

	sendMsg(t, connB, wire.Message{Type: "challenge_response", ChallengerID: carolID, Accept: true})
	recvType(t, connB, "error")

	// Carol must not get a game_start; her next messages are lobby updates.
	connC.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	for {
		_, data, err := connC.ReadMessage()
		if err != nil {
			break
		}
		var m wire.Message
		json.Unmarshal(data, &m)
		if m.Type == "game_start" {
			t.Fatal("Carol received game_start although Bob is already playing")
		}
	}
}

func TestRegister_NameIsSanitized(t *testing.T) {
	srv := newTestHub(t)
	conn := dialWS(t, srv)
	sendMsg(t, conn, wire.Message{Type: "register", Name: "  \x07" + strings.Repeat("x", 100) + "  "})
	welcome := recvType(t, conn, "welcome")
	if got := welcome.Players[0].Name; got != strings.Repeat("x", 24) {
		t.Errorf("name = %q, want 24 x's", got)
	}

	conn2 := dialWS(t, srv)
	sendMsg(t, conn2, wire.Message{Type: "register", Name: "   "})
	for _, p := range recvType(t, conn2, "welcome").Players {
		if p.Name == "" {
			t.Error("empty name should default to Player")
		}
	}
}
