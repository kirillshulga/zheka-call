package ws

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"video-call/internal/room"
	"video-call/internal/signal"
	websocket "video-call/internal/ws/websocket"
)

type Handler struct {
	rooms  *room.Manager
	logger *log.Logger
}

func NewHandler(rooms *room.Manager) *Handler {
	return &Handler{
		rooms:  rooms,
		logger: log.Default(),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	roomID := strings.TrimSpace(r.URL.Query().Get("room"))
	if roomID == "" {
		http.Error(w, "missing room query parameter", http.StatusBadRequest)
		return
	}

	clientID := strings.TrimSpace(r.URL.Query().Get("client"))
	if clientID == "" {
		clientID = generateClientID()
	}

	conn, err := websocket.Upgrade(w, r)
	if err != nil {
		h.logger.Printf("websocket upgrade failed: %v", err)
		return
	}

	client := NewClient(clientID, conn)
	roomInstance := h.rooms.GetOrCreate(roomID)
	client.SetRoom(roomInstance)

	existingPeer, err := roomInstance.Join(client)
	if err != nil {
		h.logger.Printf("room join failed for room %q: %v", roomID, err)
		_ = client.Close()
		return
	}

	defer func() {
		remainingPeer, existed := roomInstance.Leave(client.ClientID())
		if existed && remainingPeer != nil {
			if err := h.sendSignal(remainingPeer, signal.TypeLeave, membershipPayload{
				RoomID:   roomID,
				ClientID: client.ClientID(),
				PeerID:   remainingPeer.ClientID(),
			}); err != nil {
				h.logger.Printf("failed to notify leave in room %q: %v", roomID, err)
			}
		}

		if roomInstance.Empty() {
			h.rooms.Delete(roomID)
		}

		_ = client.Close()
	}()

	go func() {
		if err := client.WritePump(); err != nil && !errors.Is(err, websocket.ErrConnectionClosed) {
			h.logger.Printf("write loop ended for client %q: %v", client.ClientID(), err)
		}
		_ = client.Close()
	}()

	if err := h.sendJoinNotifications(roomID, client, existingPeer); err != nil {
		h.logger.Printf("initial join notification failed for room %q: %v", roomID, err)
		return
	}

	for {
		_, data, err := client.conn.ReadMessage()
		if err != nil {
			return
		}

		var message signal.Message
		if err := json.Unmarshal(data, &message); err != nil {
			h.logger.Printf("invalid signal from client %q in room %q: %v", client.ClientID(), roomID, err)
			return
		}

		switch message.Type {
		case signal.TypeOffer, signal.TypeAnswer, signal.TypeICE:
			peer, ok := roomInstance.Other(client.ClientID())
			if !ok {
				continue
			}

			if err := peer.Send(data); err != nil {
				h.logger.Printf("relay failed in room %q from %q: %v", roomID, client.ClientID(), err)
			}
		case signal.TypeLeave:
			return
		case signal.TypeJoin:
			continue
		default:
			h.logger.Printf("unknown signal type %q from client %q", message.Type, client.ClientID())
		}
	}
}

type membershipPayload struct {
	RoomID   string `json:"roomId"`
	ClientID string `json:"clientId"`
	PeerID   string `json:"peerId,omitempty"`
}

func (h *Handler) sendJoinNotifications(roomID string, client *Client, existingPeer room.Peer) error {
	if existingPeer == nil {
		return h.sendSignal(client, signal.TypeJoin, membershipPayload{
			RoomID:   roomID,
			ClientID: client.ClientID(),
		})
	}

	if err := h.sendSignal(existingPeer, signal.TypeJoin, membershipPayload{
		RoomID:   roomID,
		ClientID: client.ClientID(),
		PeerID:   client.ClientID(),
	}); err != nil {
		return err
	}

	return h.sendSignal(client, signal.TypeJoin, membershipPayload{
		RoomID:   roomID,
		ClientID: client.ClientID(),
		PeerID:   existingPeer.ClientID(),
	})
}

func (h *Handler) sendSignal(peer room.Peer, messageType signal.MessageType, payload any) error {
	message, err := signal.NewMessage(messageType, payload)
	if err != nil {
		return err
	}

	data, err := message.Bytes()
	if err != nil {
		return err
	}

	return peer.Send(data)
}

func generateClientID() string {
	var randomBytes [8]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		return fmt.Sprintf("client-%d", time.Now().UnixNano())
	}

	return "client-" + hex.EncodeToString(randomBytes[:])
}
