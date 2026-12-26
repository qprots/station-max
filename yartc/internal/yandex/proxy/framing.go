package proxy

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
)

// framedConn uses EOF records because smux FINs can discard unread data.
type framedConn struct {
	net.Conn
	readMu, writeMu   sync.Mutex
	pending           []byte
	readEOF, writeEOF bool
}

func (c *framedConn) Read(b []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	if len(b) == 0 {
		return 0, nil
	}
	if c.readEOF {
		return 0, io.EOF
	}
	if len(c.pending) == 0 {
		var h [2]byte
		if _, err := io.ReadFull(c.Conn, h[:]); err != nil {
			return 0, err
		}
		n := int(binary.BigEndian.Uint16(h[:]))
		if n == 0 {
			c.readEOF = true
			return 0, io.EOF
		}
		if n > 16384 {
			return 0, errors.New("invalid tunnel data record length")
		}
		c.pending = make([]byte, n)
		if _, err := io.ReadFull(c.Conn, c.pending); err != nil {
			return 0, err
		}
	}
	n := copy(b, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

func (c *framedConn) Write(b []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.writeEOF {
		return 0, io.ErrClosedPipe
	}
	total := 0
	for len(b) > 0 {
		n := min(len(b), 8192)
		var h [2]byte
		binary.BigEndian.PutUint16(h[:], uint16(n))
		packet := make([]byte, 2+n)
		copy(packet, h[:])
		copy(packet[2:], b[:n])
		if err := writeAll(c.Conn, packet); err != nil {
			return total, err
		}
		b = b[n:]
		total += n
	}
	return total, nil
}

func (c *framedConn) CloseWrite() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.writeEOF {
		return nil
	}
	c.writeEOF = true
	return writeAll(c.Conn, []byte{0, 0})
}
