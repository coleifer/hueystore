package server

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/coleifer/hueystore/aof"
)

// newBadDiskServer returns a server whose log can be written but not synced.
// /dev/null behaves that way.
func newBadDiskServer(t *testing.T, policy aof.FsyncPolicy) *Server {
	t.Helper()
	dir := t.TempDir()
	if err := os.Symlink(os.DevNull, filepath.Join(dir, logFile)); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{Logger: slog.New(slog.DiscardHandler), Dir: dir, Fsync: policy})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// checkWritesDisabled checks that writes are refused and reads still work.
func checkWritesDisabled(t *testing.T, s *Server) {
	t.Helper()
	c := connect(t, s)
	c.do(t, "-ERR "+writesDisabled+"\r\n", "ENQ", "q1", "0", "v2")
	c.do(t, "+PONG\r\n", "PING")
	c.do(t, ":1\r\n", "QLEN", "q1")
	checkInfo(t, c.info(t), "writes_disabled", "1")
}

func TestSyncFailsAlways(t *testing.T) {
	s := newBadDiskServer(t, aof.FsyncAlways)

	// The write may not be on disk, so the client must not be told that it
	// is. It is disconnected without a reply.
	c := connect(t, s)
	c.send(t, "ENQ", "q1", "0", "v1")
	c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if b, err := c.r.ReadByte(); err != io.EOF {
		t.Fatalf("read %q, %v after a failed sync, want io.EOF", b, err)
	}
	checkWritesDisabled(t, s)
}

func TestSyncFailsEverySecond(t *testing.T) {
	s := newBadDiskServer(t, aof.FsyncEverySecond)
	connect(t, s).do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	time.Sleep(1100 * time.Millisecond)
	checkWritesDisabled(t, s)
}
