// Package aof implements the append-only storage layer.
package aof

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/coleifer/hueystore/resp"
)

type FsyncPolicy int

const (
	FsyncEverySecond FsyncPolicy = iota
	FsyncAlways
	FsyncNever
)

type Log struct {
	f      *os.File
	w      *bufio.Writer
	policy FsyncPolicy
}

func Open(path string, policy FsyncPolicy) (*Log, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &Log{f, bufio.NewWriter(f), policy}, nil
}

func (l *Log) Append(args [][]byte) error {
	resp.WriteBulks(l.w, args)
	return l.w.Flush()
}

func (l *Log) Close() error {
	if err := l.w.Flush(); err != nil {
		l.f.Close()
		return err
	}
	return l.f.Close()
}

func ReadAll(path string) ([][][]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var commands [][][]byte
	for {
		args, err := resp.ReadCommand(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		commands = append(commands, args)
	}
	return commands, nil
}
