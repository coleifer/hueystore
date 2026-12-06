package server

import (
	"testing"
)

type step struct {
	args []string
	want string
}

func runScript(t *testing.T, script []step) {
	t.Helper()
	c := connect(t, newServer())
	for _, st := range script {
		c.do(t, st.want, st.args...)
	}
}

func TestPing(t *testing.T) {
	runScript(t, []step{
		{[]string{"PING"}, "+PONG\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
	})
}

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

func TestScheduleScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"SADD", "q1", "30", "i1"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "10", "i2"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "20", "i3"}, "+OK\r\n"},
		{[]string{"SLEN", "q1"}, ":3\r\n"},
		{[]string{"SITEMS", "q1"}, "*3\r\n$2\r\ni2\r\n$2\r\ni3\r\n$2\r\ni1\r\n"},
		{[]string{"SITEMS", "q1", "1"}, "*1\r\n$2\r\ni2\r\n"},
		{[]string{"SREAD", "q1", "15"}, "*1\r\n$2\r\ni2\r\n"},
		{[]string{"SADD", "q1", "20", "i4"}, "+OK\r\n"},
		{[]string{"SREAD", "q1", "20"}, "*2\r\n$2\r\ni3\r\n$2\r\ni4\r\n"},
		{[]string{"SLEN", "q1"}, ":1\r\n"},
		{[]string{"SFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"SLEN", "q1"}, ":0\r\n"},
		{[]string{"SITEMS", "q1"}, "*0\r\n"},
	})
}

func TestKVScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"PUT", "q1", "k1", "v1"}, "+OK\r\n"},
		{[]string{"PEEK", "q1", "k1"}, "$2\r\nv1\r\n"},
		{[]string{"PUT", "q1", "k2", "v\r\n2"}, "+OK\r\n"},
		{[]string{"POP", "q1", "k2"}, "$4\r\nv\r\n2\r\n"},
		{[]string{"POP", "q1", "k2"}, "$-1\r\n"},
		{[]string{"RITEMS", "q1"}, "*2\r\n$2\r\nk1\r\n$2\r\nv1\r\n"},
		{[]string{"RLEN", "q1"}, ":1\r\n"},
		{[]string{"DEL", "q1", "k1"}, ":1\r\n"},
		{[]string{"DEL", "q1", "k1"}, ":0\r\n"},
		{[]string{"RLEN", "q1"}, ":0\r\n"},
		{[]string{"PUT", "q1", "k1", "v1"}, "+OK\r\n"},
		{[]string{"HAS", "q1", "k1"}, ":1\r\n"},
		{[]string{"HAS", "q1", "k2"}, ":0\r\n"},
		{[]string{"PUTNX", "q1", "k1", "v1-x"}, ":0\r\n"},
		{[]string{"PUTNX", "q1", "k2", "v2"}, ":1\r\n"},
		{[]string{"MPEEK", "q1", "k1", "x", "k2"}, "*3\r\n$2\r\nv1\r\n$-1\r\n$2\r\nv2\r\n"},
		{[]string{"RFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"RLEN", "q1"}, ":0\r\n"},
	})
}

func TestCounterScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"INCR", "q1", "c1", "1"}, ":1\r\n"},
		{[]string{"INCR", "q1", "c1", "-2"}, ":-1\r\n"},
		{[]string{"INCR", "q1", "c1", "0"}, ":-1\r\n"},
		{[]string{"INCR", "q1", "c2", "0"}, ":0\r\n"},
		{[]string{"CDEL", "q1", "c1"}, "+OK\r\n"},
		{[]string{"INCR", "q1", "c1", "0"}, ":0\r\n"},
		{[]string{"INCR", "q1", "c1", "100"}, ":100\r\n"},
		{[]string{"CFLUSH", "q1"}, "+OK\r\n"},
		{[]string{"INCR", "q1", "c1", "0"}, ":0\r\n"},
	})
}

func TestFlushScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"ENQ", "q1", "10", "v1"}, "+OK\r\n"},
		{[]string{"PUT", "q1", "k1", "v1"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "10", "i1"}, "+OK\r\n"},
		{[]string{"INCR", "q1", "c1", "1"}, ":1\r\n"},
		{[]string{"FLUSHALL", "q1"}, "+OK\r\n"},
		{[]string{"QLEN", "q1"}, ":0\r\n"},
		{[]string{"SLEN", "q1"}, ":0\r\n"},
		{[]string{"RLEN", "q1"}, ":0\r\n"},
		{[]string{"INCR", "q1", "c1", "0"}, ":0\r\n"},
	})
}

func TestArgCheck(t *testing.T) {
	runScript(t, []step{
		{[]string{"DEQ"}, "-ERR wrong number of arguments for \"DEQ\", expected 2\r\n"},
		{[]string{"ENQ", "q1", "0", "v1", "x"}, "-ERR wrong number of arguments for \"ENQ\", expected at most 4\r\n"},
		{[]string{"BDEQ", "q1", "1", "x"}, "-ERR wrong number of arguments for \"BDEQ\", expected at most 3\r\n"},
		{[]string{"QITEMS", "q1", "1", "x"}, "-ERR wrong number of arguments for \"QITEMS\", expected at most 3\r\n"},
	})
}
