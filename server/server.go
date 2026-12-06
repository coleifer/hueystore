package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"cl/hueystore/resp"
	"cl/hueystore/store"
)

type Server struct {
	mu        sync.Mutex
	instances map[string]*instance
}

type instance struct {
	queue    store.Queue
	schedule store.Schedule
	kv       *store.KV
	waiters  []chan struct{}
}

type handler func(s *Server, ctx context.Context, w *bufio.Writer, args [][]byte)

type command struct {
	fn       handler
	min, max int
	blocking bool
}

var commands = map[string]command{
	"PING":   {fn: (*Server).cmdPing, min: 1},
	"ENQ":    {fn: (*Server).cmdEnq, min: 4},
	"DEQ":    {fn: (*Server).cmdDeq, min: 2},
	"BDEQ":   {fn: (*Server).cmdBdeq, min: 2, max: 3, blocking: true},
	"QLEN":   {fn: (*Server).cmdQlen, min: 2},
	"QITEMS": {fn: (*Server).cmdQitems, min: 2, max: 3},
	"QFLUSH": {fn: (*Server).cmdQflush, min: 2},
	"SADD":   {fn: (*Server).cmdSadd, min: 4},
	"SREAD":  {fn: (*Server).cmdSread, min: 3},
	"SLEN":   {fn: (*Server).cmdSlen, min: 2},
	"SITEMS": {fn: (*Server).cmdSitems, min: 2, max: 3},
	"SFLUSH": {fn: (*Server).cmdSflush, min: 2},
	"PUT":    {fn: (*Server).cmdKVput, min: 4},
	"PEEK":   {fn: (*Server).cmdKVpeek, min: 3},
	"POP":    {fn: (*Server).cmdKVpop, min: 3},
	"DEL":    {fn: (*Server).cmdKVdel, min: 3},
	"HAS":    {fn: (*Server).cmdKVhas, min: 3},
	"PUTNX":  {fn: (*Server).cmdKVputnx, min: 4},
	"MPEEK":  {fn: (*Server).cmdKVmpeek, min: 3, max: -1},
	"RLEN":   {fn: (*Server).cmdKVrlen, min: 2},
	"RITEMS": {fn: (*Server).cmdKVritems, min: 2},
	"RFLUSH": {fn: (*Server).cmdKVflush, min: 2},
}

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

func New() *Server {
	return &Server{instances: make(map[string]*instance)}
}

func (s *Server) ListenAndServe(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.serveConn(conn)
	}
}

func (s *Server) serveConn(conn net.Conn) {
	defer conn.Close()
	c := &session{conn: conn, r: bufio.NewReader(conn), w: bufio.NewWriter(conn)}
	for {
		args, err := resp.ReadCommand(c.r)
		if errors.Is(err, resp.ErrProtocol) {
			resp.WriteError(c.w, err.Error())
			c.w.Flush()
			return
		}
		if err != nil {
			return // e.g., io.EOF, io.ErrUnexpectedEOF, network error.
		}
		s.dispatch(c, args)
		if err := c.w.Flush(); err != nil {
			return
		}
	}
}

func (s *Server) dispatch(c *session, args [][]byte) {
	if len(args) == 0 {
		resp.WriteError(c.w, "empty command")
		return
	}
	cmd, ok := commands[strings.ToUpper(string(args[0]))]
	if !ok {
		resp.WriteError(c.w, fmt.Sprintf("unknown command %q", args[0]))
		return
	}

	if len(args) < cmd.min {
		resp.WriteError(c.w, fmt.Sprintf("wrong number of arguments for %q, expected %d", args[0], cmd.min))
		return
	}
	max := cmd.max
	if max == 0 {
		max = cmd.min
	}
	if max >= 0 && len(args) > max {
		resp.WriteError(c.w, fmt.Sprintf("wrong number of arguments for %q, expected at most %d", args[0], max))
		return
	}

	if cmd.blocking {
		ctx, stop := c.watch()
		cmd.fn(s, ctx, c.w, args)
		stop()
	} else {
		s.mu.Lock()
		cmd.fn(s, context.Background(), c.w, args)
		s.mu.Unlock()
	}
}

func (s *Server) lookup(name []byte) *instance {
	inst, ok := s.instances[string(name)]
	if !ok {
		inst = &instance{kv: store.NewKV()}
		s.instances[string(name)] = inst
	}
	return inst
}

func (s *Server) cmdPing(ctx context.Context, w *bufio.Writer, args [][]byte) {
	resp.WriteSimple(w, "PONG")
}

func (s *Server) cmdEnq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	priority, err := strconv.ParseFloat(string(args[2]), 64)
	if err != nil {
		resp.WriteError(w, fmt.Sprintf("error reading priority %q", args[2]))
	} else if math.IsNaN(priority) {
		resp.WriteError(w, fmt.Sprintf("priority is not a number %q", args[2]))
	} else {
		inst.pushAndWake(args[3], priority)
		resp.WriteSimple(w, "OK")
	}
}

func (s *Server) cmdDeq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _ := inst.queue.Pop()
	resp.WriteBulk(w, v)
}

func (s *Server) cmdBdeq(ctx context.Context, w *bufio.Writer, args [][]byte) {
	var timeout <-chan time.Time

	if len(args) == 3 {
		ms, ok := readInt(w, args[2], 0)
		if !ok {
			return
		}
		if ms > 0 {
			timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
			defer timer.Stop()
			timeout = timer.C
		}
	}

	for {
		s.mu.Lock()
		inst := s.lookup(args[1])
		if v, ok := inst.queue.Pop(); ok {
			s.mu.Unlock()
			resp.WriteBulk(w, v)
			return
		}
		evt := make(chan struct{})
		inst.waiters = append(inst.waiters, evt)
		s.mu.Unlock()

		select {
		case <-evt:
			// woke up, try again.
		case <-timeout:
			s.mu.Lock()
			if idx := slices.Index(inst.waiters, evt); idx >= 0 {
				inst.waiters = slices.Delete(inst.waiters, idx, idx+1)
			}
			v, _ := inst.queue.Pop()
			s.mu.Unlock()
			resp.WriteBulk(w, v)
			return
		case <-ctx.Done():
			s.mu.Lock()
			if idx := slices.Index(inst.waiters, evt); idx >= 0 {
				inst.waiters = slices.Delete(inst.waiters, idx, idx+1)
			} else {
				inst.wakeOne()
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
	var n int64
	if len(args) == 3 {
		var ok bool
		n, ok = readInt(w, args[2], 0)
		if !ok {
			return
		}
	}
	resp.WriteBulks(w, inst.queue.Peek(int(n)))
}

func (s *Server) cmdQflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.queue.Flush()
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdSadd(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	ts, ok := readInt(w, args[2], 0)
	if !ok {
		return
	}
	inst.schedule.Add(args[3], ts)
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

func (s *Server) cmdSlen(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteInt(w, int64(inst.schedule.Len()))
}

func (s *Server) cmdSitems(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	var n int64
	if len(args) == 3 {
		var ok bool
		n, ok = readInt(w, args[2], 0)
		if !ok {
			return
		}
	}
	resp.WriteBulks(w, inst.schedule.Peek(int(n)))
}

func (s *Server) cmdSflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.schedule.Flush()
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdKVput(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.kv.Put(string(args[2]), args[3])
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdKVpeek(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _ := inst.kv.Get(string(args[2]))
	resp.WriteBulk(w, v)
}

func (s *Server) cmdKVpop(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _ := inst.kv.Pop(string(args[2]))
	resp.WriteBulk(w, v)
}

func (s *Server) cmdKVdel(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteBool(w, inst.kv.Delete(string(args[2])))
}

func (s *Server) cmdKVhas(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteBool(w, inst.kv.Has(string(args[2])))
}

func (s *Server) cmdKVputnx(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteBool(w, inst.kv.PutIfEmpty(string(args[2]), args[3]))
}

func (s *Server) cmdKVmpeek(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteArray(w, len(args)-2)
	for _, key := range args[2:] {
		v, _ := inst.kv.Get(string(key))
		resp.WriteBulk(w, v)
	}
}

func (s *Server) cmdKVrlen(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteInt(w, int64(inst.kv.Len()))
}

func (s *Server) cmdKVritems(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	items := inst.kv.Items()
	resp.WriteArray(w, len(items)*2)
	for k, v := range items {
		resp.WriteBulk(w, []byte(k))
		resp.WriteBulk(w, v)
	}
}

func (s *Server) cmdKVflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.kv.Flush()
	resp.WriteSimple(w, "OK")
}
