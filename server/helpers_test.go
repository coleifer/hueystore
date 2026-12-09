package server

import (
	"bufio"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/coleifer/hueystore/resp"
)

type client struct {
	conn net.Conn
	r    *bufio.Reader
	w    *bufio.Writer
}

func newServer(t *testing.T) *Server {
	t.Helper()
	s, err := New(Config{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newServerAt(t *testing.T, dir string) *Server {
	t.Helper()
	s, err := New(Config{Logger: slog.New(slog.DiscardHandler), Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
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

func (c *client) read(t *testing.T, n int) string {
	t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	got := make([]byte, n)
	if _, err := io.ReadFull(c.r, got); err != nil {
		t.Fatalf("reading reply: %v (got %q)", err, got[:n])
	}
	return string(got)
}

func (c *client) expect(t *testing.T, want string, args ...string) {
	t.Helper()
	if got := c.read(t, len(want)); got != want {
		t.Fatalf("%q: got %q, want %q", args, got, want)
	}
}

func (c *client) do(t *testing.T, want string, args ...string) {
	t.Helper()
	c.send(t, args...)
	if got := c.read(t, len(want)); got != want {
		t.Fatalf("%q: got %q, want %q", args, got, want)
	}
}

type step struct {
	args []string
	want string
}

func runScript(t *testing.T, script []step) {
	t.Helper()
	runScriptOn(t, newServer(t), script)
}

func runScriptOn(t *testing.T, s *Server, script []step) {
	t.Helper()
	c := connect(t, s)
	for _, st := range script {
		c.do(t, st.want, st.args...)
	}
}
