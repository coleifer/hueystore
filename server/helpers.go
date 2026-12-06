package server

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/coleifer/hueystore/resp"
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
	inst.queueWaiters.wakeOne()
}

func readInt(w *bufio.Writer, arg []byte, minval int64) (int64, bool) {
	i, err := strconv.ParseInt(string(arg), 10, 64)
	if err != nil || i < minval {
		resp.WriteError(w, fmt.Sprintf("invalid %q (must be >= %d)", arg, minval))
		return 0, false
	}
	return i, true
}

func readLimit(w *bufio.Writer, args [][]byte, i int) (int, bool) {
	if len(args) <= i {
		return 0, true
	}
	limit, ok := readInt(w, args[i], 0)
	return int(limit), ok
}

func readTimeout(w *bufio.Writer, args [][]byte, i int) (<-chan time.Time, func(), bool) {
	if len(args) <= i {
		return nil, func() {}, true
	}
	ms, ok := readInt(w, args[i], 0)
	if !ok {
		return nil, nil, false
	}
	if ms == 0 {
		return nil, func() {}, true
	}
	t := time.NewTimer(time.Duration(ms) * time.Millisecond)
	return t.C, func() { t.Stop() }, true
}

func (inst *instance) keyWaitersFor(key string) *waiters {
	ws, ok := inst.keyWaiters[key]
	if !ok {
		ws = &waiters{}
		inst.keyWaiters[key] = ws
	}
	return ws
}

func (inst *instance) wakeKey(key string) {
	if ws, ok := inst.keyWaiters[key]; ok {
		ws.wakeAll()
		delete(inst.keyWaiters, key)
	}
}

func (inst *instance) unwaitKey(key string, ch chan struct{}) {
	if ws, ok := inst.keyWaiters[key]; ok {
		ws.remove(ch)
		if len(*ws) == 0 {
			delete(inst.keyWaiters, key)
		}
	}
}
