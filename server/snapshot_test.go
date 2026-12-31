package server

import (
	"bytes"
	"slices"
	"testing"
	"time"
)

func takeSnapshot(s *Server) [][][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

func joined(cmds [][][]byte) []string {
	var out []string
	for _, args := range cmds {
		out = append(out, string(bytes.Join(args, []byte(" "))))
	}
	return out
}

func TestSnapshot(t *testing.T) {
	s1 := newServer(t)
	runScriptOn(t, s1, []step{
		// Queue.
		{[]string{"ENQ", "q1", "0", "low"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "5", "high"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "0", "low2"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "0.1", "frac"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "-3", "neg"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "0", "a\r\nb"}, "+OK\r\n"},

		// Leases. We'll hold 1, ack 2 and send 3 to DLQ.
		{[]string{"BLEASE", "q1", "100"}, "*2\r\n:1\r\n$4\r\nhigh\r\n"},
		{[]string{"BLEASE", "q1", "100"}, "*2\r\n:2\r\n$4\r\nfrac\r\n"},
		{[]string{"ACK", "q1", "2"}, ":1\r\n"},
		{[]string{"BLEASE", "q1", "100", "1"}, "*2\r\n:3\r\n$3\r\nlow\r\n"},

		// Schedule.
		{[]string{"SADD", "q1", "20", "s1"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "10", "s2", "10"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "10", "s3"}, "+OK\r\n"},

		// KV. No ttl, ttl, and expired.
		{[]string{"PUT", "q1", "k1", "v1"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "k2", "v2", "60000"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "dead", "x", "1"}, "+OK\r\n"},

		// Counters.
		{[]string{"INCR", "q1", "c1", "5"}, ":5\r\n"},
		{[]string{"INCR", "q1", "c2", "2"}, ":2\r\n"},
		{[]string{"INCR", "q1", "c2", "-2"}, ":0\r\n"},
		{[]string{"INCR", "q1", "c3", "-1"}, ":-1\r\n"},

		{[]string{"ENQ", "q2", "0", "other"}, "+OK\r\n"},
		{[]string{"PUT", "q2", "k3", "v3"}, "+OK\r\n"},
	})
	time.Sleep(10 * time.Millisecond)
	s1.sweepExpired() // lease 3 -> DLQ, dead key removed.

	cmds := takeSnapshot(s1)
	s2 := newServer(t)
	s2.mu.Lock()
	err := s2.apply(cmds)
	s2.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if a, b := joined(cmds), joined(takeSnapshot(s2)); !slices.Equal(a, b) {
		t.Fatalf("snapshot after apply differs:\n got %q\nwant %q", b, a)
	}

	runScriptOn(t, s2, []step{
		{[]string{"ACK", "q1", "1"}, ":1\r\n"},
		{[]string{"DLQLEN", "q1"}, ":1\r\n"},
		{[]string{"BLEASE", "q1", "100"}, "*2\r\n:4\r\n$4\r\nlow2\r\n"},
		{[]string{"HAS", "q1", "dead"}, ":0\r\n"},
		{[]string{"INCR", "q1", "c2", "0"}, ":0\r\n"},
		{[]string{"QLEN", "q2"}, ":1\r\n"},

		// s2 passes the older priority 0 tasks only if its priority
		// survived the snapshot.
		{[]string{"SMOVE", "q1", "10"}, "*2\r\n$2\r\ns2\r\n$2\r\ns3\r\n"},
		{[]string{"QITEMS", "q1", "1"}, "*1\r\n$2\r\ns2\r\n"},
	})
}
