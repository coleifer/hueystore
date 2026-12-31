package server

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"github.com/coleifer/hueystore/aof"
)

func TestPing(t *testing.T) {
	runScript(t, []step{
		{[]string{"PING"}, "+PONG\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
	})
}

func TestFlushScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"ENQ", "q1", "10", "v1"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "k1", "v1"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "10", "i1"}, "+OK\r\n"},
		{[]string{"INCR", "q1", "c1", "1"}, ":1\r\n"},
		{[]string{"FLUSHALL", "q1"}, "+OK\r\n"},
		{[]string{"QLEN", "q1"}, ":0\r\n"},
		{[]string{"SLEN", "q1"}, ":0\r\n"},
		{[]string{"RLEN", "q1"}, ":0\r\n"},
		{[]string{"INCR", "q1", "c1", "0"}, ":0\r\n"},
	})
}

func TestArgCheck(t *testing.T) {
	runScript(t, []step{
		{[]string{"DEQ"}, "-ERR wrong number of arguments for \"DEQ\", expected 2\r\n"},
		{[]string{"ENQ", "q1", "0", "v1", "x"}, "-ERR wrong number of arguments for \"ENQ\", expected at most 4\r\n"},
		{[]string{"BDEQ", "q1", "1", "x"}, "-ERR wrong number of arguments for \"BDEQ\", expected at most 3\r\n"},
		{[]string{"QITEMS", "q1", "1", "x"}, "-ERR wrong number of arguments for \"QITEMS\", expected at most 3\r\n"},
	})
}

func TestPersist(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	c := connect(t, s)
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v2")
	c.do(t, ":2\r\n", "QLEN", "q1")
	c.do(t, "$2\r\nv1\r\n", "BDEQ", "q1", "100")
	c.do(t, "$2\r\nv2\r\n", "DEQ", "q1")
	c.do(t, "$-1\r\n", "BDEQ", "q1", "10")
	c.do(t, "+OK\r\n", "PUT", "q1", "k", "v")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, logFile)
	cmds, _, err := aof.ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, args := range cmds {
		got = append(got, string(bytes.Join(args, []byte(" "))))
	}
	want := []string{
		"ENQ q1 0 v1",
		"ENQ q1 0 v2",
		"DEQ q1",
		"DEQ q1",
		"PUTAT q1 k v 0"}
	if !slices.Equal(got, want) {
		t.Fatalf("log = %q, want %q", got, want)
	}
}

func TestRestart(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "low"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "5", "high"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "20", "s1"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "k", "v"}, "+OK\r\n"},
		{[]string{"INCR", "q1", "c", "3"}, ":3\r\n"},
	})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	runScriptOn(t, newServerAt(t, dir), []step{
		{[]string{"QLEN", "q1"}, ":2\r\n"},
		{[]string{"DEQ", "q1"}, "$4\r\nhigh\r\n"},
		{[]string{"SLEN", "q1"}, ":1\r\n"},
		{[]string{"PEEK", "q1", "k"}, "$1\r\nv\r\n"},
		{[]string{"INCR", "q1", "c", "0"}, ":3\r\n"},
	})
}

func TestLeaseRestart(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "v1"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "0", "v2"}, "+OK\r\n"},
		{[]string{"BLEASE", "q1", "100"}, "*2\r\n:1\r\n$2\r\nv1\r\n"},
	})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	runScriptOn(t, newServerAt(t, dir), []step{
		{[]string{"QLEN", "q1"}, ":1\r\n"},
		{[]string{"ACK", "q1", "1"}, ":1\r\n"},
		{[]string{"BLEASE", "q1", "100"}, "*2\r\n:2\r\n$2\r\nv2\r\n"},
	})
}

func TestReplayReject(t *testing.T) {
	dir := t.TempDir()
	l, err := aof.Open(filepath.Join(dir, logFile), aof.FsyncEverySecond)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append([][]byte{[]byte("QLEN"), []byte("q1")}); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{Logger: slog.New(slog.DiscardHandler), Dir: dir}); err == nil {
		t.Fatal("New accepted a log containing a read command")
	}
}

func TestWritesDisabled(t *testing.T) {
	s := newServerAt(t, t.TempDir())
	c := connect(t, s)
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	c.do(t, "+OK\r\n", "SADD", "q1", "10", "s1")
	s.mu.Lock()
	s.log.Close()
	s.mu.Unlock()

	disabled := "-ERR " + writesDisabled + "\r\n"
	c.do(t, disabled, "ENQ", "q1", "0", "v2")
	c.do(t, ":1\r\n", "QLEN", "q1")
	c.do(t, disabled, "BDEQ", "q1", "10")
	c.do(t, ":1\r\n", "QLEN", "q1")
	c.do(t, disabled, "PUT", "q1", "k", "v")
	c.do(t, ":1\r\n", "QLEN", "q1")
	c.do(t, disabled, "SMOVE", "q1", "10")
	c.do(t, ":1\r\n", "SLEN", "q1")
	c.do(t, ":1\r\n", "QLEN", "q1")
}

func TestWriteAfterClose(t *testing.T) {
	var logs bytes.Buffer
	s, err := New(Config{Logger: slog.New(slog.NewTextHandler(&logs, nil)), Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	c := connect(t, s)
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	c.do(t, "-ERR "+writesDisabled+"\r\n", "ENQ", "q1", "0", "v2")
	c.do(t, ":1\r\n", "QLEN", "q1")
	if bytes.Contains(logs.Bytes(), []byte("level=ERROR")) {
		t.Fatalf("write after Close logged an error:\n%s", &logs)
	}
}

func TestLeaseManagement(t *testing.T) {
	s := newServer(t)
	runScriptOn(t, s, []step{
		{[]string{"LEASEADD", "q1", "7", "v", "0", "9000000000000"}, ":7\r\n"},
		{[]string{"ACK", "q1", "7"}, ":1\r\n"},
		{[]string{"DLQADD", "q1", "3", "v", "0"}, "+OK\r\n"},
		{[]string{"DLQLEN", "q1"}, ":1\r\n"},
		{[]string{"SETLEASEID", "q1", "10"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "0", "v1"}, "+OK\r\n"},
		{[]string{"BLEASE", "q1", "10"}, "*2\r\n:11\r\n$2\r\nv1\r\n"},
	})
}
