package server

import (
	"bufio"
	"context"

	"github.com/coleifer/hueystore/resp"
)

type take func(inst *instance) bool

func (s *Server) blockingTake(ctx context.Context, w *bufio.Writer, args [][]byte, try take) {
	timeout, stop, ok := readTimeout(w, args, 2)
	if !ok {
		return
	}
	defer stop()

	for {
		s.mu.Lock()
		inst := s.lookup(args[1])
		if try(inst) {
			s.mu.Unlock()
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
			if !try(inst) {
				resp.WriteBulk(w, nil)
			}
			s.mu.Unlock()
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
