package server

import (
	"bufio"
	"io"
	"net"
	"testing"
	"time"

	"cl/hueystore/resp"
)

func TestScript(t *testing.T) {
	client, conn := net.Pipe()
	defer client.Close()
	go New().serveConn(conn)

	r := bufio.NewReader(client)
	w := bufio.NewWriter(client)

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
	}
	for _, step := range steps {
		resp.WriteArray(w, len(step.args))
		for _, a := range step.args {
			resp.WriteBulk(w, []byte(a))
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		client.SetReadDeadline(time.Now().Add(time.Second))
		got := make([]byte, len(step.want))
		if _, err := io.ReadFull(r, got); err != nil {
			t.Fatalf("%q: reading reply: %v", step.args, err)
		}
		if string(got) != step.want {
			t.Fatalf("%q: got %q, want %q", step.args, got, step.want)
		}
	}
}
