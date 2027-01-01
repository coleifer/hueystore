package server

import (
	"log/slog"
	"testing"
)

const (
	noAuth    = "-NOAUTH Authentication required.\r\n"
	wrongPass = "-WRONGPASS invalid password\r\n"
)

// newAuthServer returns a server that requires password. An empty dir means
// in-memory.
func newAuthServer(t *testing.T, dir, password string) *Server {
	t.Helper()
	s, err := New(Config{
		Logger:   slog.New(slog.DiscardHandler),
		Dir:      dir,
		Password: password,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestAuth(t *testing.T) {
	runScriptOn(t, newAuthServer(t, "", "s3cret"), []step{
		// Nothing works before AUTH, and nothing says which commands exist.
		{[]string{"PING"}, noAuth},
		{[]string{"ENQ", "q1", "0", "v1"}, noAuth},
		{[]string{"BDEQ", "q1", "10"}, noAuth},
		{[]string{"NOPE"}, noAuth},

		{[]string{"AUTH", "wrong"}, wrongPass},
		{[]string{"AUTH", "s3cre"}, wrongPass},
		{[]string{"AUTH", ""}, wrongPass},
		{[]string{"PING"}, noAuth},

		{[]string{"AUTH", "s3cret"}, "+OK\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
		{[]string{"QLEN", "q1"}, ":0\r\n"}, // The ENQ above was refused.
		{[]string{"ENQ", "q1", "0", "v1"}, "+OK\r\n"},
		{[]string{"BDEQ", "q1", "10"}, "$2\r\nv1\r\n"},
	})
}

func TestAuthForms(t *testing.T) {
	s := newAuthServer(t, "", "s3cret")

	// Clients may send a username, which is ignored.
	runScriptOn(t, s, []step{
		{[]string{"AUTH", "someone", "wrong"}, wrongPass},
		{[]string{"AUTH", "s3cret", "wrong"}, wrongPass},
		{[]string{"AUTH", "someone", "s3cret"}, "+OK\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
	})
	runScriptOn(t, s, []step{
		{[]string{"auth", "s3cret"}, "+OK\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
	})

	connect(t, s).do(t, "-ERR ", "AUTH")
	connect(t, s).do(t, "-ERR ", "AUTH", "a", "s3cret", "b")
}

func TestAuthPerConnection(t *testing.T) {
	s := newAuthServer(t, "", "s3cret")
	a, b := connect(t, s), connect(t, s)
	a.do(t, "+OK\r\n", "AUTH", "s3cret")
	b.do(t, noAuth, "PING")
	a.do(t, "+PONG\r\n", "PING")
}

func TestAuthNoPassword(t *testing.T) {
	// The wording is Redis's. redis-py looks for it.
	runScript(t, []step{
		{[]string{"PING"}, "+PONG\r\n"},
		{[]string{"AUTH", "x"}, "-ERR Client sent AUTH, but no password is set\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
	})
}

func TestAuthNotLogged(t *testing.T) {
	dir := t.TempDir()
	s := newAuthServer(t, dir, "s3cret")
	runScriptOn(t, s, []step{
		{[]string{"ENQ", "q1", "0", "v1"}, noAuth},
		{[]string{"AUTH", "wrong"}, wrongPass},
		{[]string{"AUTH", "s3cret"}, "+OK\r\n"},
	})
	if size := logSize(t, dir); size != 0 {
		t.Fatalf("log is %d bytes, want 0", size)
	}
}
