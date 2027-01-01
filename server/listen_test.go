package server

import (
	"bufio"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mustListen(t *testing.T, addr string) net.Listener {
	t.Helper()
	ln, err := Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

func dialUnix(t *testing.T, path string) *client {
	t.Helper()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &client{conn: conn, r: bufio.NewReader(conn), w: bufio.NewWriter(conn)}
}

func TestListenTCP(t *testing.T) {
	ln := mustListen(t, "127.0.0.1:0")
	if network := ln.Addr().Network(); network != "tcp" {
		t.Fatalf("listening on %s, want tcp", network)
	}
}

func TestListenUnix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.sock")
	s := newServer(t)
	ln := mustListen(t, "unix:"+path)
	served := make(chan error, 1)
	go func() { served <- s.Serve(ln) }()

	c := dialUnix(t, path)
	c.do(t, "+PONG\r\n", "PING")
	c.do(t, "$-1\r\n", "BDEQ", "q1", "10")
	c.do(t, "+OK\r\n", "ENQ", "q1", "0", "v1")
	c.do(t, "$2\r\nv1\r\n", "BDEQ", "q1", "10")

	// The owner and group may connect, and nobody else.
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o660 {
		t.Fatalf("socket permissions are %o, want 660", perm)
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-served; err != nil {
		t.Fatalf("Serve returned %v after Close", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("socket file is still there after Close (err = %v)", err)
	}
}

func TestListenAndServeUnix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.sock")
	s := newServer(t)
	served := make(chan error, 1)
	go func() { served <- s.ListenAndServe("unix:" + path) }()

	// Wait for the socket, or for ListenAndServe to give up.
	for {
		if _, err := os.Stat(path); err == nil {
			break
		}
		select {
		case err := <-served:
			t.Fatalf("ListenAndServe returned %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	dialUnix(t, path).do(t, "+PONG\r\n", "PING")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestListenUnixAfterCrash(t *testing.T) {
	// Leave the socket file behind, as kill -9 does.
	path := filepath.Join(t.TempDir(), "h.sock")
	old, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	old.(*net.UnixListener).SetUnlinkOnClose(false)
	old.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}

	mustListen(t, "unix:"+path)
}

func TestListenUnixInUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.sock")
	s := newServer(t)
	t.Cleanup(func() { s.Close() })
	go s.Serve(mustListen(t, "unix:"+path))
	dialUnix(t, path).do(t, "+PONG\r\n", "PING")

	// A second server must not take the socket from a running one.
	if ln, err := Listen("unix:" + path); err == nil {
		ln.Close()
		t.Fatal("listened on a socket that is in use")
	}
	dialUnix(t, path).do(t, "+PONG\r\n", "PING")
}

func TestListenUnixNotASocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ln, err := Listen("unix:" + path); err == nil {
		ln.Close()
		t.Fatal("listened on a regular file")
	}
	if got, err := os.ReadFile(path); string(got) != "keep me" {
		t.Fatalf("file contains %q, %v after Listen, want it untouched", got, err)
	}
}
