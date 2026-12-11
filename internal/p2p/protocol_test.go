package p2p

import (
	"testing"
)

func TestEncodeDecode_RoundTrip(t *testing.T) {
	cases := []GameMessage{
		{Type: MsgMove, X: 3, Y: 4},
		{Type: MsgPass},
		{Type: MsgPass, Scorer: "/models/b6c96-ownership.bin"},
		{Type: MsgResign},
		{Type: MsgGameConfig, BoardSize: 9, Komi: 6.5, Superko: true},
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
		{GameMessage{Type: MsgGameConfig, BoardSize: 19}, true},
		{GameMessage{Type: MsgGameConfig, BoardSize: 13}, true},
		{GameMessage{Type: MsgGameConfig, BoardSize: 9}, true},
		{GameMessage{Type: MsgGameConfig, BoardSize: 7}, false},
		{GameMessage{Type: MsgPass}, true},
		{GameMessage{Type: MsgResign}, true},
		{GameMessage{Type: "unknown"}, false},
	}
	for _, tc := range cases {
		got := tc.msg.Valid()
		if got != tc.want {
			t.Errorf("GameMessage{Type:%q, X:%d, Y:%d, BoardSize:%d}.Valid() = %v, want %v",
				tc.msg.Type, tc.msg.X, tc.msg.Y, tc.msg.BoardSize, got, tc.want)
		}
	}
}
