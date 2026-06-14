package websocket

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	ContinuationMessage = MessageType(0)
	TextMessage         = MessageType(1)
	BinaryMessage       = MessageType(2)
	CloseMessage        = MessageType(8)
	PingMessage         = MessageType(9)
	PongMessage         = MessageType(10)
)

const websocketGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

type MessageType byte

var (
	ErrHandshakeFailed     = errors.New("websocket handshake failed")
	ErrInvalidFrame        = errors.New("invalid websocket frame")
	ErrInvalidMask         = errors.New("client websocket frame must be masked")
	ErrUnsupportedVersion  = errors.New("unsupported websocket version")
	ErrUnsupportedMessage  = errors.New("unsupported websocket message")
	ErrConnectionClosed    = errors.New("websocket connection closed")
	ErrHijackerUnavailable = errors.New("response writer does not support hijacking")
)

type Conn struct {
	netConn   net.Conn
	reader    *bufio.Reader
	writer    *bufio.Writer
	writeMu   sync.Mutex
	closed    atomic.Bool
	closeOnce sync.Once
}

func Upgrade(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, ErrHandshakeFailed
	}
	if !headerContainsToken(r.Header, "Connection", "upgrade") {
		return nil, ErrHandshakeFailed
	}
	if !strings.EqualFold(r.Header.Get("Sec-WebSocket-Version"), "13") {
		return nil, ErrUnsupportedVersion
	}

	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		return nil, ErrHandshakeFailed
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		return nil, ErrHijackerUnavailable
	}

	netConn, rw, err := hijacker.Hijack()
	if err != nil {
		return nil, err
	}

	acceptKey := computeAcceptKey(key)
	if _, err := fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\n"); err != nil {
		_ = netConn.Close()
		return nil, err
	}
	if _, err := fmt.Fprintf(rw, "Upgrade: websocket\r\n"); err != nil {
		_ = netConn.Close()
		return nil, err
	}
	if _, err := fmt.Fprintf(rw, "Connection: Upgrade\r\n"); err != nil {
		_ = netConn.Close()
		return nil, err
	}
	if _, err := fmt.Fprintf(rw, "Sec-WebSocket-Accept: %s\r\n\r\n", acceptKey); err != nil {
		_ = netConn.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		_ = netConn.Close()
		return nil, err
	}

	return &Conn{
		netConn: netConn,
		reader:  rw.Reader,
		writer:  rw.Writer,
	}, nil
}

func (c *Conn) ReadMessage() (MessageType, []byte, error) {
	if c.closed.Load() {
		return 0, nil, ErrConnectionClosed
	}

	var messageType MessageType
	var payload []byte

	for {
		fin, opcode, framePayload, err := c.readFrame()
		if err != nil {
			return 0, nil, err
		}

		switch opcode {
		case TextMessage, BinaryMessage:
			messageType = opcode
			payload = append(payload[:0], framePayload...)
			if fin {
				return messageType, payload, nil
			}
		case ContinuationMessage:
			if messageType == 0 {
				return 0, nil, ErrInvalidFrame
			}
			payload = append(payload, framePayload...)
			if fin {
				return messageType, payload, nil
			}
		case PingMessage:
			if err := c.WriteControl(PongMessage, framePayload); err != nil {
				return 0, nil, err
			}
		case PongMessage:
			continue
		case CloseMessage:
			return CloseMessage, framePayload, io.EOF
		default:
			return 0, nil, ErrUnsupportedMessage
		}
	}
}

func (c *Conn) WriteMessage(messageType MessageType, payload []byte) error {
	return c.writeFrame(true, messageType, payload)
}

func (c *Conn) WriteControl(messageType MessageType, payload []byte) error {
	if len(payload) > 125 {
		return ErrInvalidFrame
	}
	return c.writeFrame(true, messageType, payload)
}

func (c *Conn) Close() error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		_ = c.netConn.Close()
	})
	return nil
}

func (c *Conn) SetReadDeadline(deadline time.Time) error {
	return c.netConn.SetReadDeadline(deadline)
}

func (c *Conn) SetWriteDeadline(deadline time.Time) error {
	return c.netConn.SetWriteDeadline(deadline)
}

func (c *Conn) LocalAddr() net.Addr {
	return c.netConn.LocalAddr()
}

func (c *Conn) RemoteAddr() net.Addr {
	return c.netConn.RemoteAddr()
}

func (c *Conn) readFrame() (bool, MessageType, []byte, error) {
	firstByte, err := c.reader.ReadByte()
	if err != nil {
		return false, 0, nil, err
	}

	secondByte, err := c.reader.ReadByte()
	if err != nil {
		return false, 0, nil, err
	}

	fin := firstByte&0x80 != 0
	if firstByte&0x70 != 0 {
		return false, 0, nil, ErrInvalidFrame
	}

	opcode := MessageType(firstByte & 0x0f)
	masked := secondByte&0x80 != 0
	length := int64(secondByte & 0x7f)

	switch length {
	case 126:
		var extended uint16
		if err := binary.Read(c.reader, binary.BigEndian, &extended); err != nil {
			return false, 0, nil, err
		}
		length = int64(extended)
	case 127:
		var extended uint64
		if err := binary.Read(c.reader, binary.BigEndian, &extended); err != nil {
			return false, 0, nil, err
		}
		length = int64(extended)
	}

	if !masked {
		return false, 0, nil, ErrInvalidMask
	}

	var maskKey [4]byte
	if _, err := io.ReadFull(c.reader, maskKey[:]); err != nil {
		return false, 0, nil, err
	}

	if length > int64(int(^uint(0)>>1)) {
		return false, 0, nil, ErrInvalidFrame
	}

	framePayload := make([]byte, int(length))
	if _, err := io.ReadFull(c.reader, framePayload); err != nil {
		return false, 0, nil, err
	}
	for i := range framePayload {
		framePayload[i] ^= maskKey[i%4]
	}

	if opcode >= 0x8 {
		if !fin {
			return false, 0, nil, ErrInvalidFrame
		}
		if length > 125 {
			return false, 0, nil, ErrInvalidFrame
		}
	}

	return fin, opcode, framePayload, nil
}

func (c *Conn) writeFrame(fin bool, messageType MessageType, payload []byte) error {
	if c.closed.Load() {
		return ErrConnectionClosed
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if c.closed.Load() {
		return ErrConnectionClosed
	}

	header := make([]byte, 0, 14)
	firstByte := byte(messageType)
	if fin {
		firstByte |= 0x80
	}
	header = append(header, firstByte)

	length := len(payload)
	switch {
	case length <= 125:
		header = append(header, byte(length))
	case length <= 65535:
		header = append(header, 126)
		var extended [2]byte
		binary.BigEndian.PutUint16(extended[:], uint16(length))
		header = append(header, extended[:]...)
	default:
		header = append(header, 127)
		var extended [8]byte
		binary.BigEndian.PutUint64(extended[:], uint64(length))
		header = append(header, extended[:]...)
	}

	if _, err := c.writer.Write(header); err != nil {
		return err
	}
	if _, err := c.writer.Write(payload); err != nil {
		return err
	}
	return c.writer.Flush()
}

func computeAcceptKey(key string) string {
	sum := sha1.Sum([]byte(key + websocketGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func headerContainsToken(header http.Header, name, token string) bool {
	for _, value := range header.Values(name) {
		for _, candidate := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(candidate), token) {
				return true
			}
		}
	}
	return false
}
