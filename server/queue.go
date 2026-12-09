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

func (s *Server) dequeue(inst *instance, deq [][]byte) ([]byte, bool, error) {
	if inst.queue.Len() == 0 {
		return nil, false, nil
	}
	if err := s.persist(deq); err != nil {
		return nil, false, err
	}
	v, ok := inst.queue.Pop()
	return v, ok, nil
}

func replyPopped(w *bufio.Writer, v []byte, err error) {
	if err != nil {
		resp.WriteError(w, writesDisabled)
		return
	}
	resp.WriteBulk(w, v)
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
		if v, ok, err := s.dequeue(inst, deq); ok || err != nil {
			s.mu.Unlock()
			replyPopped(w, v, err)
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
			v, _, err := s.dequeue(inst, deq)
			s.mu.Unlock()
			replyPopped(w, v, err)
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

func (s *Server) cmdBlease(ctx context.Context, w *bufio.Writer, args [][]byte) {
	//inst := s.lookup(args[1])
}

func leaseNext(inst *instance, deadline int64) (uint64, []byte, bool) {
	v, prio, ok := inst.queue.PopWithPriority()
	if !ok {
		return 0, nil, false
	}
	id := inst.leases.Add(v, prio, deadline)
	return id, v, ok
}

func writeLease(w *bufio.Writer, id uint64, v []byte) {
	resp.WriteArray(w, 2)
	resp.WriteInt(w, int64(id))
	resp.WriteBulk(w, v)
}

func (s *Server) cmdLease(ctx context.Context, w *bufio.Writer, args [][]byte) {
	deadline, ok := readInt(w, args[2], 0)
	if !ok {
		return
	}
	inst := s.lookup(args[1])
	id, v, ok := leaseNext(inst, deadline)
	if !ok {
		resp.WriteBulk(w, nil)
		return
	}
	writeLease(w, id, v)
}

func (s *Server) cmdAck(ctx context.Context, w *bufio.Writer, args [][]byte) {
	id, ok := readInt(w, args[2], 1)
	if !ok {
		return
	}
	inst := s.lookup(args[1])
	resp.WriteBool(w, inst.leases.Ack(uint64(id)))
}
