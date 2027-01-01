package server

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// line reads one line of a reply, without its ending.
func (c *client) line(t *testing.T) string {
	t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	s, err := c.r.ReadString('\n')
	if err != nil {
		t.Fatalf("reading a line: %v (got %q)", err, s)
	}
	return strings.TrimSuffix(s, "\r\n")
}

// The time, the db and client address that Redis shows, and the command. We have
// neither a db nor the address, but redis-py needs something that looks like it.
var monitorLine = regexp.MustCompile(`^\+\d+\.\d{6} \[0 0:0\] (.*)$`)

func expectMonitor(t *testing.T, c *client, want string) {
	t.Helper()
	got := c.line(t)
	m := monitorLine.FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("monitor line %q does not match %s", got, monitorLine)
	}
	if m[1] != want {
		t.Fatalf("monitor showed %s, want %s", m[1], want)
	}
}

func checkMonitors(t *testing.T, s *Server, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.mu.Lock()
		got := len(s.monitors)
		s.mu.Unlock()
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server has %d monitors, want %d", got, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func testMonitor(t *testing.T, s *Server) {
	t.Helper()
	m1, m2, c := connect(t, s), connect(t, s), connect(t, s)
	m1.do(t, "+OK\r\n", "MONITOR")
	m2.do(t, "+OK\r\n", "MONITOR")

	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	c.do(t, ":1\r\n", "QLEN", "q1") // Changes nothing, so it is not shown.
	c.do(t, "$2\r\nv1\r\n", "BDEQ", "q1", "100")
	c.do(t, "+OK\r\n", "PUT", "q1", "k", "v")
	c.do(t, "+OK\r\n", "ENQ", "q1", "5", "\x80a\r\n\"b\"")

	// Commands are shown as they are logged.
	for _, m := range []*client{m1, m2} {
		expectMonitor(t, m, `"ENQ" "q1" "0" "v1"`)
		expectMonitor(t, m, `"DEQ" "q1"`)
		expectMonitor(t, m, `"PUTAT" "q1" "k" "v" "0"`)
		expectMonitor(t, m, `"ENQ" "q1" "5" "\x80a\r\n\"b\""`)
	}
}

func TestMonitor(t *testing.T) {
	testMonitor(t, newServerAt(t, t.TempDir()))
}

func TestMonitorInMemory(t *testing.T) {
	testMonitor(t, newServer(t))
}

func TestMonitorRefusedWrite(t *testing.T) {
	s := newServerAt(t, t.TempDir())
	m, c := connect(t, s), connect(t, s)
	m.do(t, "+OK\r\n", "MONITOR")
	s.mu.Lock()
	s.log.Close()
	s.mu.Unlock()
	c.do(t, "-ERR "+writesDisabled+"\r\n", "ENQ", "q1", "0", "v1")

	m.conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if got, err := m.r.ReadString('\n'); err == nil {
		t.Fatalf("monitor showed a write that was refused: %q", got)
	}
}

func TestMonitorDisconnect(t *testing.T) {
	s := newServer(t)
	m1, m2, c := connect(t, s), connect(t, s), connect(t, s)
	m1.do(t, "+OK\r\n", "MONITOR")
	m2.do(t, "+OK\r\n", "MONITOR")
	checkMonitors(t, s, 2)
	m1.conn.Close()
	checkMonitors(t, s, 1)

	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	expectMonitor(t, m2, `"ENQ" "q1" "0" "v1"`)
}

func TestMonitorMany(t *testing.T) {
	// Monitors come and go while commands are running.
	s := newServer(t)
	c := connect(t, s)
	var ms []*client
	for range 20 {
		m := connect(t, s)
		m.send(t, "MONITOR")
		c.do(t, "+OK\r\n", "ENQ", "q1", "0", "before")
		ms = append(ms, m)
	}
	checkMonitors(t, s, 20)

	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "last")
	for _, m := range ms {
		m.expect(t, "+OK\r\n", "MONITOR")
		for !strings.HasSuffix(m.line(t), ` "last"`) {
		}
	}
	for _, m := range ms {
		m.conn.Close()
	}
	checkMonitors(t, s, 0)
}

func TestMonitorFromTheStart(t *testing.T) {
	// Once a client has its OK, it sees every command from then on.
	for range 50 {
		s := newServer(t)
		m, c := connect(t, s), connect(t, s)
		m.do(t, "+OK\r\n", "MONITOR")
		c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
		c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v2")
		expectMonitor(t, m, `"ENQ" "q1" "0" "v1"`)
		m.conn.Close()
		s.Close()
	}
}

func TestMonitorTooSlow(t *testing.T) {
	s := newServer(t)
	m, c := connect(t, s), connect(t, s)
	m.do(t, "+OK\r\n", "MONITOR")

	// Nobody is reading the monitor. Other clients must not notice.
	for range 3000 {
		c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v")
	}
	checkMonitors(t, s, 0)

	// It gets what was waiting for it, and is then told that it missed some.
	n := 0
	got := m.line(t)
	for ; strings.HasPrefix(got, "+"); got = m.line(t) {
		n++
	}
	if !strings.HasPrefix(got, "-ERR ") {
		t.Fatalf("monitor ended with %q, want an error", got)
	}
	if n == 0 || n >= 3000 {
		t.Fatalf("monitor got %d lines of 3000", n)
	}
	m.do(t, "+PONG\r\n", "PING") // The connection is still good.
}
