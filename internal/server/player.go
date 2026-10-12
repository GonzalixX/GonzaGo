package server

import (
	"sync"

	"github.com/gonzabobillo/gonzago/internal/wire"
)

type PlayerStatus = string

const (
	StatusWaiting PlayerStatus = "waiting"
	StatusPlaying PlayerStatus = "playing"
)

// Player holds server-side state for a connected player.
type Player struct {
	ID        string
	Name      string
	Status    PlayerStatus
	Client    *Client
	PartnerID string
	UserID    string // from Neon Auth JWT; empty if auth not configured
	Role      string // "black", "white", or "" when waiting
}

type playerStore struct {
	mu       sync.RWMutex
	players  map[string]*Player
	byClient map[*Client]*Player
}

func newPlayerStore() *playerStore {
	return &playerStore{
		players:  make(map[string]*Player),
		byClient: make(map[*Client]*Player),
	}
}

func (s *playerStore) add(p *Player) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.players[p.ID] = p
	s.byClient[p.Client] = p
}

func (s *playerStore) get(id string) *Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.players[id]
}

func (s *playerStore) getByClient(c *Client) *Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byClient[c]
}

// partnerID returns the PartnerID of the player with the given id, under lock.
// Returns "" if the player does not exist or has no partner.
func (s *playerStore) partnerID(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if p, ok := s.players[id]; ok {
		return p.PartnerID
	}
	return ""
}

func (s *playerStore) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.players[id]; ok {
		delete(s.byClient, p.Client)
		delete(s.players, id)
	}
}

func (s *playerStore) list() []wire.PlayerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]wire.PlayerInfo, 0, len(s.players))
	for _, p := range s.players {
		out = append(out, wire.PlayerInfo{ID: p.ID, Name: p.Name, Status: p.Status})
	}
	return out
}

func (s *playerStore) all() []*Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Player, 0, len(s.players))
	for _, p := range s.players {
		out = append(out, p)
	}
	return out
}

func (s *playerStore) snapshot() (infos []wire.PlayerInfo, players []*Player) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	infos = make([]wire.PlayerInfo, 0, len(s.players))
	players = make([]*Player, 0, len(s.players))
	for _, p := range s.players {
		infos = append(infos, wire.PlayerInfo{ID: p.ID, Name: p.Name, Status: p.Status})
		players = append(players, p)
	}
	return
}

// isWaiting reports whether the player is connected and in the lobby.
func (s *playerStore) isWaiting(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.players[id]
	return ok && p.Status == StatusWaiting
}

// pairIfWaiting atomically marks both players as playing if both are still
// connected and waiting. aID (challenger) is black, bID (challenged) is white.
// Returns false (and changes nothing) otherwise, e.g. when one of them already
// accepted another challenge.
func (s *playerStore) pairIfWaiting(aID, bID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, okA := s.players[aID]
	b, okB := s.players[bID]
	if !okA || !okB || aID == bID || a.Status != StatusWaiting || b.Status != StatusWaiting {
		return false
	}
	a.Status, a.PartnerID, a.Role = StatusPlaying, bID, "black"
	b.Status, b.PartnerID, b.Role = StatusPlaying, aID, "white"
	return true
}

// unpairIfPlaying atomically checks the player is playing and unpairing both players.
// Returns (role, userID, partnerUserID) if the player was playing, or ("","","") if already waiting.
// Use this in handleGameOver to prevent duplicate game records.
func (s *playerStore) unpairIfPlaying(id string) (role, userID, partnerUserID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[id]
	if !ok || p.Status != StatusPlaying {
		return "", "", ""
	}
	role = p.Role
	userID = p.UserID
	partnerID := p.PartnerID

	p.Status = StatusWaiting
	p.PartnerID = ""
	p.Role = ""

	if partner, ok2 := s.players[partnerID]; ok2 {
		partnerUserID = partner.UserID
		partner.Status = StatusWaiting
		partner.PartnerID = ""
		partner.Role = ""
	}
	return role, userID, partnerUserID
}

// unpair marks both partners as waiting. Idempotent.
func (s *playerStore) unpair(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.players[id]
	if !ok {
		return
	}
	partnerID := p.PartnerID
	p.Status = StatusWaiting
	p.PartnerID = ""
	p.Role = ""
	if partnerID != "" {
		if partner, ok2 := s.players[partnerID]; ok2 {
			partner.Status = StatusWaiting
			partner.PartnerID = ""
			partner.Role = ""
		}
	}
}
