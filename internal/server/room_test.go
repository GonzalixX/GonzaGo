package server

import (
	"strings"
	"testing"
)

func TestRoomStore_CreateAndJoin(t *testing.T) {
	rs := NewRoomStore()

	black := &Client{send: make(chan []byte, 8)}
	room := rs.Create(black)

	if room.Code == "" {
		t.Fatal("código de sala vacío")
	}
	if room.Black != black {
		t.Fatal("Black debería ser el creador")
	}
	if room.White != nil {
		t.Fatal("White debería ser nil antes de unirse")
	}

	// Code should be 4 words separated by dashes.
	parts := strings.Split(room.Code, "-")
	if len(parts) != 4 {
		t.Errorf("código debe tener 4 palabras, tiene %d: %s", len(parts), room.Code)
	}

	white := &Client{send: make(chan []byte, 8)}
	joined := rs.Join(room.Code, white)
	if joined == nil {
		t.Fatal("Join debe devolver la sala")
	}
	if joined.White != white {
		t.Fatal("White debería ser el que se unió")
	}
}

func TestRoomStore_JoinFullRoom(t *testing.T) {
	rs := NewRoomStore()
	black := &Client{send: make(chan []byte, 8)}
	room := rs.Create(black)

	white1 := &Client{send: make(chan []byte, 8)}
	rs.Join(room.Code, white1)

	white2 := &Client{send: make(chan []byte, 8)}
	got := rs.Join(room.Code, white2)
	if got != nil {
		t.Error("unirse a sala llena debe devolver nil")
	}
}

func TestRoomStore_JoinNotFound(t *testing.T) {
	rs := NewRoomStore()
	white := &Client{send: make(chan []byte, 8)}
	got := rs.Join("no-existe-sala-aqui", white)
	if got != nil {
		t.Error("sala inexistente debe devolver nil")
	}
}

func TestRoomStore_Remove(t *testing.T) {
	rs := NewRoomStore()
	black := &Client{send: make(chan []byte, 8)}
	room := rs.Create(black)
	rs.Remove(room.Code)

	white := &Client{send: make(chan []byte, 8)}
	got := rs.Join(room.Code, white)
	if got != nil {
		t.Error("sala eliminada no debe ser encontrable")
	}
}

func TestRoomStore_FindByClient(t *testing.T) {
	rs := NewRoomStore()
	black := &Client{send: make(chan []byte, 8)}
	room := rs.Create(black)

	found := rs.FindByClient(black)
	if found == nil || found.Code != room.Code {
		t.Error("FindByClient debe encontrar la sala del cliente")
	}

	stranger := &Client{send: make(chan []byte, 8)}
	if rs.FindByClient(stranger) != nil {
		t.Error("FindByClient debe devolver nil para cliente sin sala")
	}
}

func TestRoomStore_UniqueCodesOnCollision(t *testing.T) {
	// Create many rooms and check that all codes are distinct.
	rs := NewRoomStore()
	codes := make(map[string]bool)
	for i := 0; i < 50; i++ {
		c := &Client{send: make(chan []byte, 8)}
		room := rs.Create(c)
		if codes[room.Code] {
			t.Errorf("código duplicado: %s", room.Code)
		}
		codes[room.Code] = true
	}
}
