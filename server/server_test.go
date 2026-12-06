package server

import "testing"

func TestPing(t *testing.T) {
	runScript(t, []step{
		{[]string{"PING"}, "+PONG\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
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
