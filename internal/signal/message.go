package signal

import (
	"bytes"
	"encoding/json"
)

type MessageType string

const (
	TypeOffer  MessageType = "offer"
	TypeAnswer MessageType = "answer"
	TypeICE    MessageType = "ice_candidate"
	TypeJoin   MessageType = "join"
	TypeLeave  MessageType = "leave"
)

type Message struct {
	Type    MessageType     `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func NewMessage(messageType MessageType, payload any) (Message, error) {
	message := Message{Type: messageType}
	if payload == nil {
		return message, nil
	}

	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return Message{}, err
	}

	message.Payload = rawPayload
	return message, nil
}

func (m Message) Bytes() ([]byte, error) {
	return json.Marshal(m)
}

func (m Message) DecodePayload(target any) error {
	trimmed := bytes.TrimSpace(m.Payload)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}

	return json.Unmarshal(trimmed, target)
}
