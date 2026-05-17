package p2p

import (
	"testing"
)

func TestEncodeDecode_RoundTrip(t *testing.T) {
	cases := []GameMessage{
		{Type: MsgMove, X: 3, Y: 4},
		{Type: MsgPass},
		{Type: MsgResign},
		{Type: MsgGameConfig, BoardSize: 9, Komi: 6.5, Superko: true},
		{Type: MsgDeadMark, X: 7, Y: 2},
		{Type: MsgScoreAccept},
		{Type: MsgScoreReject},
		{Type: MsgChat, Text: "buena jugada"},
		{Type: MsgStateHash, Hash: 0xdeadbeefcafebabe},
	}

	for _, orig := range cases {
		data, err := Encode(orig)
		if err != nil {
			t.Errorf("Encode(%v): %v", orig, err)
			continue
		}
		got, err := Decode(data)
		if err != nil {
			t.Errorf("Decode(%v): %v", orig, err)
			continue
		}
		if got != orig {
			t.Errorf("round-trip mismatch: got %+v, want %+v", got, orig)
		}
	}
}

func TestDecode_InvalidJSON(t *testing.T) {
	_, err := Decode([]byte("not json"))
	if err == nil {
		t.Error("Decode de JSON inválido debe devolver error")
	}
}

func TestGameMessage_Valid(t *testing.T) {
	cases := []struct {
		msg  GameMessage
		want bool
	}{
		{GameMessage{Type: MsgMove, X: 3, Y: 4}, true},
		{GameMessage{Type: MsgMove, X: -1, Y: 0}, false},
		{GameMessage{Type: MsgDeadMark, X: 0, Y: 0}, true},
		{GameMessage{Type: MsgGameConfig, BoardSize: 19}, true},
		{GameMessage{Type: MsgGameConfig, BoardSize: 13}, true},
		{GameMessage{Type: MsgGameConfig, BoardSize: 9}, true},
		{GameMessage{Type: MsgGameConfig, BoardSize: 7}, false},
		{GameMessage{Type: MsgPass}, true},
		{GameMessage{Type: MsgResign}, true},
		{GameMessage{Type: MsgScoreAccept}, true},
		{GameMessage{Type: MsgScoreReject}, true},
		{GameMessage{Type: MsgChat, Text: "hello"}, true},
		{GameMessage{Type: MsgChat, Text: ""}, false},
		{GameMessage{Type: MsgStateHash, Hash: 0}, false},
		{GameMessage{Type: MsgStateHash, Hash: 42}, true},
		{GameMessage{Type: "unknown"}, false},
	}
	for _, tc := range cases {
		got := tc.msg.Valid()
		if got != tc.want {
			t.Errorf("GameMessage{Type:%q, X:%d, Y:%d, BoardSize:%d, Hash:%d, Text:%q}.Valid() = %v, want %v",
				tc.msg.Type, tc.msg.X, tc.msg.Y, tc.msg.BoardSize, tc.msg.Hash, tc.msg.Text, got, tc.want)
		}
	}
}
