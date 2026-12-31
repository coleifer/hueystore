package server

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func logSize(t *testing.T, dir string) int64 {
	t.Helper()
	fi, err := os.Stat(filepath.Join(dir, logFile))
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

func churn(t *testing.T, c *client, n int) {
	t.Helper()
	for range n {
		c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v")
		c.do(t, "$1\r\nv\r\n", "DEQ", "q1")
	}
}

func TestCompact(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	c := connect(t, s)
	churn(t, c, 200)
	c.do(t, "+OK\r\n", "ENQ", "q1", "5", "keep")
	c.do(t, "+OK\r\n", "PUT", "q1", "k", "v")
	c.do(t, ":3\r\n", "INCR", "q1", "c", "3")
	c.do(t, "+OK\r\n", "SADD", "q1", "10", "soon", "9")

	before := logSize(t, dir)
	c.do(t, "+OK\r\n", "COMPACT")
	if after := logSize(t, dir); after >= before {
		t.Fatalf("log is %d bytes after COMPACT, expect less than %d", after, before)
	}
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "after")
	want := joined(takeSnapshot(s))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2 := newServerAt(t, dir)
	if got := joined(takeSnapshot(s2)); !slices.Equal(got, want) {
		t.Fatalf("state after restart:\ngot %q\nwant %q", got, want)
	}

	// soon passes keep, queued at 5, only if its priority survived the
	// compaction.
	c2 := connect(t, s2)
	c2.do(t, "*1\r\n$4\r\nsoon\r\n", "SMOVE", "q1", "10")
	c2.do(t, "*1\r\n$4\r\nsoon\r\n", "QITEMS", "q1", "1")
}

func TestCompactInMemory(t *testing.T) {
	runScript(t, []step{
		{[]string{"COMPACT"}, "-ERR compaction not supported on in-memory store\r\n"},
	})
}

func TestAutoCompact(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	s.compactMinSize = 1
	churn(t, connect(t, s), 100)

	before := logSize(t, dir)
	if ok, err := s.maybeCompact(); !ok || err != nil {
		t.Fatalf("maybeCompact() = %v, %v, want true, nil", ok, err)
	}
	if after := logSize(t, dir); after >= before {
		t.Fatalf("log is %d bytes after COMPACT, expect less than %d", after, before)
	}
	if ok, _ := s.maybeCompact(); ok {
		t.Fatal("compacted again before the log doubled")
	}
	if ok, err := newServer(t).maybeCompact(); ok || err != nil {
		t.Fatalf("in-memory maybeCompact() = %v, %v, want false, nil", ok, err)
	}
}
