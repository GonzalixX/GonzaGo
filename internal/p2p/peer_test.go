package p2p

import (
	"testing"
	"time"
)

// TestPeer_LoopbackDataChannel performs a full WebRTC offer/answer handshake
// between two in-process Peer instances (no STUN required for loopback).
// Verifies that the DataChannel opens and can exchange GameMessages.
func TestPeer_LoopbackDataChannel(t *testing.T) {
	black, err := NewPeer(nil)
	if err != nil {
		t.Fatalf("NewPeer (black): %v", err)
	}
	defer black.Close()

	white, err := NewPeer(nil)
	if err != nil {
		t.Fatalf("NewPeer (white): %v", err)
	}
	defer white.Close()

	// Black creates offer.
	offerSDP, err := black.CreateOffer()
	if err != nil {
		t.Fatalf("CreateOffer: %v", err)
	}

	// White handles offer, produces answer.
	answerSDP, err := white.HandleOffer(offerSDP)
	if err != nil {
		t.Fatalf("HandleOffer: %v", err)
	}

	// Black applies answer.
	if err := black.HandleAnswer(answerSDP); err != nil {
		t.Fatalf("HandleAnswer: %v", err)
	}

	// Exchange ICE candidates (trickle ICE via goroutines).
	go func() {
		for cand := range black.IceCand {
			white.AddICECandidate(cand)
		}
	}()
	go func() {
		for cand := range white.IceCand {
			black.AddICECandidate(cand)
		}
	}()

	// Wait for both DataChannels to open.
	timeout := time.After(10 * time.Second)
	for _, peer := range []*Peer{black, white} {
		select {
		case <-peer.Ready():
		case <-timeout:
			t.Fatal("tiempo agotado esperando DataChannel")
		}
	}

	// Black sends a move; white should receive it.
	want := GameMessage{Type: MsgMove, X: 4, Y: 4}
	if err := black.Send(want); err != nil {
		t.Fatalf("Send: %v", err)
	}

	select {
	case got := <-white.Recv():
		if got != want {
			t.Errorf("recibido %+v, esperado %+v", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("tiempo agotado esperando mensaje en white")
	}

	// White replies with a game config.
	cfg := GameMessage{Type: MsgGameConfig, BoardSize: 9, Komi: 6.5}
	if err := white.Send(cfg); err != nil {
		t.Fatalf("Send (white): %v", err)
	}

	select {
	case got := <-black.Recv():
		if got != cfg {
			t.Errorf("recibido %+v, esperado %+v", got, cfg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("tiempo agotado esperando mensaje en black")
	}
}
