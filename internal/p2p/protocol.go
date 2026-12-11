package p2p

import "encoding/json"

// MsgType identifies the kind of game DataChannel message.
type MsgType string

const (
	MsgGameConfig MsgType = "game_config" // sent by Black after WebRTC connects
	MsgMove       MsgType = "move"        // place stone
	MsgPass       MsgType = "pass"        // pass turn
	MsgResign     MsgType = "resign"      // resign game
)

// GameMessage is the envelope sent over the WebRTC DataChannel.
// All fields are optional depending on Type.
type GameMessage struct {
	Type MsgType `json:"type"`

	// MsgMove
	X int `json:"x,omitempty"`
	Y int `json:"y,omitempty"`

	// MsgPass: the dead-stone scorer the sender has loaded ("" = heuristic
	// only). The network is used at the end only if both final passes name
	// the same scorer, so both clients always pick the same method.
	Scorer string `json:"scorer,omitempty"`

	// MsgGameConfig
	BoardSize int     `json:"board_size,omitempty"`
	Komi      float64 `json:"komi,omitempty"`
	Superko   bool    `json:"superko,omitempty"`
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
// Move coordinates are only checked for sign here; the board rejects points
// beyond its size.
func (m GameMessage) Valid() bool {
	switch m.Type {
	case MsgMove:
		return m.X >= 0 && m.Y >= 0
	case MsgGameConfig:
		return m.BoardSize == 9 || m.BoardSize == 13 || m.BoardSize == 19
	case MsgPass, MsgResign:
		return true
	default:
		return false
	}
}
