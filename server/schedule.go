package server

import (
	"bufio"
	"context"

	"github.com/coleifer/hueystore/resp"
)

func (s *Server) cmdSadd(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	ts, ok := readInt(w, args[2], 0)
	if !ok {
		return
	}
	prio, ok := readOptionalFloat(w, args, 4)
	if !ok {
		return
	}
	inst.schedule.Add(args[3], ts, prio)
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdSread(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	ts, ok := readInt(w, args[2], 0)
	if !ok {
		return
	}
	resp.WriteBulks(w, inst.schedule.PopDue(ts))
}

func (s *Server) cmdSmove(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	ts, ok := readInt(w, args[2], 0)
	if !ok {
		return
	}

	if !inst.schedule.AnyDue(ts) {
		resp.WriteArray(w, 0)
		return
	}

	if s.persist(args) != nil {
		resp.WriteError(w, writesDisabled)
		return
	}

	entries := inst.schedule.PopDuePriority(ts)
	values := make([][]byte, len(entries))
	for i, e := range entries {
		inst.pushAndWake(e.Value, e.Priority)
		values[i] = e.Value
	}
	resp.WriteBulks(w, values)
}

func (s *Server) cmdSlen(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteInt(w, int64(inst.schedule.Len()))
}

func (s *Server) cmdSitems(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	if n, ok := readLimit(w, args, 2); ok {
		resp.WriteBulks(w, inst.schedule.Peek(n))
	}
}

func (s *Server) cmdSflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.schedule.Flush()
	resp.WriteSimple(w, "OK")
}
