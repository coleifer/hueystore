package server

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/coleifer/hueystore/resp"
)

func (s *Server) cmdEnq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	priority, err := strconv.ParseFloat(string(args[2]), 64)
	if err != nil || math.IsNaN(priority) {
		resp.WriteError(w, fmt.Sprintf("invalid priority %q", args[2]))
		return
	}
	inst := s.lookup(args[1])
	inst.pushAndWake(args[3], priority)
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdDeq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _ := inst.queue.Pop()
	resp.WriteBulk(w, v)
}

func (s *Server) cmdBdeq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	timeout, stop, ok := readTimeout(w, args, 2)
	if !ok {
		return
	}
	defer stop()
	deq := [][]byte{[]byte("DEQ"), args[1]}

	for {
		s.mu.Lock()
		inst := s.lookup(args[1])
		if v, ok := inst.queue.Pop(); ok {
			s.persist(deq)
			s.mu.Unlock()
			resp.WriteBulk(w, v)
			return
		}
		evt := inst.queueWaiters.add()
		s.mu.Unlock()

		select {
		case <-evt:
			// woke up, try again.
		case <-timeout:
			s.mu.Lock()
			inst.queueWaiters.remove(evt)
			v, ok := inst.queue.Pop()
			if ok {
				s.persist(deq)
			}
			s.mu.Unlock()
			resp.WriteBulk(w, v)
			return
		case <-ctx.Done():
			s.mu.Lock()
			if !inst.queueWaiters.remove(evt) {
				inst.queueWaiters.wakeOne()
			}
			s.mu.Unlock()
			return
		}
	}
}

func (s *Server) cmdQlen(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteInt(w, int64(inst.queue.Len()))
}

func (s *Server) cmdQitems(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	if n, ok := readLimit(w, args, 2); ok {
		resp.WriteBulks(w, inst.queue.Peek(n))
	}
}

func (s *Server) cmdQflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.queue.Flush()
	resp.WriteSimple(w, "OK")
}
