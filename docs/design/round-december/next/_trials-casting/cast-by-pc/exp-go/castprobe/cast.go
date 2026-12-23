package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// The Cast wire format: 4 bytes of length (big end first), then one protobuf
// message with six fields. Fields 1 and 5 are required by the definition and
// must be written although their value is 0.
type message struct{ src, dst, ns, payload string }

const maxFrame = 64 << 10

func (m message) encode() []byte {
	b := make([]byte, 4, 64+len(m.ns)+len(m.payload))
	str := func(field byte, s string) {
		b = append(b, field<<3|2)
		b = binary.AppendUvarint(b, uint64(len(s)))
		b = append(b, s...)
	}
	b = append(b, 1<<3, 0) // protocol_version = CASTV2_1_0
	str(2, m.src)
	str(3, m.dst)
	str(4, m.ns)
	b = append(b, 5<<3, 0) // payload_type = STRING
	str(6, m.payload)
	binary.BigEndian.PutUint32(b, uint32(len(b)-4))
	return b
}

func decode(b []byte) (m message, err error) {
	bad := errors.New("cast: malformed message")
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 {
			return m, bad
		}
		b = b[n:]
		switch tag & 7 {
		case 0:
			if _, n = binary.Uvarint(b); n <= 0 {
				return m, bad
			}
			b = b[n:]
		case 1, 5:
			n = map[uint64]int{1: 8, 5: 4}[tag&7]
			if len(b) < n {
				return m, bad
			}
			b = b[n:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || l > uint64(len(b)-n) {
				return m, bad
			}
			v := string(b[n : n+int(l)])
			b = b[n+int(l):]
			switch tag >> 3 {
			case 2:
				m.src = v
			case 3:
				m.dst = v
			case 4:
				m.ns = v
			case 6:
				m.payload = v
			}
		default:
			return m, bad
		}
	}
	return m, nil
}

func readFrame(r io.Reader) (message, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return message{}, err
	}
	n := binary.BigEndian.Uint32(h[:])
	if n > maxFrame {
		return message{}, fmt.Errorf("cast: frame of %d bytes", n)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return message{}, err
	}
	return decode(b)
}

const (
	nsConn  = "urn:x-cast:com.google.cast.tp.connection"
	nsBeat  = "urn:x-cast:com.google.cast.tp.heartbeat"
	nsRecv  = "urn:x-cast:com.google.cast.receiver"
	nsMedia = "urn:x-cast:com.google.cast.media"
	me      = "sender-0"
	appID   = "CC1AD845" // Google's default media receiver
)

type reply struct {
	Type      string          `json:"type"`
	RequestID int             `json:"requestId"`
	Status    json.RawMessage `json:"status"`
	Reason    string          `json:"reason"`
	Detail    int             `json:"detailedErrorCode"`
}

type conn struct {
	c      net.Conn
	wmu    sync.Mutex
	mu     sync.Mutex
	next   int
	wait   map[int]chan reply
	events chan string
	dead   chan struct{}
	why    error
	once   sync.Once
}

func dial(ctx context.Context, addr string) (*conn, error) {
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: &tls.Config{InsecureSkipVerify: true}}
	c, err := d.DialContext(ctx, "tcp4", addr)
	if err != nil {
		return nil, err
	}
	k := &conn{c: c, wait: map[int]chan reply{}, events: make(chan string, 64), dead: make(chan struct{})}
	go k.read()
	go k.beat()
	k.send("receiver-0", nsConn, map[string]any{"type": "CONNECT"})
	return k, nil
}

func (k *conn) end(err error) { k.once.Do(func() { k.why = err; close(k.dead); k.c.Close() }) }

func (k *conn) send(dst, ns string, v any) {
	p, _ := json.Marshal(v)
	k.wmu.Lock()
	defer k.wmu.Unlock()
	k.c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := k.c.Write(message{me, dst, ns, string(p)}.encode()); err != nil {
		k.end(err)
	}
}

func (k *conn) read() {
	r := bufio.NewReader(k.c)
	for {
		// A TV that says nothing for this long is gone: it asks for a sign
		// of life every five seconds by itself.
		k.c.SetReadDeadline(time.Now().Add(12 * time.Second))
		m, err := readFrame(r)
		if err != nil {
			k.end(err)
			return
		}
		var a reply
		json.Unmarshal([]byte(m.payload), &a)
		if m.ns == nsBeat {
			if a.Type == "PING" {
				k.send(m.src, nsBeat, map[string]any{"type": "PONG"})
			}
			continue
		}
		k.mu.Lock()
		w := k.wait[a.RequestID]
		delete(k.wait, a.RequestID)
		k.mu.Unlock()
		if w != nil && a.RequestID != 0 {
			w <- a
		}
		select {
		case k.events <- fmt.Sprintf("%s %s from %s: %s", a.Type, map[string]string{nsConn: "(connection)", nsRecv: "(receiver)", nsMedia: "(media)"}[m.ns], short(m.src), clip(m.payload, 230)):
		default:
		}
	}
}

func (k *conn) beat() {
	for {
		select {
		case <-k.dead:
			return
		case <-time.After(5 * time.Second):
			k.send("receiver-0", nsBeat, map[string]any{"type": "PING"})
		}
	}
}

// ask sends a request and waits for the answer that carries its number.
func (k *conn) ask(ctx context.Context, dst, ns string, v map[string]any) (reply, error) {
	ch := make(chan reply, 1)
	k.mu.Lock()
	k.next++
	id := k.next
	k.wait[id] = ch
	k.mu.Unlock()
	v["requestId"] = id
	k.send(dst, ns, v)
	select {
	case a := <-ch:
		switch a.Type {
		case "LOAD_FAILED", "LOAD_CANCELLED", "LAUNCH_ERROR", "INVALID_REQUEST", "INVALID_PLAYER_STATE":
			return a, fmt.Errorf("%s %s %d", a.Type, a.Reason, a.Detail)
		}
		return a, nil
	case <-k.dead:
		return reply{}, k.why
	case <-ctx.Done():
		return reply{}, ctx.Err()
	}
}

func short(s string) string {
	if len(s) > 12 {
		return s[:8] + ".."
	}
	return s
}
func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}
