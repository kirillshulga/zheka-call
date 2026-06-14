package signal

import "testing"

func TestNewMessage(t *testing.T) {
	message, err := NewMessage(TypeOffer, map[string]string{"sdp": "offer"})
	if err != nil {
		t.Fatalf("new message: %v", err)
	}

	data, err := message.Bytes()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var payload struct {
		SDP string `json:"sdp"`
	}
	if err := message.DecodePayload(&payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.SDP != "offer" {
		t.Fatalf("unexpected payload: %#v", payload)
	}

	if len(data) == 0 {
		t.Fatalf("expected marshaled message bytes")
	}
}
