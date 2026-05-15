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
