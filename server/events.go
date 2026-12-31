package server

import (
	"bufio"
	"context"

	"github.com/coleifer/hueystore/resp"
)

func (s *Server) cmdEadd(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	var seq uint64
	seq = inst.events.Append(args[2:]...)
	resp.WriteInt(w, int64(seq))
}

func (s *Server) cmdEread(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	after, ok := readInt(w, args[2], 0)
	if !ok {
		return
	}
	seq, values := inst.events.After(uint64(after))
	resp.WriteArray(w, len(values)+1)
	resp.WriteInt(w, int64(seq))
	for _, value := range values {
		resp.WriteBulk(w, value)
	}
}

func (s *Server) cmdElen(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteInt(w, int64(inst.events.Len()))
}

func (s *Server) cmdEflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.events.Flush()
	resp.WriteSimple(w, "OK")
}
