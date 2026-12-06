package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/coleifer/hueystore/resp"
	"github.com/coleifer/hueystore/store"
)

// Config stores server settings.
type Config struct {
	Logger *slog.Logger // nil means slog.Default()
}

// Server for hueystore protocol, based on RESP2.
type Server struct {
	logger *slog.Logger

	mu        sync.Mutex // guards everything below
	instances map[string]*instance
	ln        net.Listener
}

type instance struct {
	queue        store.Queue
	schedule     store.Schedule
	kv           *store.KV
	queueWaiters waiters
	keyWaiters   map[string]*waiters
}

type handler func(s *Server, ctx context.Context, w *bufio.Writer, args [][]byte)

type command struct {
	fn       handler
	min, max int
	blocking bool
}

var commands = map[string]command{
	"PING":     {fn: (*Server).cmdPing, min: 1},
	"ENQ":      {fn: (*Server).cmdEnq, min: 4},
	"DEQ":      {fn: (*Server).cmdDeq, min: 2},
	"BDEQ":     {fn: (*Server).cmdBdeq, min: 2, max: 3, blocking: true},
	"QLEN":     {fn: (*Server).cmdQlen, min: 2},
	"QITEMS":   {fn: (*Server).cmdQitems, min: 2, max: 3},
	"QFLUSH":   {fn: (*Server).cmdQflush, min: 2},
	"SADD":     {fn: (*Server).cmdSadd, min: 4},
	"SREAD":    {fn: (*Server).cmdSread, min: 3},
	"SLEN":     {fn: (*Server).cmdSlen, min: 2},
	"SITEMS":   {fn: (*Server).cmdSitems, min: 2, max: 3},
	"SFLUSH":   {fn: (*Server).cmdSflush, min: 2},
	"PUT":      {fn: (*Server).cmdPut, min: 4},
	"PEEK":     {fn: (*Server).cmdPeek, min: 3},
	"POP":      {fn: (*Server).cmdPop, min: 3},
	"WAIT":     {fn: (*Server).cmdWait, min: 3, max: 4, blocking: true},
	"DEL":      {fn: (*Server).cmdDel, min: 3},
	"HAS":      {fn: (*Server).cmdHas, min: 3},
	"PUTNX":    {fn: (*Server).cmdPutnx, min: 4},
	"MPEEK":    {fn: (*Server).cmdMpeek, min: 3, max: -1},
	"RLEN":     {fn: (*Server).cmdRlen, min: 2},
	"RITEMS":   {fn: (*Server).cmdRitems, min: 2},
	"RFLUSH":   {fn: (*Server).cmdRflush, min: 2},
	"INCR":     {fn: (*Server).cmdIncr, min: 4},
	"CDEL":     {fn: (*Server).cmdCdel, min: 3},
	"CFLUSH":   {fn: (*Server).cmdCflush, min: 2},
	"FLUSHALL": {fn: (*Server).cmdFlushall, min: 2},
}

// New returns a Server configured by cfg.
func New(cfg Config) *Server {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{logger: logger, instances: make(map[string]*instance)}
}

// ListenAndServe starts a new listener for clients.
func (s *Server) ListenAndServe(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return s.Serve(ln)
}

// Serve accepts connections on ln until Close is called, then returns nil.
func (s *Server) Serve(ln net.Listener) error {
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()
	defer ln.Close()

	for {
		conn, err := ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			return err
		}
		go s.serveConn(conn)
	}
}

// Close stops accepting new connections.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return nil
	}
	return s.ln.Close()
}

func (s *Server) serveConn(conn net.Conn) {
	defer conn.Close()

	logger := s.logger.With("remote", conn.RemoteAddr().String())
	logger.Debug("connected")
	defer logger.Debug("disconnected")

	c := &session{conn: conn, r: bufio.NewReader(conn), w: bufio.NewWriter(conn)}
	for {
		args, err := resp.ReadCommand(c.r)
		if errors.Is(err, resp.ErrProtocol) {
			logger.Warn("protocol error", "err", err)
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
		inst = &instance{kv: store.NewKV(), keyWaiters: make(map[string]*waiters)}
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
	timeout, stop, ok := readTimeout(w, args, 2)
	if !ok {
		return
	}
	defer stop()

	for {
		s.mu.Lock()
		inst := s.lookup(args[1])
		if v, ok := inst.queue.Pop(); ok {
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
			v, _ := inst.queue.Pop()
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
	if n, ok := readLimit(w, args, 2); ok {
		resp.WriteBulks(w, inst.schedule.Peek(n))
	}
}

func (s *Server) cmdSflush(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.schedule.Flush()
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdPut(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	key := string(args[2])
	inst.kv.Put(key, args[3])
	inst.wakeKey(key)
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdPeek(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _ := inst.kv.Get(string(args[2]))
	resp.WriteBulk(w, v)
}

func (s *Server) cmdPop(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _ := inst.kv.Pop(string(args[2]))
	resp.WriteBulk(w, v)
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
	resp.WriteBool(w, inst.kv.Delete(string(args[2])))
}

func (s *Server) cmdHas(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteBool(w, inst.kv.Has(string(args[2])))
}

func (s *Server) cmdPutnx(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	key := string(args[2])
	ok := inst.kv.PutIfEmpty(key, args[3])
	if ok {
		inst.wakeKey(key)
	}
	resp.WriteBool(w, ok)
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

func (s *Server) cmdFlushall(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.queue.Flush()
	inst.schedule.Flush()
	inst.kv.Flush()
	inst.kv.FlushCounters()
	resp.WriteSimple(w, "OK")
}
