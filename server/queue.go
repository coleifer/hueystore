package server

import (
	"bufio"
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/coleifer/hueystore/resp"
	"github.com/coleifer/hueystore/store"
)

func (s *Server) cmdEnq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	priority, ok := readFloat(w, args[2])
	if !ok {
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
	v, _, err := s.dequeue(inst, args)
	replyPopped(w, v, err)
}

func (s *Server) cmdBdeq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	deq := [][]byte{[]byte("DEQ"), args[1]}
	s.blockingTake(ctx, w, args, func(inst *instance) bool {
		v, ok, err := s.dequeue(inst, deq)
		if !ok && err == nil {
			return false // queue empty, keep waiting.
		}
		replyPopped(w, v, err)
		return true
	})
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
	lease, ok := readOptional(w, args, 3)
	if !ok {
		return
	}
	leaseTimeout := s.leaseTimeout
	if lease > 0 {
		leaseTimeout = time.Duration(lease) * time.Millisecond
	}

	s.blockingTake(ctx, w, args, func(inst *instance) bool {
		if inst.queue.Len() == 0 {
			return false
		}
		deadline := time.Now().Add(leaseTimeout).UnixMilli()
		cmd := [][]byte{
			[]byte("LEASE"),
			args[1],
			[]byte(strconv.FormatInt(deadline, 10))}
		if err := s.persist(cmd); err != nil {
			resp.WriteError(w, writesDisabled)
			return true
		}
		id, v, _ := leaseNext(inst, deadline)
		writeLease(w, id, v)
		return true
	})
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
	ok = inst.leases.Ack(uint64(id))
	if !ok {
		_, ok = inst.takeDead(uint64(id))
	}
	resp.WriteBool(w, ok)
}

// takeDead removes a lease from the dead-letter queue and returns it.
func (inst *instance) takeDead(id uint64) (store.Lease, bool) {
	for idx, l := range inst.dlq {
		if l.ID == id {
			inst.dlq = slices.Delete(inst.dlq, idx, idx+1)
			return l, true
		}
	}
	return store.Lease{}, false
}

func (s *Server) cmdDlq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	id, ok := readInt(w, args[2], 1)
	if !ok {
		return
	}
	inst := s.lookup(args[1])
	lease, ok := inst.leases.Take(uint64(id))
	if ok {
		inst.dlq = append(inst.dlq, lease)
	}
	resp.WriteBool(w, ok)
}

func (s *Server) cmdDlqlen(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteInt(w, int64(len(inst.dlq)))
}

func (s *Server) cmdDlqitems(ctx context.Context, w *bufio.Writer, args [][]byte) {
	n, ok := readLimit(w, args, 2)
	if !ok {
		return
	}
	withIDs, ok := readOptional(w, args, 3)
	if !ok {
		return
	}

	inst := s.lookup(args[1])
	if n == 0 || n > len(inst.dlq) {
		n = len(inst.dlq)
	}
	size := n
	if withIDs != 0 {
		size = 2 * n
	}
	resp.WriteArray(w, size)
	for _, lease := range inst.dlq[:n] {
		if withIDs != 0 {
			resp.WriteInt(w, int64(lease.ID))
		}
		resp.WriteBulk(w, lease.Value)
	}
}

func (s *Server) cmdDlqrequeue(ctx context.Context, w *bufio.Writer, args [][]byte) {
	n, ok := readLimit(w, args, 2)
	if !ok {
		return
	}

	inst := s.lookup(args[1])
	if len(args) > 3 {
		id, ok := readInt(w, args[3], 1)
		if !ok {
			return
		}
		lease, ok := inst.takeDead(uint64(id))
		if ok {
			inst.pushAndWake(lease.Value, lease.Priority)
		}
		resp.WriteBool(w, ok)
		return
	}
	if n == 0 || n > len(inst.dlq) {
		n = len(inst.dlq)
	}
	for _, lease := range inst.dlq[:n] {
		inst.pushAndWake(lease.Value, lease.Priority)
	}
	inst.dlq = slices.Delete(inst.dlq, 0, n)
	resp.WriteInt(w, int64(n))
}

func (s *Server) cmdDlqflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.dlq = nil
	resp.WriteSimple(w, "OK")
}

func readLease(w *bufio.Writer, args [][]byte) (store.Lease, bool) {
	id, ok := readInt(w, args[2], 1)
	if !ok {
		return store.Lease{}, false
	}
	priority, ok := readFloat(w, args[4])
	if !ok {
		return store.Lease{}, false
	}
	deadline, ok := readOptional(w, args, 5)
	if !ok {
		return store.Lease{}, false
	}
	lease := store.Lease{ID: uint64(id), Value: args[3], Priority: priority, Deadline: deadline}
	return lease, true
}

func (s *Server) cmdDlqadd(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	lease, ok := readLease(w, args)
	if !ok {
		return
	}
	inst.dlq = append(inst.dlq, lease)
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdLeaseadd(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	lease, ok := readLease(w, args)
	if !ok {
		return
	}
	id := inst.leases.Restore(lease)
	resp.WriteInt(w, int64(id))
}

func (s *Server) cmdLeaseitems(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	n, ok := readLimit(w, args, 2)
	if !ok {
		return
	}
	leases := inst.leases.All()
	if n > 0 && n < len(leases) {
		leases = leases[:n]
	}
	resp.WriteArray(w, len(leases)*3)
	for _, lease := range leases {
		resp.WriteInt(w, int64(lease.ID))
		resp.WriteBulk(w, lease.Value)
		resp.WriteInt(w, lease.Deadline)
	}
}

func (s *Server) cmdSetleaseid(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	id, ok := readInt(w, args[2], 0)
	if !ok {
		return
	}
	inst.leases.SetID(uint64(id))
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdTouch(ctx context.Context, w *bufio.Writer, args [][]byte) {
	id, ok := readInt(w, args[2], 1)
	if !ok {
		return
	}
	ms, ok := readInt(w, args[3], 0)
	if !ok {
		return
	}
	if ms == 0 {
		ms = s.leaseTimeout.Milliseconds()
	}
	inst := s.lookup(args[1])
	if !inst.leases.Has(uint64(id)) {
		resp.WriteBool(w, false)
		return
	}
	deadline := time.Now().Add(time.Duration(ms) * time.Millisecond).UnixMilli()
	if err := s.persist([][]byte{[]byte("TOUCHAT"), args[1], args[2], fmtInt(deadline)}); err != nil {
		resp.WriteError(w, writesDisabled)
		return
	}
	resp.WriteBool(w, inst.leases.Touch(uint64(id), deadline))
}

func (s *Server) cmdTouchat(ctx context.Context, w *bufio.Writer, args [][]byte) {
	id, ok := readInt(w, args[2], 1)
	if !ok {
		return
	}
	deadline, ok := readInt(w, args[3], 1)
	if !ok {
		return
	}
	inst := s.lookup(args[1])
	resp.WriteBool(w, inst.leases.Touch(uint64(id), deadline))
}
