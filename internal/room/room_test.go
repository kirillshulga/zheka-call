package room

import "testing"

type testPeer struct {
	id      string
	sent    [][]byte
	closed  bool
	sendErr error
}

func (p *testPeer) ClientID() string { return p.id }

func (p *testPeer) Send(message []byte) error {
	if p.sendErr != nil {
		return p.sendErr
	}

	p.sent = append(p.sent, append([]byte(nil), message...))
	return nil
}

func (p *testPeer) Close() error {
	p.closed = true
	return nil
}

func TestRoomJoinLeave(t *testing.T) {
	room := New("demo")
	first := &testPeer{id: "first"}
	second := &testPeer{id: "second"}
	third := &testPeer{id: "third"}

	other, err := room.Join(first)
	if err != nil {
		t.Fatalf("join first: %v", err)
	}
	if other != nil {
		t.Fatalf("expected no peer on first join, got %#v", other)
	}

	other, err = room.Join(second)
	if err != nil {
		t.Fatalf("join second: %v", err)
	}
	if other != first {
		t.Fatalf("expected first peer as other, got %#v", other)
	}
	if !room.Full() {
		t.Fatalf("expected room to be full")
	}

	if _, err := room.Join(third); err != ErrRoomFull {
		t.Fatalf("expected room full error, got %v", err)
	}

	remaining, ok := room.Leave("first")
	if !ok {
		t.Fatalf("expected first peer to be removed")
	}
	if remaining != second {
		t.Fatalf("expected second peer to remain, got %#v", remaining)
	}

	remaining, ok = room.Leave("second")
	if !ok {
		t.Fatalf("expected second peer to be removed")
	}
	if remaining != nil {
		t.Fatalf("expected room to be empty, got %#v", remaining)
	}
	if !room.Empty() {
		t.Fatalf("expected room to be empty after removing both peers")
	}
}
