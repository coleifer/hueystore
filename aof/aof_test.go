package aof

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/coleifer/hueystore/resp"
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

func checkCommands(t *testing.T, got, want [][][]byte) {
	t.Helper()
	sameCmd := func(a, b [][]byte) bool { return slices.EqualFunc(a, b, bytes.Equal) }
	if !slices.EqualFunc(got, want, sameCmd) {
		t.Fatalf("got %q, want %q", got, want)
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

	got, dropped, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	if dropped != 0 {
		t.Fatalf("expected no dropped bytes, got %d", dropped)
	}

	checkCommands(t, got, [][][]byte{cmd("ENQ", "q1", "1", "v1"), cmd("DEQ", "q1")})
}

func TestReadAllMissing(t *testing.T) {
	path := tempPath(t)
	got, _, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Fatalf("expected empty commands, found %d", len(got))
	}
}

func TestReadAllTruncated(t *testing.T) {
	path := tempPath(t)
	err := os.WriteFile(path, []byte(enqV1+deqQ1[:5]), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	got, dropped, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	checkCommands(t, got, [][][]byte{cmd("ENQ", "q1", "1", "v1")})
	if dropped != 5 {
		t.Fatalf("expected 5 dropped bytes, found %d", dropped)
	}

	got, dropped, err = ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	checkCommands(t, got, [][][]byte{cmd("ENQ", "q1", "1", "v1")})
	if dropped != 0 {
		t.Fatalf("expected 0 dropped bytes, found %d", dropped)
	}
}

func TestReadAllCorrupt(t *testing.T) {
	path := tempPath(t)
	err := os.WriteFile(path, []byte(enqV1+deqQ1[:5]+deqQ1), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = ReadAll(path)
	if !errors.Is(err, resp.ErrProtocol) {
		t.Fatalf("expected error, got %v", err)
	}
}

func TestRewrite(t *testing.T) {
	path := tempPath(t)
	l, err := Open(path, FsyncEverySecond)
	if err != nil {
		t.Fatal(err)
	}
	appendCmds(t, l, cmd("ENQ", "q1", "1", "v1"), cmd("ENQ", "q1", "1", "v2"), cmd("DEQ", "q1"))
	before, err := l.Size()
	if err != nil {
		t.Fatal(err)
	}

	os.WriteFile(path+".tmp", []byte("garbage"), 0o644)
	if err := l.Rewrite([][][]byte{cmd("ENQ", "q1", "1", "v2")}); err != nil {
		t.Fatal(err)
	}
	after, err := l.Size()
	if err != nil {
		t.Fatal(err)
	}
	if after >= before {
		t.Fatalf("Size() = %d after rewrite, want less than %d", after, before)
	}

	appendCmds(t, l, cmd("DEQ", "q1"))
	closeLog(t, l)

	got, _, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	checkCommands(t, got, [][][]byte{cmd("ENQ", "q1", "1", "v2"), cmd("DEQ", "q1")})
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file not removed: %v", err)
	}
}

func TestRewriteDirSyncFails(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	path := tempPath(t)
	l := openLog(t, path)
	appendCmds(t, l, cmd("ENQ", "q1", "1", "v1"), cmd("ENQ", "q1", "1", "v2"), cmd("DEQ", "q1"))
	snap := [][][]byte{cmd("ENQ", "q1", "1", "v2")}

	// Without read permission on the directory the rename works, and opening
	// the directory to sync it fails.
	dir := filepath.Dir(path)
	os.Chmod(dir, 0o300)
	err := l.Rewrite(snap)
	os.Chmod(dir, 0o700)
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Rewrite() = %v, want permission error", err)
	}

	// The log refuses appends from here on.
	if err := l.Append(cmd("DEQ", "q1")); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Append() = %v, want the Rewrite error", err)
	}
	closeLog(t, l)
	got, _, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	checkCommands(t, got, snap)
}

func TestParsePolicy(t *testing.T) {
	tests := []struct {
		in      string
		want    FsyncPolicy
		wantErr bool
	}{
		{"always", FsyncAlways, false},
		{"everysec", FsyncEverySecond, false},
		{"never", FsyncNever, false},
		{"", 0, true},
		{"unknown", 0, true},
	}
	for _, tc := range tests {
		got, err := ParsePolicy(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("ParsePolicy(%q) = %v, %v", tc.in, got, err)
		}
		if err == nil && got.String() != tc.in {
			t.Errorf("%v.String() = %q, want %q", got, got.String(), tc.in)
		}
	}
}

func TestPolicies(t *testing.T) {
	for _, p := range []FsyncPolicy{FsyncEverySecond, FsyncAlways, FsyncNever} {
		t.Run(p.String(), func(t *testing.T) {
			path := tempPath(t)
			l, err := Open(path, p)
			if err != nil {
				t.Fatal(err)
			}
			appendCmds(t, l, cmd("ENQ", "q1", "1", "v1"))
			closeLog(t, l)
			closeLog(t, l) // second Close is safe.
			got, _, err := ReadAll(path)
			if err != nil {
				t.Fatal(err)
			}
			checkCommands(t, got, [][][]byte{cmd("ENQ", "q1", "1", "v1")})
		})
	}
}
