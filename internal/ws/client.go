package ws

import (
	"errors"
	"sync"

	"video-call/internal/room"
	wsconn "video-call/internal/ws/websocket"
)

var (
	ErrSendQueueFull = errors.New("client send queue full")
	ErrClientClosed  = errors.New("client closed")
)

type Client struct {
	ID string

	conn *wsconn.Conn
	send chan []byte
	room *room.Room

	closed    chan struct{}
	closeOnce sync.Once
}

func NewClient(id string, conn *wsconn.Conn) *Client {
	return &Client{
		ID:     id,
		conn:   conn,
		send:   make(chan []byte, 32),
		closed: make(chan struct{}),
	}
}

func (c *Client) ClientID() string {
	return c.ID
}

func (c *Client) Send(message []byte) error {
	select {
	case <-c.closed:
		return ErrClientClosed
	default:
	}

	copyMessage := append([]byte(nil), message...)

	select {
	case c.send <- copyMessage:
		return nil
	case <-c.closed:
		return ErrClientClosed
	default:
		return ErrSendQueueFull
	}
}

func (c *Client) WritePump() error {
	for {
		select {
		case <-c.closed:
			return nil
		case message := <-c.send:
			if err := c.conn.WriteMessage(wsconn.TextMessage, message); err != nil {
				return err
			}
		}
	}
}

func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		close(c.closed)
		_ = c.conn.Close()
	})

	return nil
}

func (c *Client) SetRoom(r *room.Room) {
	c.room = r
}

func (c *Client) Room() *room.Room {
	return c.room
}
