package server

import (
	"testing"
	"time"
)

func TestScheduleScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"SADD", "q1", "30", "i1"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "10", "i2", "10"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "20", "i3"}, "+OK\r\n"},
		{[]string{"SLEN", "q1"}, ":3\r\n"},
		{[]string{"SITEMS", "q1"}, "*3\r\n$2\r\ni2\r\n$2\r\ni3\r\n$2\r\ni1\r\n"},
		{[]string{"SITEMS", "q1", "1"}, "*1\r\n$2\r\ni2\r\n"},
		{[]string{"SREAD", "q1", "15"}, "*1\r\n$2\r\ni2\r\n"},
		{[]string{"SADD", "q1", "20", "i4"}, "+OK\r\n"},
		{[]string{"SREAD", "q1", "20"}, "*2\r\n$2\r\ni3\r\n$2\r\ni4\r\n"},
		{[]string{"SLEN", "q1"}, ":1\r\n"},
		{[]string{"SFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"SLEN", "q1"}, ":0\r\n"},
		{[]string{"SITEMS", "q1"}, "*0\r\n"},
	})
}

func TestScheduleBadPriority(t *testing.T) {
	runScript(t, []step{
		{[]string{"SADD", "q1", "30", "i1", "x"}, "-ERR invalid float \"x\"\r\n"},
		{[]string{"SADD", "q1", "30", "i1", "1", "too many"}, "-ERR wrong number of arguments for \"SADD\", expected at most 5\r\n"},
		{[]string{"SLEN", "q1"}, ":0\r\n"},
	})
}

func TestScheduleMove(t *testing.T) {
	runScript(t, []step{
		{[]string{"SADD", "q1", "10", "a", "1"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "20", "b", "1"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "30", "c", "10"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "20", "d", "10"}, "+OK\r\n"},
		{[]string{"SMOVE", "q1", "20"}, "*3\r\n$1\r\na\r\n$1\r\nb\r\n$1\r\nd\r\n"},
		{[]string{"QITEMS", "q1"}, "*3\r\n$1\r\nd\r\n$1\r\na\r\n$1\r\nb\r\n"},
		{[]string{"SLEN", "q1"}, ":1\r\n"},
		{[]string{"SMOVE", "q1", "20"}, "*0\r\n"},
		{[]string{"SMOVE", "q1", "x"}, "-ERR invalid \"x\" (must be >= 0)\r\n"},
	})
}

func TestScheduleMoveWake(t *testing.T) {
	s := newServer(t)
	a, b := connect(t, s), connect(t, s)

	start := time.Now()
	a.send(t, "BDEQ", "q1", "2000")
	time.Sleep(50 * time.Millisecond)
	b.do(t, "+OK\r\n", "SADD", "q1", "10", "v1")
	b.do(t, "*1\r\n$2\r\nv1\r\n", "SMOVE", "q1", "10")
	a.expect(t, "$2\r\nv1\r\n")
	// BDEQ looks at the queue once more when it times out, so only the
	// elapsed time shows that SMOVE woke it.
	if d := time.Since(start); d > time.Second {
		t.Fatalf("BDEQ took %v, should have woken after SMOVE", d)
	}
}

func TestScheduleMoveRestart(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	runScriptOn(t, s, []step{
		{[]string{"SADD", "q1", "10", "v1", "3"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "20", "v2"}, "+OK\r\n"},
		{[]string{"SMOVE", "q1", "10"}, "*1\r\n$2\r\nv1\r\n"},
	})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	runScriptOn(t, newServerAt(t, dir), []step{
		{[]string{"QITEMS", "q1"}, "*1\r\n$2\r\nv1\r\n"},
		{[]string{"SITEMS", "q1"}, "*1\r\n$2\r\nv2\r\n"},
	})
}

func TestScheduleMoveNothingDue(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	c := connect(t, s)
	c.do(t, "+OK\r\n", "SADD", "q1", "20", "v1")

	// A move that finds nothing due, or fails, leaves the log alone.
	before := logSize(t, dir)
	c.do(t, "*0\r\n", "SMOVE", "q1", "10")
	c.do(t, "*0\r\n", "SMOVE", "q2", "10")
	c.do(t, "-ERR invalid \"x\" (must be >= 0)\r\n", "SMOVE", "q1", "x")
	if after := logSize(t, dir); after != before {
		t.Fatalf("log grew from %d to %d bytes with nothing due", before, after)
	}

	// A move that finds work is logged, and the record replays.
	c.do(t, "*1\r\n$2\r\nv1\r\n", "SMOVE", "q1", "20")
	if after := logSize(t, dir); after <= before {
		t.Fatalf("log is %d bytes after a move, want more than %d", after, before)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	runScriptOn(t, newServerAt(t, dir), []step{
		{[]string{"QITEMS", "q1"}, "*1\r\n$2\r\nv1\r\n"},
		{[]string{"SLEN", "q1"}, ":0\r\n"},
	})
}
