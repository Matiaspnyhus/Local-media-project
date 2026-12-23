// Package castwire reads and writes the messages a Google Cast device
// speaks: four bytes of length, then a small protobuf record.
package castwire

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
)

type Message struct {
	Source, Dest, Namespace string
	Text                    string
}

func str(b []byte, field int, s string) []byte {
	b = append(b, byte(field<<3|2))
	b = binary.AppendUvarint(b, uint64(len(s)))
	return append(b, s...)
}

func Write(w io.Writer, m Message) error {
	b := []byte{0, 0, 0, 0, 1 << 3, 0} // room for the length; version 0
	b = str(b, 2, m.Source)
	b = str(b, 3, m.Dest)
	b = str(b, 4, m.Namespace)
	b = append(b, 5<<3, 0) // the payload is text
	b = str(b, 6, m.Text)
	binary.BigEndian.PutUint32(b, uint32(len(b)-4))
	_, err := w.Write(b)
	return err
}

func Send(w io.Writer, src, dst, ns string, v any) error {
	j, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return Write(w, Message{src, dst, ns, string(j)})
}

var errBad = errors.New("not a Cast message")

func Read(r io.Reader) (m Message, err error) {
	var n [4]byte
	if _, err = io.ReadFull(r, n[:]); err != nil {
		return
	}
	size := binary.BigEndian.Uint32(n[:])
	if size > 64<<10 {
		return m, errBad
	}
	b := make([]byte, size)
	if _, err = io.ReadFull(r, b); err != nil {
		return
	}
	for len(b) > 0 {
		tag, k := binary.Uvarint(b)
		if k <= 0 {
			return m, errBad
		}
		b = b[k:]
		v, k := binary.Uvarint(b)
		if k <= 0 {
			return m, errBad
		}
		b = b[k:]
		if tag&7 == 0 {
			continue
		}
		if tag&7 != 2 || v > uint64(len(b)) {
			return m, errBad
		}
		s := string(b[:v])
		b = b[v:]
		switch tag >> 3 {
		case 2:
			m.Source = s
		case 3:
			m.Dest = s
		case 4:
			m.Namespace = s
		case 6:
			m.Text = s
		}
	}
	return m, nil
}
