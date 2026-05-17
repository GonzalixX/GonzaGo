package p2p

import "encoding/json"

// MsgType identifies the kind of game DataChannel message.
type MsgType string

const (
	MsgGameConfig   MsgType = "game_config"   // sent by Black after WebRTC connects
	MsgMove         MsgType = "move"           // place stone
	MsgPass         MsgType = "pass"           // pass turn
	MsgResign       MsgType = "resign"         // resign game
	MsgDeadMark     MsgType = "dead_mark"      // toggle dead stone
	MsgScoreAccept  MsgType = "score_accept"   // accept scoring
	MsgScoreReject  MsgType = "score_reject"   // reject scoring, return to play
	MsgChat         MsgType = "chat"           // optional chat
	MsgStateHash    MsgType = "state_hash"     // periodic sync check
)

// GameMessage is the envelope sent over the WebRTC DataChannel.
// All fields are optional depending on Type.
type GameMessage struct {
	Type MsgType `json:"type"`

	// MsgMove, MsgDeadMark
	X int `json:"x,omitempty"`
	Y int `json:"y,omitempty"`

	// MsgGameConfig
	BoardSize int     `json:"board_size,omitempty"`
	Komi      float64 `json:"komi,omitempty"`
	Superko   bool    `json:"superko,omitempty"`

	// MsgStateHash
	Hash uint64 `json:"hash,omitempty"`

	// MsgChat
	Text string `json:"text,omitempty"`
}

// Encode marshals a GameMessage to JSON bytes.
func Encode(m GameMessage) ([]byte, error) {
	return json.Marshal(m)
}

// Decode parses JSON bytes into a GameMessage.
func Decode(data []byte) (GameMessage, error) {
	var m GameMessage
	err := json.Unmarshal(data, &m)
	return m, err
}

// Valid reports whether the message has the required fields for its type.
func (m GameMessage) Valid() bool {
	switch m.Type {
	case MsgMove, MsgDeadMark:
		return m.X >= 0 && m.Y >= 0
	case MsgGameConfig:
		return m.BoardSize == 9 || m.BoardSize == 13 || m.BoardSize == 19
	case MsgPass, MsgResign, MsgScoreAccept, MsgScoreReject:
		return true
	case MsgStateHash:
		return m.Hash != 0
	case MsgChat:
		return len(m.Text) > 0 && len(m.Text) <= 1000
	default:
		return false
	}
}
