package transport

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// maxFrameSize borne la taille d'une trame (8 Mo).
const maxFrameSize = 8 << 20

type Transport interface {
	Send(ctx context.Context, data []byte) error
	Receive(ctx context.Context) ([]byte, error)
	Close() error
}

type TCPTransport struct {
	conn   net.Conn
	reader *bufio.Reader
	mu     sync.Mutex
}

func NewTCPTransport(addr string, tlsConfig *tls.Config) (*TCPTransport, error) {
	var conn net.Conn
	var err error
	if tlsConfig != nil {
		conn, err = tls.Dial("tcp", addr, tlsConfig)
	} else {
		conn, err = net.Dial("tcp", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("tcp dial: %w", err)
	}
	return &TCPTransport{conn: conn, reader: bufio.NewReader(conn)}, nil
}

// Framing TCP : longueur sur 4 octets big-endian + trame brute.
// Compatible JSON et protobuf (le binaire peut contenir 0x0A).
func (t *TCPTransport) Send(ctx context.Context, data []byte) error {
	if len(data) > maxFrameSize {
		return fmt.Errorf("tcp send: frame too large (%d bytes)", len(data))
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	_ = t.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(data)))
	if _, err := t.conn.Write(hdr[:]); err != nil {
		return err
	}
	_, err := t.conn.Write(data)
	return err
}

func (t *TCPTransport) Receive(ctx context.Context) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(t.reader, hdr[:]); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(hdr[:])
	if size > maxFrameSize {
		return nil, fmt.Errorf("tcp receive: frame too large (%d bytes)", size)
	}
	frame := make([]byte, size)
	if _, err := io.ReadFull(t.reader, frame); err != nil {
		return nil, err
	}
	return frame, nil
}

func (t *TCPTransport) Close() error {
	return t.conn.Close()
}

type WSTransport struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func NewWSTransport(addr string, tlsConfig *tls.Config, token string) (*WSTransport, error) {
	dialer := websocket.Dialer{
		TLSClientConfig:  tlsConfig,
		HandshakeTimeout: 10 * time.Second,
	}
	header := http.Header{}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	conn, _, err := dialer.Dial(addr, header)
	if err != nil {
		return nil, fmt.Errorf("ws dial: %w", err)
	}
	return &WSTransport{conn: conn}, nil
}

func (t *WSTransport) Send(ctx context.Context, data []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.conn.WriteMessage(websocket.BinaryMessage, data)
}

func (t *WSTransport) Receive(ctx context.Context) ([]byte, error) {
	_, data, err := t.conn.ReadMessage()
	return data, err
}

func (t *WSTransport) Close() error {
	return t.conn.Close()
}

type HTTPTransport struct {
	url    string
	client *http.Client
	token  string
}

func NewHTTPTransport(url, token string, tlsConfig *tls.Config) *HTTPTransport {
	return &HTTPTransport{
		url:   url,
		token: token,
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: tlsConfig,
			},
		},
	}
}

func (t *HTTPTransport) Send(ctx context.Context, data []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url+"/api/v1/messages", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+t.token)
	req.Header.Set("Content-Type", "application/json")
	req.Body = io.NopCloser(bytes.NewReader(data))
	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http send: status %d", resp.StatusCode)
	}
	return nil
}

func (t *HTTPTransport) Receive(ctx context.Context) ([]byte, error) {
	return nil, fmt.Errorf("HTTP transport is send-only; use polling or WebSocket for bidirectional")
}

func (t *HTTPTransport) Close() error {
	return nil
}
