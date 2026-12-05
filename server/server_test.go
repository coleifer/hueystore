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
		{[]string{"BDEQ", "q1", "10"}, "$2\r\nv2\r\n"},
		{[]string{"BDEQ", "q1", "10"}, "$-1\r\n"},
		{[]string{"BDEQ", "q1", "0"}, "-ERR invalid timeout \"0\"\r\n"},
	}
	c := connect(t, New())
	for _, step := range steps {
		c.do(t, step.want, step.args...)
	}
}
