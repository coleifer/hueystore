package server

import (
	"testing"
	"time"
)

func TestKVScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"PUT", "q1", "k1", "v1"}, "+OK\r\n"},
		{[]string{"PEEK", "q1", "k1"}, "$2\r\nv1\r\n"},
		{[]string{"PUT", "q1", "k2", "v\r\n2"}, "+OK\r\n"},
		{[]string{"POP", "q1", "k2"}, "$4\r\nv\r\n2\r\n"},
		{[]string{"POP", "q1", "k2"}, "$-1\r\n"},
		{[]string{"RITEMS", "q1"}, "*2\r\n$2\r\nk1\r\n$2\r\nv1\r\n"},
		{[]string{"RLEN", "q1"}, ":1\r\n"},
		{[]string{"DEL", "q1", "k1"}, ":1\r\n"},
		{[]string{"DEL", "q1", "k1"}, ":0\r\n"},
		{[]string{"RLEN", "q1"}, ":0\r\n"},
		{[]string{"PUT", "q1", "k1", "v1"}, "+OK\r\n"},
		{[]string{"HAS", "q1", "k1"}, ":1\r\n"},
		{[]string{"HAS", "q1", "k2"}, ":0\r\n"},
		{[]string{"PUTNX", "q1", "k1", "v1-x"}, ":0\r\n"},
		{[]string{"PUTNX", "q1", "k2", "v2"}, ":1\r\n"},
		{[]string{"MPEEK", "q1", "k1", "x", "k2"}, "*3\r\n$2\r\nv1\r\n$-1\r\n$2\r\nv2\r\n"},
		{[]string{"RFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"RLEN", "q1"}, ":0\r\n"},
	})
}

func TestKVTTL(t *testing.T) {
	c := connect(t, newServer(t))
	c.do(t, "+OK\r\n", "PUT", "q1", "k", "v", "30")
	c.do(t, "$1\r\nv\r\n", "PEEK", "q1", "k")
	c.do(t, ":0\r\n", "PUTNX", "q1", "k", "v2")
	time.Sleep(50 * time.Millisecond)
	c.do(t, "$-1\r\n", "PEEK", "q1", "k")
	c.do(t, ":0\r\n", "HAS", "q1", "k")
	c.do(t, ":1\r\n", "PUTNX", "q1", "k", "v2")
	c.do(t, "$2\r\nv2\r\n", "PEEK", "q1", "k")
}

func TestRestartExpiry(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	runScriptOn(t, s, []step{
		{[]string{"PUT", "q1", "short", "v", "30"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "keep", "v"}, "+OK\r\n"},
	})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	runScriptOn(t, newServerAt(t, dir), []step{
		{[]string{"HAS", "q1", "short"}, ":0\r\n"},
		{[]string{"HAS", "q1", "keep"}, ":1\r\n"},
	})
}

func TestCounterScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"INCR", "q1", "c1", "1"}, ":1\r\n"},
		{[]string{"INCR", "q1", "c1", "-2"}, ":-1\r\n"},
		{[]string{"INCR", "q1", "c1", "0"}, ":-1\r\n"},
		{[]string{"INCR", "q1", "c2", "0"}, ":0\r\n"},
		{[]string{"CDEL", "q1", "c1"}, "+OK\r\n"},
		{[]string{"INCR", "q1", "c1", "0"}, ":0\r\n"},
		{[]string{"INCR", "q1", "c1", "100"}, ":100\r\n"},
		{[]string{"CFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"INCR", "q1", "c1", "0"}, ":0\r\n"},
	})
}

func TestWaitScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"WAIT", "q1", "k", "20"}, ":0\r\n"},
		{[]string{"PUT", "q1", "k", "v"}, "+OK\r\n"},
		{[]string{"WAIT", "q1", "k", "1000"}, ":1\r\n"},
		{[]string{"WAIT", "q1", "k"}, ":1\r\n"},
		{[]string{"WAIT", "q1", "k", "-1"}, "-ERR invalid \"-1\" (must be >= 0)\r\n"},
	})
}

func TestWaitWakeAll(t *testing.T) {
	s := newServer(t)
	a, b, c := connect(t, s), connect(t, s), connect(t, s)
	start := time.Now()
	a.send(t, "WAIT", "q1", "k", "2000")
	b.send(t, "WAIT", "q1", "k", "2000")
	time.Sleep(50 * time.Millisecond)
	c.do(t, "+OK\r\n", "PUT", "q1", "k", "v")
	a.expect(t, ":1\r\n")
	b.expect(t, ":1\r\n")
	if d := time.Since(start); d > time.Second {
		t.Fatalf("WAIT took %v, should have woken after PUT", d)
	}
}

func TestWaitTimeout(t *testing.T) {
	a := connect(t, newServer(t))
	start := time.Now()
	a.do(t, ":0\r\n", "WAIT", "q1", "k", "50")
	if d := time.Since(start); d < 50*time.Millisecond {
		t.Fatalf("WAIT returned after %v, before its timeout", d)
	}
}

func TestWaitDeadClient(t *testing.T) {
	s := newServer(t)
	a, b := connect(t, s), connect(t, s)
	a.send(t, "WAIT", "q1", "k", "5000")
	time.Sleep(50 * time.Millisecond)
	a.conn.Close()
	time.Sleep(50 * time.Millisecond)
	s.mu.Lock()
	n := len(s.instances["q1"].keyWaiters)
	s.mu.Unlock()
	if n != 0 {
		t.Fatalf("dead client left %d key waiter lists behind", n)
	}
	b.do(t, "+OK\r\n", "PUT", "q1", "k", "v")
}

func TestRemoveMissingKey(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	c := connect(t, s)
	c.do(t, "+OK\r\n", "PUT", "q1", "dead", "x", "10")
	c.do(t, "+OK\r\n", "PUT", "q1", "k1", "v1")
	c.do(t, "+OK\r\n", "PUT", "q1", "k2", "v2")
	time.Sleep(30 * time.Millisecond)

	// Removing a key that is missing or expired leaves the log alone.
	before := logSize(t, dir)
	c.do(t, "$-1\r\n", "POP", "q1", "nope")
	c.do(t, ":0\r\n", "DEL", "q1", "nope")
	c.do(t, "$-1\r\n", "POP", "q1", "dead")
	c.do(t, ":0\r\n", "DEL", "q1", "dead")
	if after := logSize(t, dir); after != before {
		t.Fatalf("log grew from %d to %d bytes with nothing removed", before, after)
	}

	// Removing one that exists is logged, and the record replays.
	c.do(t, "$2\r\nv1\r\n", "POP", "q1", "k1")
	c.do(t, ":1\r\n", "DEL", "q1", "k2")
	c.do(t, ":0\r\n", "RLEN", "q1")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	runScriptOn(t, newServerAt(t, dir), []step{
		{[]string{"RLEN", "q1"}, ":0\r\n"},
	})
}

func TestRemoveKeyWritesDisabled(t *testing.T) {
	s := newServerAt(t, t.TempDir())
	c := connect(t, s)
	c.do(t, "+OK\r\n", "PUT", "q1", "k", "v")
	s.mu.Lock()
	s.log.Close()
	s.mu.Unlock()

	// A removal that cannot be logged must not happen.
	c.do(t, "-ERR "+writesDisabled+"\r\n", "POP", "q1", "k")
	c.do(t, "-ERR "+writesDisabled+"\r\n", "DEL", "q1", "k")
	c.do(t, "$1\r\nv\r\n", "PEEK", "q1", "k")
}
