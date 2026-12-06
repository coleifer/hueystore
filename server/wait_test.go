package server

import (
	"testing"
	"time"
)

func TestWaitScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"WAIT", "q1", "k", "20"}, ":0\r\n"},
		{[]string{"PUT", "q1", "k", "v"}, "+OK\r\n"},
		{[]string{"WAIT", "q1", "k", "1000"}, ":1\r\n"},
		{[]string{"WAIT", "q1", "k"}, ":1\r\n"},
		{[]string{"WAIT", "q1", "k", "-1"}, "-ERR invalid \"-1\" (must be >= 0)\r\n"},
	})
}

func TestWakeAll(t *testing.T) {
	s := newServer()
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
	a := connect(t, newServer())
	start := time.Now()
	a.do(t, ":0\r\n", "WAIT", "q1", "k", "50")
	if d := time.Since(start); d < 50*time.Millisecond {
		t.Fatalf("WAIT returned after %v, before its timeout", d)
	}
}

func TestWaitDeadClient(t *testing.T) {
	s := newServer()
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
