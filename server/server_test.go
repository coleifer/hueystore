package server

import (
	"testing"
)

func TestScript(t *testing.T) {
	steps := []struct {
		args []string
		want string
	}{
		{[]string{"PING"}, "+PONG\r\n"},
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
	}
	c := connect(t, New())
	for _, step := range steps {
		c.do(t, step.want, step.args...)
	}
}
