package server

import (
	"bufio"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/coleifer/hueystore/resp"
)

func (s *Server) publish(args [][]byte) {
	for ch := range s.monitors {
		select {
		case ch <- args:
		default:
			delete(s.monitors, ch)
			close(ch)
		}
	}
}

func formatCommand(args [][]byte) string {
	now := time.Now()
	var b strings.Builder
	fmt.Fprintf(&b, "%d.%06d", now.Unix(), now.Nanosecond()/1000)
	fmt.Fprintf(&b, " [0 0:0]")
	for _, arg := range args {
		fmt.Fprintf(&b, " %s", strconv.Quote(string(arg)))
	}
	return b.String()
}

func (s *Server) cmdMonitor(ctx context.Context, w *bufio.Writer, args [][]byte) {
	ch := make(chan [][]byte, 1024)
	s.mu.Lock()
	s.monitors[ch] = struct{}{}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.monitors, ch)
		s.mu.Unlock()
	}()

	resp.WriteSimple(w, "OK")
	for {
		if err := w.Flush(); err != nil {
			return
		}
		select {
		case cmd, ok := <-ch:
			if !ok {
				resp.WriteError(w, "monitor fell behind")
				return
			}
			resp.WriteSimple(w, formatCommand(cmd))
		case <-ctx.Done():
			return
		}
	}
}
