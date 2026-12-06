package server

import (
	"testing"
	"time"
)

func TestBdeqWake(t *testing.T) {
	s := newServer()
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
	a := connect(t, newServer())
	start := time.Now()
	a.do(t, "$-1\r\n", "BDEQ", "q1", "50")
	if d := time.Since(start); d < 50*time.Millisecond {
		t.Fatalf("BDEQ returned after %v, before 50ms timeout", d)
	}
}

func TestBdeqDeadClient(t *testing.T) {
	s := newServer()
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
	s := newServer()
	a, b := connect(t, s), connect(t, s)
	a.send(t, "BDEQ", "q1", "2000")
	a.send(t, "PING")
	time.Sleep(50 * time.Millisecond)
	b.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	a.expect(t, "$2\r\nv1\r\n")
	a.expect(t, "+PONG\r\n")
}
