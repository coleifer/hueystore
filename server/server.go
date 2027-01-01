// Package server implements the hueystore server, which serves huey's
// storage commands over RESP2.
package server

import (
	"bufio"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coleifer/hueystore/aof"
	"github.com/coleifer/hueystore/resp"
	"github.com/coleifer/hueystore/store"
)

const (
	logFile        = "hueystore.aof"
	writesDisabled = "writes disabled: append to log failed"
)

var errClosed = errors.New("server closed")

// Config stores server settings.
type Config struct {
	Logger         *slog.Logger    // nil means slog.Default()
	Dir            string          // empty to disable persistence
	Fsync          aof.FsyncPolicy // zero value is aof.FsyncEverySecond
	LeaseTimeout   time.Duration   // lease timeout, >= longest task, 0=5mins.
	CompactMinSize int64           // minimum aof size before compaction.
	MaxEvents      int             // maximum events to retain.
	Password       string          // password to access server.
}

// Server for hueystore protocol, based on RESP2.
type Server struct {
	logger         *slog.Logger
	leaseTimeout   time.Duration
	sweepDone      chan struct{}
	sweepWg        sync.WaitGroup
	closeOnce      sync.Once
	closeErr       error
	baseSize       int64
	compactMinSize int64
	maxEvents      int
	password       string

	started  time.Time
	clients  atomic.Int64
	commands atomic.Int64

	mu        sync.Mutex // guards everything below
	instances map[string]*instance
	ln        net.Listener
	monitors  map[chan [][]byte]struct{}
	log       *aof.Log
	logErr    error
}

type instance struct {
	queue        store.Queue
	schedule     store.Schedule
	kv           *store.KV
	leases       *store.Leases
	events       *store.Events
	marks        *store.KV
	dlq          []store.Lease
	queueWaiters waiters
	keyWaiters   map[string]*waiters
}

type handler func(s *Server, ctx context.Context, w *bufio.Writer, args [][]byte)

type command struct {
	fn       handler
	min, max int
	blocking bool
	writes   bool // dispatch logs the command before handler runs. Replayed.
	logs     bool // the handler logs the command itself. Replayed.
}

var commands = map[string]command{
	"PING":       {fn: (*Server).cmdPing, min: 1},
	"INFO":       {fn: (*Server).cmdInfo, min: 1},
	"MONITOR":    {fn: (*Server).cmdMonitor, min: 1, blocking: true},
	"ENQ":        {fn: (*Server).cmdEnq, min: 4, writes: true},
	"DEQ":        {fn: (*Server).cmdDeq, min: 2, writes: true},
	"BDEQ":       {fn: (*Server).cmdBdeq, min: 2, max: 3, blocking: true}, // writes through the DEQ command.
	"QLEN":       {fn: (*Server).cmdQlen, min: 2},
	"QITEMS":     {fn: (*Server).cmdQitems, min: 2, max: 3},
	"QFLUSH":     {fn: (*Server).cmdQflush, min: 2, writes: true},
	"BLEASE":     {fn: (*Server).cmdBlease, min: 2, max: 4, blocking: true},
	"LEASE":      {fn: (*Server).cmdLease, min: 3, writes: true},
	"ACK":        {fn: (*Server).cmdAck, min: 3, writes: true},
	"DLQ":        {fn: (*Server).cmdDlq, min: 3, writes: true},
	"DLQLEN":     {fn: (*Server).cmdDlqlen, min: 2},
	"DLQITEMS":   {fn: (*Server).cmdDlqitems, min: 2, max: 4},
	"DLQREQUEUE": {fn: (*Server).cmdDlqrequeue, min: 2, max: 4, writes: true},
	"DLQFLUSH":   {fn: (*Server).cmdDlqflush, min: 2, writes: true},
	"DLQADD":     {fn: (*Server).cmdDlqadd, min: 5, writes: true},
	"LEASEADD":   {fn: (*Server).cmdLeaseadd, min: 6, writes: true},
	"LEASEITEMS": {fn: (*Server).cmdLeaseitems, min: 2, max: 3},
	"SETLEASEID": {fn: (*Server).cmdSetleaseid, min: 3, writes: true},
	"TOUCH":      {fn: (*Server).cmdTouch, min: 4},
	"TOUCHAT":    {fn: (*Server).cmdTouchat, min: 4, writes: true},
	"SADD":       {fn: (*Server).cmdSadd, min: 4, max: 5, writes: true},
	"SREAD":      {fn: (*Server).cmdSread, min: 3, writes: true},
	"SENQ":       {fn: (*Server).cmdSenq, min: 3, logs: true},
	"SLEN":       {fn: (*Server).cmdSlen, min: 2},
	"SITEMS":     {fn: (*Server).cmdSitems, min: 2, max: 3},
	"SFLUSH":     {fn: (*Server).cmdSflush, min: 2, writes: true},
	"PUT":        {fn: (*Server).cmdPut, min: 4, max: 5},
	"PEEK":       {fn: (*Server).cmdPeek, min: 3},
	"POP":        {fn: (*Server).cmdPop, min: 3, writes: true},
	"WAIT":       {fn: (*Server).cmdWait, min: 3, max: 4, blocking: true},
	"DEL":        {fn: (*Server).cmdDel, min: 3, writes: true},
	"HAS":        {fn: (*Server).cmdHas, min: 3},
	"PUTNX":      {fn: (*Server).cmdPutnx, min: 4, max: 5},
	"PUTAT":      {fn: (*Server).cmdPutat, min: 5, writes: true},
	"MPEEK":      {fn: (*Server).cmdMpeek, min: 3, max: -1},
	"RLEN":       {fn: (*Server).cmdRlen, min: 2},
	"RITEMS":     {fn: (*Server).cmdRitems, min: 2},
	"RFLUSH":     {fn: (*Server).cmdRflush, min: 2, writes: true},
	"INCR":       {fn: (*Server).cmdIncr, min: 4, writes: true},
	"CDEL":       {fn: (*Server).cmdCdel, min: 3, writes: true},
	"CFLUSH":     {fn: (*Server).cmdCflush, min: 2, writes: true},
	"EADD":       {fn: (*Server).cmdEadd, min: 3, max: -1},
	"EREAD":      {fn: (*Server).cmdEread, min: 3},
	"ELEN":       {fn: (*Server).cmdElen, min: 2},
	"EFLUSH":     {fn: (*Server).cmdEflush, min: 2},
	"MARK":       {fn: (*Server).cmdMark, min: 4, max: 5},
	"UNMARK":     {fn: (*Server).cmdUnmark, min: 3},
	"MARKS":      {fn: (*Server).cmdMarks, min: 2},
	"FLUSHALL":   {fn: (*Server).cmdFlushall, min: 2, writes: true},
	"COMPACT":    {fn: (*Server).cmdCompact, min: 1},
}

// New returns a Server configured by cfg.
func New(cfg Config) (*Server, error) {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	leaseTimeout := cfg.LeaseTimeout
	if leaseTimeout == 0 {
		leaseTimeout = 5 * time.Minute
	}
	compactMinSize := cfg.CompactMinSize
	if compactMinSize == 0 {
		compactMinSize = 16 * (1 << 20)
	}

	s := &Server{
		logger:         logger,
		leaseTimeout:   leaseTimeout,
		compactMinSize: compactMinSize,
		maxEvents:      cfg.MaxEvents,
		password:       cfg.Password,
		instances:      make(map[string]*instance),
		monitors:       make(map[chan [][]byte]struct{}),
		sweepDone:      make(chan struct{}),
		started:        time.Now(),
	}
	if cfg.Dir != "" {
		if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
			return nil, err
		}
		path := filepath.Join(cfg.Dir, logFile)
		if err := s.replay(path); err != nil {
			return nil, err
		}
		l, err := aof.Open(path, cfg.Fsync)
		if err != nil {
			return nil, err
		}
		s.log = l
	}
	s.sweepWg.Go(func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				s.sweepExpired()
				s.maybeCompact()
			case <-s.sweepDone:
				return
			}
		}
	})
	return s, nil
}

func (s *Server) apply(cmds [][][]byte) error {
	discard := bufio.NewWriter(io.Discard)
	for i, args := range cmds {
		cmd, err := parse(args)
		if err == nil && !(cmd.writes || cmd.logs) {
			err = fmt.Errorf("%q does not modify data", args[0])
		}
		if err != nil {
			return fmt.Errorf("replay: command %d: %w", i+1, err)
		}
		cmd.fn(s, context.Background(), discard, args)
	}
	return nil
}

func (s *Server) replay(path string) error {
	cmds, dropped, err := aof.ReadAll(path)
	if err != nil {
		return err
	}
	if dropped > 0 {
		s.logger.Warn("truncated partial command at end of log", "bytes", dropped)
	}
	if err := s.apply(cmds); err != nil {
		return err
	}
	s.logger.Info("replayed log", "commands", len(cmds))
	return nil
}

// ListenAndServe starts a new listener for clients.
func (s *Server) ListenAndServe(addr string) error {
	ln, err := Listen(addr)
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

// Close stops accepting new connections, closes the log and refuses further
// writes.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		close(s.sweepDone)
		s.sweepWg.Wait() // wait before locking as may hold mutex.
		s.mu.Lock()
		defer s.mu.Unlock()
		var lnErr, aofErr error
		if s.ln != nil {
			lnErr = s.ln.Close()
		}
		if s.log != nil {
			aofErr = s.log.Close()
			if s.logErr == nil {
				s.logErr = errClosed // persist refuses without appending.
			}
		}
		s.closeErr = errors.Join(lnErr, aofErr)
	})
	return s.closeErr
}

func (s *Server) sweepExpired() {
	s.mu.Lock()
	defer s.mu.Unlock()
	expireTime := time.Now().UnixMilli()
	for q, inst := range s.instances {
		n := inst.kv.Sweep()
		if n > 0 {
			s.logger.Debug("flushed expired", "expired", n, "queue", q)
		}
		n = inst.marks.Sweep()
		if n > 0 {
			s.logger.Debug("flushed expired marks", "expired", n, "queue", q)
		}
		if s.logErr == nil {
			for _, lease := range inst.leases.Expired(expireTime) {
				if err := s.persist([][]byte{[]byte("DLQ"), []byte(q), []byte(strconv.FormatUint(lease.ID, 10))}); err != nil {
					break
				}
				inst.dlq = append(inst.dlq, lease)
			}
		}
	}
}

func (s *Server) serveConn(conn net.Conn) {
	defer conn.Close()

	s.clients.Add(1)
	defer s.clients.Add(-1)

	logger := s.logger.With("remote", conn.RemoteAddr().String())
	logger.Debug("connected")
	defer logger.Debug("disconnected")

	c := &session{
		conn:   conn,
		r:      bufio.NewReader(conn),
		w:      bufio.NewWriter(conn),
		authed: s.password == "",
	}

	for {
		args, err := c.read()
		if errors.Is(err, resp.ErrProtocol) {
			logger.Warn("protocol error", "err", err)
			resp.WriteError(c.w, err.Error())
			c.w.Flush()
			return
		}
		if err != nil {
			return // e.g., io.EOF, io.ErrUnexpectedEOF, network error.
		}
		failed := s.log != nil && s.log.Err() != nil
		s.dispatch(c, args)
		if s.log != nil && !failed {
			// Wait for fsync before responding if fsync always.
			if err := s.log.Wait(); err != nil {
				logger.Error("sync failed", "err", err)
				return
			}
		}
		if err := c.w.Flush(); err != nil {
			return
		}
	}
}

func parse(args [][]byte) (command, error) {
	if len(args) == 0 {
		return command{}, errors.New("empty command")
	}
	cmd, ok := commands[strings.ToUpper(string(args[0]))]
	if !ok {
		return command{}, fmt.Errorf("unknown command %q", args[0])
	}
	if len(args) < cmd.min {
		return command{}, fmt.Errorf("wrong number of arguments for %q, expected %d", args[0], cmd.min)
	}
	max := cmd.max
	if max == 0 {
		max = cmd.min
	}
	if max >= 0 && len(args) > max {
		return command{}, fmt.Errorf("wrong number of arguments for %q, expected at most %d", args[0], max)
	}
	return cmd, nil
}

func (s *Server) authenticate(c *session, args [][]byte) {
	if len(args) < 2 || len(args) > 3 {
		resp.WriteError(c.w, "AUTH accepts a password, or a username and password")
		return
	}
	if s.password == "" {
		resp.WriteError(c.w, "Client sent AUTH, but no password is set")
		return
	}
	if subtle.ConstantTimeCompare([]byte(s.password), args[len(args)-1]) == 1 {
		c.authed = true
		resp.WriteSimple(c.w, "OK")
		return
	}
	resp.WriteErrorPrefix(c.w, "WRONGPASS", "invalid password")
}

func (s *Server) dispatch(c *session, args [][]byte) {
	s.commands.Add(1)

	if len(args) == 0 {
		resp.WriteError(c.w, "empty command")
		return
	}

	if strings.EqualFold(string(args[0]), "auth") {
		s.authenticate(c, args)
		return
	}
	if !c.authed {
		resp.WriteErrorPrefix(c.w, "NOAUTH", "Authentication required.")
		return
	}

	cmd, err := parse(args)
	if err != nil {
		resp.WriteError(c.w, err.Error())
		return
	}

	if cmd.blocking {
		ctx, stop := c.watch()
		cmd.fn(s, ctx, c.w, args)
		stop()
	} else {
		s.mu.Lock()
		if cmd.writes && s.persist(args) != nil {
			resp.WriteError(c.w, writesDisabled)
		} else {
			cmd.fn(s, context.Background(), c.w, args)
		}
		s.mu.Unlock()
	}
}

func (s *Server) lookup(name []byte) *instance {
	inst, ok := s.instances[string(name)]
	if !ok {
		inst = &instance{
			kv:         store.NewKV(),
			keyWaiters: make(map[string]*waiters),
			leases:     store.NewLeases(),
			events:     store.NewEvents(s.maxEvents),
			marks:      store.NewKV(),
		}
		s.instances[string(name)] = inst
	}
	return inst
}

func (s *Server) persist(args [][]byte) error {
	defer func() {
		if s.logErr == nil {
			s.publish(args) // Write to any subscribed monitors.
		}
	}()

	if s.log == nil {
		return nil
	}
	if s.logErr == nil {
		if err := s.log.Append(args); err != nil {
			s.logger.Error("append to log failed", "err", err)
			s.logErr = err
		}
	}
	return s.logErr
}

func (s *Server) cmdPing(ctx context.Context, w *bufio.Writer, args [][]byte) {
	resp.WriteSimple(w, "PONG")
}

func (s *Server) cmdFlushall(ctx context.Context, w *bufio.Writer, args [][]byte) {
	inst := s.lookup(args[1])
	inst.queue.Flush()
	inst.schedule.Flush()
	inst.kv.Flush()
	inst.kv.FlushCounters()
	inst.leases.Flush()
	inst.events.Flush()
	inst.marks.Flush()
	inst.dlq = nil
	resp.WriteSimple(w, "OK")
}

func (s *Server) cmdCompact(ctx context.Context, w *bufio.Writer, args [][]byte) {
	if s.log == nil {
		resp.WriteError(w, "compaction not supported on in-memory store")
		return
	}
	before, err := s.log.Size()
	if err != nil {
		resp.WriteError(w, "could not determine log size")
		return
	}
	if err := s.compact(); err != nil {
		resp.WriteError(w, fmt.Sprintf("error compacting: %v", err))
		return
	}
	after, err := s.log.Size()
	if err != nil {
		resp.WriteError(w, "could not determine compacted log size")
		return
	}
	s.logger.Info("compacted log", "before", before, "after", after)
	resp.WriteSimple(w, "OK")
}
