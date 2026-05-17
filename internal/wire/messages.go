// Package wire defines the shared message types for the GonzaGo signaling protocol.
package wire

import "encoding/json"

// PlayerInfo is the wire representation of a player sent to lobby clients.
type PlayerInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Message is the signaling protocol envelope exchanged between clients and the hub.
// All fields are optional depending on Type.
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
	// Game result fields — sent by client in game_over.
	WinnerColor string  `json:"winner_color,omitempty"`
	BlackScore  float64 `json:"black_score,omitempty"`
	WhiteScore  float64 `json:"white_score,omitempty"`
	BoardSize   int     `json:"board_size,omitempty"`
	Komi        float64 `json:"komi,omitempty"`
}
