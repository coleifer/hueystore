package server

import (
	"bufio"
	"io"
	"net"
	"testing"
	"time"

	"cl/hueystore/resp"
)

type client struct {
	conn net.Conn
	r    *bufio.Reader
	w    *bufio.Writer
}

func connect(t *testing.T, s *Server) *client {
	t.Helper()
	c, conn := net.Pipe()
	t.Cleanup(func() { c.Close() })
	go s.serveConn(conn)
	return &client{conn: c, r: bufio.NewReader(c), w: bufio.NewWriter(c)}
}

func (c *client) send(t *testing.T, args ...string) {
	t.Helper()
	resp.WriteArray(c.w, len(args))
	for _, a := range args {
		resp.WriteBulk(c.w, []byte(a))
	}
	if err := c.w.Flush(); err != nil {
		t.Fatal(err)
	}
}

func (c *client) expect(t *testing.T, want string) {
	t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	got := make([]byte, len(want))
	if _, err := io.ReadFull(c.r, got); err != nil {
		t.Fatalf("reading reply: %v", err)
	}
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func (c *client) do(t *testing.T, want string, args ...string) {
	t.Helper()
	c.send(t, args...)
	c.expect(t, want)
}
