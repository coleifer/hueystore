package server

import (
	"log/slog"
	"testing"
)

// newEventServer returns a server holding up to maxEvents per instance. An empty
// dir means in-memory.
func newEventServer(t *testing.T, dir string, maxEvents int) *Server {
	t.Helper()
	s, err := New(Config{
		Logger:    slog.New(slog.DiscardHandler),
		Dir:       dir,
		MaxEvents: maxEvents,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestEventsScript(t *testing.T) {
	runScriptOn(t, newEventServer(t, "", 10), []step{
		{[]string{"ELEN", "q1"}, ":0\r\n"},
		{[]string{"EREAD", "q1", "0"}, "*1\r\n:0\r\n"},

		{[]string{"EADD", "q1", "a"}, ":1\r\n"},
		{[]string{"EADD", "q1", "b", "c"}, ":3\r\n"},
		{[]string{"ELEN", "q1"}, ":3\r\n"},

		// The number of the last event, then the events after the given one.
		{[]string{"EREAD", "q1", "0"}, "*4\r\n:3\r\n$1\r\na\r\n$1\r\nb\r\n$1\r\nc\r\n"},
		{[]string{"EREAD", "q1", "2"}, "*2\r\n:3\r\n$1\r\nc\r\n"},
		{[]string{"EREAD", "q1", "3"}, "*1\r\n:3\r\n"},
		{[]string{"EREAD", "q1", "99"}, "*1\r\n:3\r\n"},
		{[]string{"EREAD", "q1", "-1"}, "-ERR invalid \"-1\" (must be >= 0)\r\n"},
		{[]string{"EADD", "q1"}, "-ERR wrong number of arguments for \"EADD\", expected 3\r\n"},

		// Each instance has its own.
		{[]string{"EADD", "q2", "z"}, ":1\r\n"},
		{[]string{"ELEN", "q1"}, ":3\r\n"},

		{[]string{"EFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"ELEN", "q1"}, ":0\r\n"},
		{[]string{"EADD", "q1", "d"}, ":4\r\n"},

		{[]string{"FLUSHALL", "q1"}, "+OK\r\n"},
		{[]string{"ELEN", "q1"}, ":0\r\n"},
		{[]string{"ELEN", "q2"}, ":1\r\n"},
	})
}

func TestEventsMax(t *testing.T) {
	runScriptOn(t, newEventServer(t, "", 2), []step{
		{[]string{"EADD", "q1", "a", "b", "c"}, ":3\r\n"},
		{[]string{"ELEN", "q1"}, ":2\r\n"},
		{[]string{"EREAD", "q1", "0"}, "*3\r\n:3\r\n$1\r\nb\r\n$1\r\nc\r\n"},
	})
}

func TestEventsDisabled(t *testing.T) {
	// Holding no events is not an error. Clients can keep sending them.
	runScriptOn(t, newEventServer(t, "", 0), []step{
		{[]string{"EADD", "q1", "a", "b"}, ":2\r\n"},
		{[]string{"ELEN", "q1"}, ":0\r\n"},
		{[]string{"EREAD", "q1", "0"}, "*1\r\n:2\r\n"},
	})
}

func TestEventsNotDurable(t *testing.T) {
	dir := t.TempDir()
	s := newEventServer(t, dir, 10)
	c := connect(t, s)
	c.do(t, ":2\r\n", "EADD", "q1", "a", "b")
	c.do(t, "+OK\r\n", "EFLUSH", "q1")
	c.do(t, ":3\r\n", "EADD", "q1", "c")
	if size := logSize(t, dir); size != 0 {
		t.Fatalf("log is %d bytes, events should not be logged", size)
	}

	// Compaction writes a snapshot, which should not mention them either.
	c.do(t, "+OK\r\n", "COMPACT")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	runScriptOn(t, newEventServer(t, dir, 10), []step{
		{[]string{"ELEN", "q1"}, ":0\r\n"},
		{[]string{"EREAD", "q1", "3"}, "*1\r\n:0\r\n"},
	})
}
