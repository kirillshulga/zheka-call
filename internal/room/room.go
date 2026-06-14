package room

import (
	"errors"
	"sync"
)

var ErrRoomFull = errors.New("room is full")

type Peer interface {
	ClientID() string
	Send([]byte) error
	Close() error
}

type Room struct {
	ID      string
	clients [2]Peer
	mu      sync.Mutex
}

func New(id string) *Room {
	return &Room{ID: id}
}

func (r *Room) Join(client Peer) (Peer, error) {
	if client == nil || client.ClientID() == "" {
		return nil, errors.New("invalid client")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for index, existing := range r.clients {
		if existing != nil && existing.ClientID() == client.ClientID() {
			r.clients[index] = client
			return r.otherLocked(client.ClientID()), nil
		}
	}

	for index, existing := range r.clients {
		if existing == nil {
			r.clients[index] = client
			return r.otherLocked(client.ClientID()), nil
		}
	}

	return nil, ErrRoomFull
}

func (r *Room) Leave(clientID string) (Peer, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for index, existing := range r.clients {
		if existing != nil && existing.ClientID() == clientID {
			r.clients[index] = nil
			return r.otherLocked(clientID), true
		}
	}

	return nil, false
}

func (r *Room) Other(clientID string) (Peer, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	other := r.otherLocked(clientID)
	return other, other != nil
}

func (r *Room) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	count := 0
	for _, client := range r.clients {
		if client != nil {
			count++
		}
	}
	return count
}

func (r *Room) Empty() bool {
	return r.Count() == 0
}

func (r *Room) Full() bool {
	return r.Count() == len(r.clients)
}

func (r *Room) Clients() []Peer {
	r.mu.Lock()
	defer r.mu.Unlock()

	clients := make([]Peer, 0, len(r.clients))
	for _, client := range r.clients {
		if client != nil {
			clients = append(clients, client)
		}
	}
	return clients
}

func (r *Room) otherLocked(clientID string) Peer {
	for _, client := range r.clients {
		if client != nil && client.ClientID() != clientID {
			return client
		}
	}
	return nil
}
