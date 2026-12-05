package resp

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestReadCommand(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr error
	}{
		{"ping", "*1\r\n$4\r\nPING\r\n", []string{"PING"}, nil},
		{"get empty", "*2\r\n$3\r\nGET\r\n$0\r\n\r\n", []string{"GET", ""}, nil},
		{"get k1", "*2\r\n$3\r\nGET\r\n$2\r\nk1\r\n", []string{"GET", "k1"}, nil},
		{"embedded newline", "*1\r\n$4\r\na\r\nb\r\n", []string{"a\r\nb"}, nil},
		{"empty", "", nil, io.EOF},
		{"bad prefix", "+OK\r\n", nil, ErrProtocol},
		{"truncated", "*1", nil, io.ErrUnexpectedEOF},
		{"ends after header", "*1\r\n", nil, io.ErrUnexpectedEOF},
		{"truncated payload", "*1\r\n$4\r\nab", nil, io.ErrUnexpectedEOF},
		{"non-numeric length", "*1\r\n$x\r\n", nil, ErrProtocol},
		{"over-length", "*1\r\n$99999999999\r\n", nil, ErrProtocol},
		{"missing end", "*1\r\n$4\r\nPINGxx", nil, ErrProtocol},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReadCommand(bufio.NewReader(strings.NewReader(tc.input)))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			eq := func(g []byte, w string) bool { return string(g) == w }
			if !slices.EqualFunc(got, tc.want, eq) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWriteValues(t *testing.T) {
	tests := []struct {
		name  string
		write func(w *bufio.Writer)
		want  string
	}{
		{"ok", func(w *bufio.Writer) { WriteSimple(w, "OK") }, "+OK\r\n"},
		{"null bulk", func(w *bufio.Writer) { WriteBulk(w, nil) }, "$-1\r\n"},
		{"empty bulk", func(w *bufio.Writer) { WriteBulk(w, []byte{}) }, "$0\r\n\r\n"},
		{"bulk", func(w *bufio.Writer) { WriteBulk(w, []byte("ok\r\ngood")) }, "$8\r\nok\r\ngood\r\n"},
		{"int", func(w *bufio.Writer) { WriteInt(w, 0) }, ":0\r\n"},
		{"int neg", func(w *bufio.Writer) { WriteInt(w, -2) }, ":-2\r\n"},
		{"error", func(w *bufio.Writer) { WriteError(w, "err") }, "-ERR err\r\n"},
		{"error nls", func(w *bufio.Writer) { WriteError(w, "err\r\n") }, "-ERR err  \r\n"},
		{"array", func(w *bufio.Writer) { WriteArray(w, 2) }, "*2\r\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := bufio.NewWriter(&buf)
			tc.write(w)
			w.Flush()
			if buf.String() != tc.want {
				t.Fatalf("got %q, want %q", buf.String(), tc.want)
			}
		})
	}
}

func TestRoundTrip(t *testing.T) {
	args := [][]byte{[]byte("ENQ"), []byte("huey"), []byte("a\r\nb"), {}}
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	WriteArray(w, len(args))
	for _, b := range args {
		WriteBulk(w, b)
	}
	w.Flush()

	r := bufio.NewReader(&buf)
	cmds, err := ReadCommand(r)
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if !slices.EqualFunc(cmds, args, bytes.Equal) {
		t.Fatalf("got %q, expected %q", cmds, args)
	}
}
