package server

import (
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// wordlist for generating memorable 4-word room codes.
var wordlist = []string{
	"alpha", "bravo", "cobra", "delta", "eagle", "foxtrot", "golf", "hotel",
	"india", "juliet", "kilo", "lima", "mike", "ninja", "oscar", "papa",
	"queen", "romeo", "sierra", "tango", "ultra", "victor", "whiskey",
	"xray", "yankee", "zulu", "apple", "brave", "cedar", "dawn", "ember",
	"flame", "grove", "haven", "ivory", "jade", "karma", "lunar", "maple",
	"north", "ocean", "pearl", "quill", "river", "stone", "tower", "umbra",
	"vale", "wolf", "xenon", "yield", "azure", "blaze", "cliff", "drift",
	"elder", "frost", "globe", "haze", "iron", "jewel", "knoll", "lava",
}

// Room holds both WebSocket connections for a game.
type Room struct {
	Code    string
	Black   *Client // creator
	White   *Client // joiner
	Created time.Time
}

// RoomStore manages active rooms with thread-safe access.
type RoomStore struct {
	mu    sync.Mutex
	rooms map[string]*Room
	rng   *rand.Rand
}

// NewRoomStore creates a ready RoomStore.
func NewRoomStore() *RoomStore {
	return &RoomStore{
		rooms: make(map[string]*Room),
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Create allocates a new room with a unique 4-word code and sets the creator as Black.
func (rs *RoomStore) Create(black *Client) *Room {
	rs.mu.Lock()
	defer rs.mu.Unlock()

	var code string
	for {
		code = rs.generateCode()
		if _, exists := rs.rooms[code]; !exists {
			break
		}
	}

	room := &Room{Code: code, Black: black, Created: time.Now()}
	rs.rooms[code] = room
	return room
}

// Join assigns the White player to an existing room and returns it.
// Returns nil if the code doesn't exist or the room is already full.
func (rs *RoomStore) Join(code string, white *Client) *Room {
	rs.mu.Lock()
	defer rs.mu.Unlock()

	room, ok := rs.rooms[code]
	if !ok || room.White != nil {
		return nil
	}
	room.White = white
	return room
}

// Remove deletes a room by code.
func (rs *RoomStore) Remove(code string) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	delete(rs.rooms, code)
}

// FindByClient returns the room that contains the given client (nil if none).
func (rs *RoomStore) FindByClient(c *Client) *Room {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	for _, r := range rs.rooms {
		if r.Black == c || r.White == c {
			return r
		}
	}
	return nil
}

func (rs *RoomStore) generateCode() string {
	n := len(wordlist)
	return fmt.Sprintf("%s-%s-%s-%s",
		wordlist[rs.rng.Intn(n)],
		wordlist[rs.rng.Intn(n)],
		wordlist[rs.rng.Intn(n)],
		wordlist[rs.rng.Intn(n)],
	)
}
