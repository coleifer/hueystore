package server

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"cl/hueystore/resp"
)

type session struct {
	conn net.Conn
	r    *bufio.Reader
	w    *bufio.Writer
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

func (inst *instance) pushAndWake(value []byte, priority float64) {
	inst.queue.Push(value, priority)
	inst.wakeOne()
}

func (inst *instance) wakeOne() {
	if len(inst.waiters) > 0 {
		close(inst.waiters[0])
		inst.waiters = inst.waiters[1:]
	}
}

func readInt(w *bufio.Writer, arg []byte, minval int64) (int64, bool) {
	i, err := strconv.ParseInt(string(arg), 10, 64)
	if err != nil || i < minval {
		resp.WriteError(w, fmt.Sprintf("invalid %q (must be >= %d)", arg, minval))
		return 0, false
	}
	return i, true
}
