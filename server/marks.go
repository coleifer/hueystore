package server

import (
	"bufio"
	"context"

	"github.com/coleifer/hueystore/resp"
)

func (s *Server) cmdMark(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	deadline, ok := deadlineFor(w, args, 4)
	if !ok {
		return
	}
	inst.marks.Put(string(args[2]), args[3], deadline)
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdUnmark(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteBool(w, inst.marks.Delete(string(args[2])))
}

func (s *Server) cmdMarks(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	items := inst.marks.Entries()
	resp.WriteArray(w, len(items)*2)
	for _, e := range items {
		resp.WriteBulk(w, []byte(e.Key))
		resp.WriteBulk(w, e.Value)
	}
}
