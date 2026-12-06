package aof

import (
	"os"
	"path/filepath"
	"testing"
)

func appendCmd(t *testing.T, l *Log, args ...string) {
	t.Helper()
	bargs := make([][]byte, 0, len(args))
	for _, arg := range args {
		bargs = append(bargs, []byte(arg))
	}
	if err := l.Append(bargs); err != nil {
		t.Fatal(err)
	}
}

func TestAppend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.aof")

	l, err := Open(path, FsyncEverySecond)
	if err != nil {
		t.Fatal(err)
	}

	appendCmd(t, l, "ENQ", "q1", "1", "v1")
	appendCmd(t, l, "ENQ", "q1", "10", "v2")
	appendCmd(t, l, "DEQ", "q1")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	want := "*4\r\n$3\r\nENQ\r\n$2\r\nq1\r\n$1\r\n1\r\n$2\r\nv1\r\n" +
		"*4\r\n$3\r\nENQ\r\n$2\r\nq1\r\n$2\r\n10\r\n$2\r\nv2\r\n" +
		"*2\r\n$3\r\nDEQ\r\n$2\r\nq1\r\n"
	if string(data) != want {
		t.Fatalf("file context:\n got %q\nwant %q", data, want)
	}

	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}
