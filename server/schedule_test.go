package server

import "testing"

func TestScheduleScript(t *testing.T) {
	runScript(t, []step{
		{[]string{"SADD", "q1", "30", "i1"}, "+OK\r\n"},
		{[]string{"SADD", "q1", "10", "i2", "10"}, "+OK\r\n"},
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

func TestScheduleBadPriority(t *testing.T) {
	runScript(t, []step{
		{[]string{"SADD", "q1", "30", "i1", "x"}, "-ERR invalid float \"x\"\r\n"},
		{[]string{"SADD", "q1", "30", "i1", "1", "too many"}, "-ERR wrong number of arguments for \"SADD\", expected at most 5\r\n"},
		{[]string{"SLEN", "q1"}, ":0\r\n"},
	})
}
