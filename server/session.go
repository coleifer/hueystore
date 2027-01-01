package server

import (
	"bufio"
	"context"
	"net"
	"time"

	"github.com/coleifer/hueystore/resp"
)

type session struct {
	conn   net.Conn
	r      *bufio.Reader
	w      *bufio.Writer
	authed bool
}

func (c *session) read() ([][]byte, error) {
	if c.authed {
		return resp.ReadCommand(c.r)
	}
	return resp.ReadCommandLimit(c.r, 10, 16<<10)
}

func (c *session) watch() (context.Context, func()) {
	// Attempt to read 1 byte from the client connection, and if it disconnects
	// send an event.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := c.r.Peek(1); err != nil {
			cancel()
		}
	}()
	return ctx, func() {
		c.conn.SetReadDeadline(time.Now())
		<-done // ensure watcher exited
		c.conn.SetReadDeadline(time.Time{})
		cancel() // release context if hasn't cancelled
	}
}
