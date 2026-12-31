package server

import (
	"testing"
	"time"
)

func TestMarksScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"MARKS", "q1"}, "*0\r\n"},
		{[]string{"MARK", "q1", "t2", "b"}, "+OK\r\n"},
		{[]string{"MARK", "q1", "t1", "a", "60000"}, "+OK\r\n"},

		// Sorted by key.
		{[]string{"MARKS", "q1"}, "*4\r\n$2\r\nt1\r\n$1\r\na\r\n$2\r\nt2\r\n$1\r\nb\r\n"},

		// Marking again replaces the value.
		{[]string{"MARK", "q1", "t1", "c"}, "+OK\r\n"},
		{[]string{"UNMARK", "q1", "t2"}, ":1\r\n"},
		{[]string{"UNMARK", "q1", "t2"}, ":0\r\n"},
		{[]string{"MARKS", "q1"}, "*2\r\n$2\r\nt1\r\n$1\r\nc\r\n"},

		{[]string{"MARK", "q1", "t3", "d", "x"}, "-ERR invalid \"x\" (must be >= 0)\r\n"},
		{[]string{"MARKS", "q1"}, "*2\r\n$2\r\nt1\r\n$1\r\nc\r\n"},

		// Marks are kept apart from results, and from other instances.
		{[]string{"RLEN", "q1"}, ":0\r\n"},
		{[]string{"RFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"MARKS", "q2"}, "*0\r\n"},
		{[]string{"MARKS", "q1"}, "*2\r\n$2\r\nt1\r\n$1\r\nc\r\n"},

		{[]string{"FLUSHALL", "q1"}, "+OK\r\n"},
		{[]string{"MARKS", "q1"}, "*0\r\n"},
	})
}

func TestMarksExpire(t *testing.T) {
	s := newServer(t)
	c := connect(t, s)
	c.do(t, "+OK\r\n", "MARK", "q1", "t1", "a", "10")
	time.Sleep(30 * time.Millisecond)
	c.do(t, "*0\r\n", "MARKS", "q1")

	// The sweeper frees expired marks, so none are left to sweep here.
	s.sweepExpired()
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := s.instances["q1"].marks.Sweep(); n != 0 {
		t.Fatalf("%d expired marks left behind by the sweeper", n)
	}
}

func TestMarksNotDurable(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	c := connect(t, s)
	c.do(t, "+OK\r\n", "MARK", "q1", "t1", "a")
	c.do(t, "+OK\r\n", "MARK", "q1", "t2", "b")
	c.do(t, ":1\r\n", "UNMARK", "q1", "t2")
	if size := logSize(t, dir); size != 0 {
		t.Fatalf("log is %d bytes, marks should not be logged", size)
	}

	c.do(t, "+OK\r\n", "COMPACT")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	runScriptOn(t, newServerAt(t, dir), []step{
		{[]string{"MARKS", "q1"}, "*0\r\n"},
	})
}
