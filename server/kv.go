package server

import (
	"bufio"
	"context"
	"math"
	"strconv"
	"time"

	"github.com/coleifer/hueystore/resp"
)

func deadlineFor(w *bufio.Writer, args [][]byte, i int) (int64, bool) {
	ttl, ok := readOptional(w, args, i)
	if !ok || ttl == 0 {
		return 0, ok
	}
	return time.Now().UnixMilli() + ttl, true
}

func (s *Server) putAt(inst *instance, name, key, value []byte, deadline int64) error {
	d := []byte(strconv.FormatInt(deadline, 10))
	if err := s.persist([][]byte{[]byte("PUTAT"), name, key, value, d}); err != nil {
		return err
	}
	inst.kv.Put(string(key), value, deadline)
	inst.wakeKey(string(key))
	return nil
}

func (s *Server) cmdPut(ctx context.Context, w *bufio.Writer, args [][]byte) {
	deadline, ok := deadlineFor(w, args, 4)
	if !ok {
		return
	}
	inst := s.lookup(args[1])
	if err := s.putAt(inst, args[1], args[2], args[3], deadline); err != nil {
		resp.WriteError(w, writesDisabled)
		return
	}
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdPeek(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _ := inst.kv.Get(string(args[2]))
	resp.WriteBulk(w, v)
}

func (s *Server) popKey(inst *instance, args [][]byte) ([]byte, bool, error) {
	key := string(args[2])
	if !inst.kv.Has(key) {
		return nil, false, nil
	}
	if err := s.persist(args); err != nil {
		return nil, false, err
	}
	v, ok := inst.kv.Pop(key)
	return v, ok, nil
}

func (s *Server) cmdPop(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _, err := s.popKey(inst, args)
	replyPopped(w, v, err)
}

func (s *Server) cmdWait(ctx context.Context, w *bufio.Writer, args [][]byte) {
	timeout, stop, ok := readTimeout(w, args, 3)
	if !ok {
		return
	}
	defer stop()

	key := string(args[2])
	for {
		s.mu.Lock()
		inst := s.lookup(args[1])
		if inst.kv.Has(key) {
			s.mu.Unlock()
			resp.WriteBool(w, true)
			return
		}
		evt := inst.keyWaitersFor(key).add()
		s.mu.Unlock()

		select {
		case <-evt:
			// notified, check if value present.
		case <-timeout:
			s.mu.Lock()
			inst.unwaitKey(key, evt)
			ok := inst.kv.Has(key)
			s.mu.Unlock()
			resp.WriteBool(w, ok)
			return
		case <-ctx.Done():
			s.mu.Lock()
			inst.unwaitKey(key, evt)
			s.mu.Unlock()
			return
		}
	}
}

func (s *Server) cmdDel(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	_, ok, err := s.popKey(inst, args)
	if err != nil {
		resp.WriteError(w, writesDisabled)
		return
	}
	resp.WriteBool(w, ok)
}

func (s *Server) cmdHas(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteBool(w, inst.kv.Has(string(args[2])))
}

func (s *Server) cmdPutnx(ctx context.Context, w *bufio.Writer, args [][]byte) {
	deadline, ok := deadlineFor(w, args, 4)
	if !ok {
		return
	}
	inst := s.lookup(args[1])
	if inst.kv.Has(string(args[2])) {
		resp.WriteBool(w, false)
		return
	}
	if err := s.putAt(inst, args[1], args[2], args[3], deadline); err != nil {
		resp.WriteError(w, writesDisabled)
		return
	}
	resp.WriteBool(w, true)
}

func (s *Server) cmdPutat(ctx context.Context, w *bufio.Writer, args [][]byte) {
	deadline, ok := readOptional(w, args, 4)
	if !ok {
		return
	}
	inst := s.lookup(args[1])
	key := string(args[2])
	inst.kv.Put(key, args[3], deadline)
	inst.wakeKey(key)
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdMpeek(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteArray(w, len(args)-2)
	for _, key := range args[2:] {
		v, _ := inst.kv.Get(string(key))
		resp.WriteBulk(w, v)
	}
}

func (s *Server) cmdRlen(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteInt(w, int64(inst.kv.Len()))
}

func (s *Server) cmdRitems(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	items := inst.kv.Items()
	resp.WriteArray(w, len(items)*2)
	for k, v := range items {
		resp.WriteBulk(w, []byte(k))
		resp.WriteBulk(w, v)
	}
}

func (s *Server) cmdRflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.kv.Flush()
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdIncr(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	i, ok := readInt(w, args[3], math.MinInt64)
	if !ok {
		return
	}
	n := inst.kv.Incr(string(args[2]), i)
	resp.WriteInt(w, n)
}

func (s *Server) cmdCdel(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.kv.DeleteCounter(string(args[2]))
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdCflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.kv.FlushCounters()
	resp.WriteSimple(w, "OK")
}
