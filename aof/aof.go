// Package aof implements the append-only storage layer.
package aof

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/coleifer/hueystore/resp"
)

type FsyncPolicy int

const (
	FsyncEverySecond FsyncPolicy = iota
	FsyncAlways
	FsyncNever
)

var policyNames = [...]string{
	FsyncEverySecond: "everysec",
	FsyncAlways:      "always",
	FsyncNever:       "never",
}

type Log struct {
	f         *os.File
	w         *bufio.Writer
	done      chan struct{}
	wg        sync.WaitGroup
	policy    FsyncPolicy
	closeOnce sync.Once
	closeErr  error
}

func Open(path string, policy FsyncPolicy) (*Log, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	l := &Log{f: f, w: bufio.NewWriter(f), policy: policy, done: make(chan struct{})}
	if policy != FsyncEverySecond {
		return l, nil
	}
	l.wg.Go(func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				l.f.Sync()
			case <-l.done:
				return
			}
		}
	})
	return l, nil
}

func (l *Log) Append(args [][]byte) error {
	resp.WriteBulks(l.w, args)
	if err := l.w.Flush(); err != nil {
		return err
	}
	if l.policy == FsyncAlways {
		return l.f.Sync()
	}
	return nil
}

func (l *Log) Close() error {
	l.closeOnce.Do(func() {
		close(l.done)
		l.wg.Wait()
		err := l.w.Flush()
		if err == nil {
			err = l.f.Sync()
		}
		l.closeErr = errors.Join(err, l.f.Close())
	})
	return l.closeErr
}

func ReadAll(path string) (cmds [][][]byte, dropped int64, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	size := st.Size()
	r := bufio.NewReader(f)

	var good int64

	for {
		args, err := resp.ReadCommand(r)
		if err == io.EOF {
			break
		}
		if err == io.ErrUnexpectedEOF {
			// Truncate to known good.
			if err := os.Truncate(path, good); err != nil {
				return nil, 0, err
			}
			return cmds, size - good, nil
		}
		if err != nil {
			return nil, 0, err
		}
		cmds = append(cmds, args)
		pos, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, 0, err
		}
		good = pos - int64(r.Buffered()) // Subtract what is sitting in buffer.
	}
	return cmds, 0, nil
}

func (p FsyncPolicy) String() string {
	if p < 0 || int(p) >= len(policyNames) {
		return fmt.Sprintf("FsyncPolicy(%d)", int(p))
	}
	return policyNames[p]
}

func ParsePolicy(s string) (FsyncPolicy, error) {
	for p, name := range policyNames {
		if s == name {
			return FsyncPolicy(p), nil
		}
	}
	return 0, fmt.Errorf("invalid fsync policy %q (want always, everysec, never)", s)
}
