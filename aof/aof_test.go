package aof

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const (
	enqV1 = "*4\r\n$3\r\nENQ\r\n$2\r\nq1\r\n$1\r\n1\r\n$2\r\nv1\r\n"
	deqQ1 = "*2\r\n$3\r\nDEQ\r\n$2\r\nq1\r\n"
)

func cmd(args ...string) [][]byte {
	out := make([][]byte, 0, len(args))
	for _, a := range args {
		out = append(out, []byte(a))
	}
	return out
}

func tempPath(t *testing.T) string {
	return filepath.Join(t.TempDir(), "test.aof")
}

func openLog(t *testing.T, path string) *Log {
	t.Helper()
	l, err := Open(path, FsyncEverySecond)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func appendCmds(t *testing.T, l *Log, cmds ...[][]byte) {
	t.Helper()
	for _, c := range cmds {
		if err := l.Append(c); err != nil {
			t.Fatal(err)
		}
	}
}

func closeLog(t *testing.T, l *Log) {
	t.Helper()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}

func checkFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("file contents:\n got %q\nwant %q", data, want)
	}
}

func TestAppend(t *testing.T) {
	path := tempPath(t)
	l := openLog(t, path)
	appendCmds(t, l, cmd("ENQ", "q1", "1", "v1"), cmd("DEQ", "q1"))
	closeLog(t, l)
	checkFile(t, path, enqV1+deqQ1)
}

func TestReopen(t *testing.T) {
	path := tempPath(t)
	l := openLog(t, path)
	appendCmds(t, l, cmd("ENQ", "q1", "1", "v1"))
	closeLog(t, l)

	l = openLog(t, path)
	appendCmds(t, l, cmd("DEQ", "q1"))
	closeLog(t, l)
	checkFile(t, path, enqV1+deqQ1)
}

func TestReadAll(t *testing.T) {
	path := tempPath(t)
	l := openLog(t, path)
	appendCmds(t, l, cmd("ENQ", "q1", "1", "v1"), cmd("DEQ", "q1"))
	closeLog(t, l)

	got, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}

	want := [][][]byte{cmd("ENQ", "q1", "1", "v1"), cmd("DEQ", "q1")}
	sameCmd := func(a, b [][]byte) bool { return slices.EqualFunc(a, b, bytes.Equal) }
	if !slices.EqualFunc(got, want, sameCmd) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
