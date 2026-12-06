package server

import (
	"bufio"
	"fmt"
	"strconv"
	"time"

	"github.com/coleifer/hueystore/resp"
)

func readInt(w *bufio.Writer, arg []byte, minval int64) (int64, bool) {
	i, err := strconv.ParseInt(string(arg), 10, 64)
	if err != nil || i < minval {
		resp.WriteError(w, fmt.Sprintf("invalid %q (must be >= %d)", arg, minval))
		return 0, false
	}
	return i, true
}

func readLimit(w *bufio.Writer, args [][]byte, i int) (int, bool) {
	if len(args) <= i {
		return 0, true
	}
	limit, ok := readInt(w, args[i], 0)
	return int(limit), ok
}

func readTimeout(w *bufio.Writer, args [][]byte, i int) (<-chan time.Time, func(), bool) {
	if len(args) <= i {
		return nil, func() {}, true
	}
	ms, ok := readInt(w, args[i], 0)
	if !ok {
		return nil, nil, false
	}
	if ms == 0 {
		return nil, func() {}, true
	}
	t := time.NewTimer(time.Duration(ms) * time.Millisecond)
	return t.C, func() { t.Stop() }, true
}
