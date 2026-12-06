package server

import (
	"bufio"
	"cl/hueystore/resp"
	"cl/hueystore/store"
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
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

type handler func(s *Server, w *bufio.Writer, args [][]byte)

type command struct {
	fn       handler
	min, max int
	unlocked bool
}

var commands = map[string]command{
	"PING":   {fn: cmdPing, min: 1},
	"ENQ":    {fn: cmdEnq, min: 4},
	"DEQ":    {fn: cmdDeq, min: 2},
	"BDEQ":   {fn: cmdBdeq, min: 2, max: 3, unlocked: true},
	"QLEN":   {fn: cmdQlen, min: 2},
	"QITEMS": {fn: cmdQitems, min: 2, max: 3},
}

func (inst *instance) pushAndWake(value []byte, priority float64) {
	inst.queue.Push(value, priority)
	if len(inst.waiters) > 0 {
		close(inst.waiters[0])
		inst.waiters = inst.waiters[1:]
	}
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
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	for {
		args, err := resp.ReadCommand(r)
		if errors.Is(err, resp.ErrProtocol) {
			resp.WriteError(w, err.Error())
			w.Flush()
			return
		}
		if err != nil {
			return // e.g., io.EOF, io.ErrUnexpectedEOF, network error.
		}
		s.dispatch(w, args)
		if err := w.Flush(); err != nil {
			return
		}
	}
}

func (s *Server) dispatch(w *bufio.Writer, args [][]byte) {
	if len(args) == 0 {
		resp.WriteError(w, "empty command")
		return
	}
	cmd, ok := commands[strings.ToUpper(string(args[0]))]
	if !ok {
		resp.WriteError(w, fmt.Sprintf("unknown command %q", args[0]))
		return
	}

	if len(args) < cmd.min {
		resp.WriteError(w, fmt.Sprintf("wrong number of arguments for %q, expected %d", args[0], -cmd.min))
		return
	}
	if cmd.max > 0 && len(args) > cmd.max {
		resp.WriteError(w, fmt.Sprintf("wrong number of arguments for %q, expected at most %d", args[0], cmd.max))
		return
	}

	if cmd.unlocked {
		cmd.fn(s, w, args)
	} else {
		s.mu.Lock()
		cmd.fn(s, w, args)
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

func cmdPing(s *Server, w *bufio.Writer, args [][]byte) {
	resp.WriteSimple(w, "PONG")
}

func cmdEnq(s *Server, w *bufio.Writer, args [][]byte) {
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

func cmdDeq(s *Server, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	v, _ := inst.queue.Pop()
	resp.WriteBulk(w, v)
}

func readInt(w *bufio.Writer, arg []byte, minval int64) (int64, bool) {
	i, err := strconv.ParseInt(string(arg), 10, 64)
	if err != nil || i < minval {
		resp.WriteError(w, fmt.Sprintf("invalid %q (must be >= %d)", arg, minval))
		return -1, false
	}
	return i, true
}

func cmdBdeq(s *Server, w *bufio.Writer, args [][]byte) {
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
		}
	}
}

func cmdQlen(s *Server, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	resp.WriteInt(w, int64(inst.queue.Len()))
}

func cmdQitems(s *Server, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	var n int64
	if len(args) == 3 {
		var ok bool
		n, ok = readInt(w, args[2], 0)
		if !ok {
			return
		}
	}
	items := inst.queue.Peek(int(n))
	resp.WriteArray(w, len(items))
	for _, item := range items {
		resp.WriteBulk(w, item)
	}
}
