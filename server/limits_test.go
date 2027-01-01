package server

import (
	"strings"
	"testing"
)

// raw writes s as it is, without waiting for the server to read all of it.
func (c *client) raw(s string) {
	go c.conn.Write([]byte(s))
}

func TestLimitsBeforeAuth(t *testing.T) {
	s := newAuthServer(t, "", "s3cret")

	// The size alone is enough to refuse. The server must not wait for the
	// data.
	c := connect(t, s)
	c.raw("*1\r\n$20000\r\n")
	c.expect(t, "-ERR ", "a large argument")

	c = connect(t, s)
	c.raw("*11\r\n")
	c.expect(t, "-ERR ", "many arguments")
}

func TestLimitsAfterAuth(t *testing.T) {
	big := strings.Repeat("x", 20000)
	many := strings.Split("EADD q1"+strings.Repeat(" v", 20), " ")

	c := connect(t, newAuthServer(t, "", "s3cret"))
	c.do(t, "+OK\r\n", "AUTH", "s3cret")
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", big)
	c.do(t, ":20\r\n", many...)

	// Nor is there a limit when there is no password.
	c = connect(t, newServer(t))
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", big)
	c.do(t, ":20\r\n", many...)
}

func TestLimitsHeaderLine(t *testing.T) {
	// A line with no end, which the server must not collect forever.
	c := connect(t, newServer(t))
	c.raw("*" + strings.Repeat("1", 1<<20))
	c.expect(t, "-ERR ", "an endless line")
}
