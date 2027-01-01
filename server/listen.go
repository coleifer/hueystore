package server

import (
	"io/fs"
	"net"
	"os"
	"strings"
)

func cleanUpSocket(path string) {
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	if info.Mode().Type() == fs.ModeSocket {
		if conn, err := net.Dial("unix", path); err == nil {
			conn.Close()
			return
		}
		os.Remove(path)
	}
}

// Listen starts a listener on the address, which is host:port or unix:/path.
func Listen(addr string) (net.Listener, error) {
	if addr, found := strings.CutPrefix(addr, "unix:"); found {
		cleanUpSocket(addr)
		ln, err := net.Listen("unix", addr)
		if err != nil {
			return nil, err
		}
		if err := os.Chmod(addr, 0o660); err != nil {
			ln.Close()
			return nil, err
		}
		return ln, nil
	}
	return net.Listen("tcp", addr)
}
