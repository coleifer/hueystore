package server

import (
	"io"
	"strconv"
	"strings"
	"testing"
	"time"
)

// info runs INFO and returns its lines as a map, leaving out the headings.
func (c *client) info(t *testing.T) map[string]string {
	t.Helper()
	c.send(t, "INFO")
	c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	header, err := c.r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	size, err := strconv.Atoi(strings.Trim(header, "$\r\n"))
	if err != nil {
		t.Fatalf("INFO replied %q, want a bulk string", header)
	}
	body := make([]byte, size+2)
	if _, err := io.ReadFull(c.r, body); err != nil {
		t.Fatal(err)
	}

	lines := make(map[string]string)
	for _, line := range strings.Split(string(body), "\r\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			t.Fatalf("INFO line %q is not key:value", line)
		}
		lines[key] = value
	}
	return lines
}

func checkInfo(t *testing.T, info map[string]string, key, want string) {
	t.Helper()
	if got, ok := info[key]; !ok || got != want {
		t.Fatalf("INFO %s = %q (present: %v), want %q", key, got, ok, want)
	}
}

func TestInfoInstances(t *testing.T) {
	s := newEventServer(t, "", 10)
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "a"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "0", "b"}, "+OK\r\n"},
		{[]string{"ENQ", "q1", "0", "c"}, "+OK\r\n"},
		{[]string{"BLEASE", "q1", "10"}, "*2\r\n:1\r\n$1\r\na\r\n"},
		{[]string{"SADD", "q1", "10", "s"}, "+OK\r\n"},
		{[]string{"DLQADD", "q1", "9", "d", "0"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "k1", "v"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "k2", "v"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "k3", "v"}, "+OK\r\n"},
		{[]string{"EADD", "q1", "1", "2", "3", "4"}, ":4\r\n"},
		{[]string{"MARK", "q1", "t1", "x"}, "+OK\r\n"},
		{[]string{"ENQ", "q2", "0", "a"}, "+OK\r\n"},
	})
	info := connect(t, s).info(t)
	checkInfo(t, info, "instance_q1",
		"queue=2,schedule=1,leases=1,dlq=1,results=3,events=4,running=1,waiting=0")
	checkInfo(t, info, "instance_q2",
		"queue=1,schedule=0,leases=0,dlq=0,results=0,events=0,running=0,waiting=0")
}

func TestInfoWaiting(t *testing.T) {
	s := newServer(t)
	a, b, c := connect(t, s), connect(t, s), connect(t, s)
	a.send(t, "BDEQ", "q1", "2000")
	b.send(t, "BLEASE", "q1", "2000")
	time.Sleep(50 * time.Millisecond)
	checkInfo(t, c.info(t), "instance_q1",
		"queue=0,schedule=0,leases=0,dlq=0,results=0,events=0,running=0,waiting=2")
}

func TestInfoInstanceName(t *testing.T) {
	// Django projects are named for their database by default.
	c := connect(t, newServer(t))
	c.do(t, ":0\r\n", "QLEN", "/srv/a:b,c=d\r\n.db")
	info := c.info(t)
	if _, ok := info["instance_%2Fsrv%2Fa%3Ab%2Cc%3Dd%0D%0A.db"]; !ok {
		t.Fatalf("name is not escaped: %q", info)
	}
}

func TestInfoServer(t *testing.T) {
	s := newServer(t)
	a, b := connect(t, s), connect(t, s)
	a.do(t, "+PONG\r\n", "PING")
	b.do(t, "+PONG\r\n", "PING")

	info := a.info(t)
	checkInfo(t, info, "clients", "2")
	checkInfo(t, info, "commands", "3") // INFO counts itself.
	checkInfo(t, info, "uptime_seconds", "0")
	checkInfo(t, info, "log_bytes", "0")
	checkInfo(t, info, "writes_disabled", "0")

	// Commands that fail count too.
	a.do(t, "-ERR unknown command \"NOPE\"\r\n", "NOPE")
	checkInfo(t, a.info(t), "commands", "5")

	b.conn.Close()
	deadline := time.Now().Add(time.Second)
	for a.info(t)["clients"] != "1" {
		if time.Now().After(deadline) {
			t.Fatal("a client that disconnected is still counted")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestInfoLog(t *testing.T) {
	dir := t.TempDir()
	s := newServerAt(t, dir)
	c := connect(t, s)
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	info := c.info(t)
	checkInfo(t, info, "log_bytes", strconv.FormatInt(logSize(t, dir), 10))
	checkInfo(t, info, "writes_disabled", "0")

	s.mu.Lock()
	s.log.Close()
	s.mu.Unlock()
	c.do(t, "-ERR "+writesDisabled+"\r\n", "ENQ", "q1", "0", "v2")
	checkInfo(t, c.info(t), "writes_disabled", "1")
}
