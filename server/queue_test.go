package server

import (
	"testing"
	"time"

	"github.com/coleifer/hueystore/store"
)

func TestQueueScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"ENQ", "q1", "0", "v1"}, "+OK\r\n"},
		{[]string{"QLEN", "q1"}, ":1\r\n"},
		{[]string{"DEQ", "q1"}, "$2\r\nv1\r\n"},
		{[]string{"QLEN", "q1"}, ":0\r\n"},
		{[]string{"DEQ", "q1"}, "$-1\r\n"},
		{[]string{"ENQ", "q1", "1", "v2"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "10", "v3"}, "+OK\r\n"},
		{[]string{"QITEMS", "q1"}, "*2\r\n$2\r\nv3\r\n$2\r\nv2\r\n"},
		{[]string{"QITEMS", "q1", "10"}, "*2\r\n$2\r\nv3\r\n$2\r\nv2\r\n"},
		{[]string{"QITEMS", "q1", "1"}, "*1\r\n$2\r\nv3\r\n"},
		{[]string{"BDEQ", "q1", "10"}, "$2\r\nv3\r\n"},
		{[]string{"BDEQ", "q1"}, "$2\r\nv2\r\n"},
		{[]string{"BDEQ", "q1", "5"}, "$-1\r\n"},
		{[]string{"BDEQ", "q1", "-1"}, "-ERR invalid \"-1\" (must be >= 0)\r\n"},
		{[]string{"ENQ", "q1", "0", "v1"}, "+OK\r\n"},
		{[]string{"QFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"QLEN", "q1"}, ":0\r\n"},
		{[]string{"QITEMS", "q1"}, "*0\r\n"},
	})
}

func TestBdeqWake(t *testing.T) {
	s := newServer(t)
	a, b := connect(t, s), connect(t, s)

	start := time.Now()
	a.send(t, "BDEQ", "q1", "2000")
	time.Sleep(50 * time.Millisecond)
	b.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	a.expect(t, "$2\r\nv1\r\n")
	if d := time.Since(start); d > time.Second {
		t.Fatalf("BDEQ took %v, should have woken after ENQ", d)
	}
}

func TestBdeqTimeout(t *testing.T) {
	a := connect(t, newServer(t))
	start := time.Now()
	a.do(t, "$-1\r\n", "BDEQ", "q1", "50")
	if d := time.Since(start); d < 50*time.Millisecond {
		t.Fatalf("BDEQ returned after %v, before 50ms timeout", d)
	}
}

func TestBdeqDeadClient(t *testing.T) {
	s := newServer(t)
	a, b := connect(t, s), connect(t, s)
	a.send(t, "BDEQ", "q1", "5000")
	time.Sleep(50 * time.Millisecond)
	a.conn.Close()
	time.Sleep(50 * time.Millisecond)
	b.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	time.Sleep(50 * time.Millisecond)
	b.do(t, ":1\r\n", "QLEN", "q1")
}

func TestBdeqPipelined(t *testing.T) {
	s := newServer(t)
	a, b := connect(t, s), connect(t, s)
	a.send(t, "BDEQ", "q1", "2000")
	a.send(t, "PING")
	time.Sleep(50 * time.Millisecond)
	b.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	a.expect(t, "$2\r\nv1\r\n")
	a.expect(t, "+PONG\r\n")
}

func TestAck(t *testing.T) {
	s := newServer(t)
	s.lookup([]byte("q1")).leases.Add([]byte("task"), 0, 0)
	runScriptOn(t, s, []step{
		{[]string{"ACK", "q1", "1"}, ":1\r\n"},
		{[]string{"ACK", "q1", "1"}, ":0\r\n"},
		{[]string{"ACK", "q1", "0"}, "-ERR invalid \"0\" (must be >= 1)\r\n"},
	})
}

func TestLease(t *testing.T) {
	s := newServer(t)
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "v"}, "+OK\r\n"},
		{[]string{"LEASE", "q1", "0"}, "*2\r\n:1\r\n$1\r\nv\r\n"},
		{[]string{"QLEN", "q1"}, ":0\r\n"},
		{[]string{"ACK", "q1", "1"}, ":1\r\n"},
		{[]string{"LEASE", "q1", "0"}, "$-1\r\n"},
	})
}

func TestBlease(t *testing.T) {
	s := newServer(t)
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "v"}, "+OK\r\n"},
		{[]string{"BLEASE", "q1", "100"}, "*2\r\n:1\r\n$1\r\nv\r\n"},
		{[]string{"BLEASE", "q1", "10"}, "$-1\r\n"},
		{[]string{"ACK", "q1", "1"}, ":1\r\n"},
	})
}

func TestBleaseLeaseArg(t *testing.T) {
	s := newServer(t)
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "v"}, "+OK\r\n"},
		{[]string{"BLEASE", "q1", "100", "20"}, "*2\r\n:1\r\n$1\r\nv\r\n"},
	})
	time.Sleep(30 * time.Millisecond)
	s.sweepExpired()
	if n := dlqLen(s, "q1"); n != 1 {
		t.Fatalf("dlq has %d tasks, want 1", n)
	}
}

func TestBleaseWake(t *testing.T) {
	s := newServer(t)
	a, b := connect(t, s), connect(t, s)

	start := time.Now()
	a.send(t, "BLEASE", "q1", "2000")
	time.Sleep(50 * time.Millisecond)
	b.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	a.expect(t, "*2\r\n:1\r\n$2\r\nv1\r\n")
	if d := time.Since(start); d > time.Second {
		t.Fatalf("BLEASE took %v, should have woken after ENQ", d)
	}
}

func dlqLen(s *Server, name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.lookup([]byte(name)).dlq)
}

func TestDlq(t *testing.T) {
	s := newServer(t)
	s.leaseTimeout = 20 * time.Millisecond
	a := connect(t, s)
	a.do(t, "+OK\r\n", "ENQ", "q1", "1", "v1")
	a.do(t, "*2\r\n:1\r\n$2\r\nv1\r\n", "BLEASE", "q1", "1000")

	time.Sleep(30 * time.Millisecond)
	s.sweepExpired()
	if n := dlqLen(s, "q1"); n != 1 {
		t.Fatalf("dlq has %d tasks, want 1", n)
	}

	a.do(t, ":1\r\n", "ACK", "q1", "1")
	if n := dlqLen(s, "q1"); n != 0 {
		t.Fatalf("dlq has %d tasks, want 0", n)
	}
}

func TestDlqRestart(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	s.leaseTimeout = 20 * time.Millisecond
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "v1"}, "+OK\r\n"},
		{[]string{"BLEASE", "q1", "100"}, "*2\r\n:1\r\n$2\r\nv1\r\n"},
	})

	time.Sleep(30 * time.Millisecond)
	s.sweepExpired()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2 := newServerAt(t, dir)
	if n := dlqLen(s2, "q1"); n != 1 {
		t.Fatalf("dlq after restart has %d tasks, want 1", n)
	}
	runScriptOn(t, s2, []step{
		{[]string{"ACK", "q1", "1"}, ":1\r\n"},
	})
	if n := dlqLen(s2, "q1"); n != 0 {
		t.Fatalf("dlq after restart has %d tasks, want 0", n)
	}
}

func TestDlqCommands(t *testing.T) {
	s := newServer(t)
	inst := s.lookup([]byte("q1"))
	inst.dlq = append(inst.dlq,
		store.Lease{ID: 1, Value: []byte("d1"), Priority: 5},
		store.Lease{ID: 2, Value: []byte("d2"), Priority: 5})

	runScriptOn(t, s, []step{
		{[]string{"DLQLEN", "q1"}, ":2\r\n"},
		{[]string{"DLQITEMS", "q1", "1"}, "*1\r\n$2\r\nd1\r\n"},
		{[]string{"DLQREQUEUE", "q1", "1"}, ":1\r\n"},
		{[]string{"DLQLEN", "q1"}, ":1\r\n"},
		{[]string{"QLEN", "q1"}, ":1\r\n"},
		{[]string{"FLUSHALL", "q1"}, "+OK\r\n"},
		{[]string{"DLQLEN", "q1"}, ":0\r\n"},
	})
}

func TestDlqByID(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	runScriptOn(t, s, []step{
		{[]string{"DLQADD", "q1", "1", "d1", "5"}, "+OK\r\n"},
		{[]string{"DLQADD", "q1", "2", "d2", "5"}, "+OK\r\n"},
		{[]string{"DLQADD", "q1", "3", "d3", "5"}, "+OK\r\n"},
		{[]string{"DLQITEMS", "q1", "2", "1"}, "*4\r\n:1\r\n$2\r\nd1\r\n:2\r\n$2\r\nd2\r\n"},
		{[]string{"DLQITEMS", "q1", "2", "0"}, "*2\r\n$2\r\nd1\r\n$2\r\nd2\r\n"},
		{[]string{"DLQREQUEUE", "q1", "0", "2"}, ":1\r\n"},
		{[]string{"DLQREQUEUE", "q1", "0", "2"}, ":0\r\n"}, // no longer dead
		{[]string{"DLQREQUEUE", "q1", "0", "0"}, "-ERR invalid \"0\" (must be >= 1)\r\n"},
		{[]string{"ACK", "q1", "3"}, ":1\r\n"},
	})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2 := newServerAt(t, dir) // the same task is requeued by replay
	runScriptOn(t, s2, []step{
		{[]string{"DLQITEMS", "q1", "0", "1"}, "*2\r\n:1\r\n$2\r\nd1\r\n"},
		{[]string{"QITEMS", "q1"}, "*1\r\n$2\r\nd2\r\n"},
	})
}

func TestTouchCommand(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "v"}, "+OK\r\n"},
		{[]string{"BLEASE", "q1", "100", "50"}, "*2\r\n:1\r\n$1\r\nv\r\n"},
		{[]string{"TOUCH", "q1", "1", "60000"}, ":1\r\n"},
		{[]string{"TOUCH", "q1", "1", "0"}, ":1\r\n"},
		{[]string{"TOUCH", "q1", "9", "60000"}, ":0\r\n"},
	})
	time.Sleep(80 * time.Millisecond) // past the original 50ms
	s.sweepExpired()
	if n := dlqLen(s, "q1"); n != 0 {
		t.Fatalf("touched lease was dead-lettered at its old deadline")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2 := newServerAt(t, dir) // the touch survives replay
	s2.sweepExpired()
	runScriptOn(t, s2, []step{
		{[]string{"DLQLEN", "q1"}, ":0\r\n"},
		{[]string{"ACK", "q1", "1"}, ":1\r\n"},
	})
}

func TestLeaseItems(t *testing.T) {
	runScript(t, []step{
		{[]string{"LEASEITEMS", "q1"}, "*0\r\n"},
		{[]string{"LEASEADD", "q1", "7", "a", "0", "9000000000002"}, ":7\r\n"},
		{[]string{"LEASEADD", "q1", "3", "b", "0", "9000000000009"}, ":3\r\n"},
		{[]string{"LEASEADD", "q1", "5", "c", "0", "9000000000001"}, ":5\r\n"},

		// The id, the data and the deadline of each, oldest lease first.
		{[]string{"LEASEITEMS", "q1"}, "*9\r\n" +
			":3\r\n$1\r\nb\r\n:9000000000009\r\n" +
			":5\r\n$1\r\nc\r\n:9000000000001\r\n" +
			":7\r\n$1\r\na\r\n:9000000000002\r\n"},
		{[]string{"LEASEITEMS", "q1", "1"}, "*3\r\n:3\r\n$1\r\nb\r\n:9000000000009\r\n"},

		// Extending a lease changes its deadline, and it is still listed once.
		{[]string{"TOUCHAT", "q1", "3", "9000000000020"}, ":1\r\n"},
		{[]string{"ACK", "q1", "5"}, ":1\r\n"},
		{[]string{"LEASEITEMS", "q1", "10"}, "*6\r\n" +
			":3\r\n$1\r\nb\r\n:9000000000020\r\n" +
			":7\r\n$1\r\na\r\n:9000000000002\r\n"},

		{[]string{"LEASEITEMS", "q1", "-1"}, "-ERR invalid \"-1\" (must be >= 0)\r\n"},
		{[]string{"LEASEITEMS", "q2"}, "*0\r\n"},
	})
}

func TestDeqEmpty(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	c := connect(t, s)

	// A worker that polls does this all day.
	c.do(t, "$-1\r\n", "DEQ", "q1")
	if size := logSize(t, dir); size != 0 {
		t.Fatalf("log is %d bytes after DEQ on an empty queue, want 0", size)
	}

	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v2")
	c.do(t, "$2\r\nv1\r\n", "DEQ", "q1")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	runScriptOn(t, newServerAt(t, dir), []step{
		{[]string{"QITEMS", "q1"}, "*1\r\n$2\r\nv2\r\n"},
	})
}
