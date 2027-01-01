// Package resp reads commands and writes replies in the Redis
// serialization protocol (RESP2).
package resp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ErrProtocol is wrapped by every error caused by malformed client input.
var ErrProtocol = errors.New("resp: protocol error")

const (
	maxArgs = 1 << 16
	maxBulk = 1 << 30
)

func unexpected(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

func readLine(r *bufio.Reader) (string, error) {
	b, err := r.ReadSlice('\n')
	line := string(b)
	if err == bufio.ErrBufferFull {
		return "", fmt.Errorf("%w: line too long", ErrProtocol)
	}
	if err == io.EOF && line != "" {
		return "", unexpected(err)
	}
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(line, "\r\n") {
		return "", fmt.Errorf("%w: line not terminated by CRLF", ErrProtocol)
	}
	return line[:len(line)-2], nil
}

func readHeader(r *bufio.Reader, prefix byte, limit int) (int, error) {
	line, err := readLine(r)
	if err != nil {
		return 0, err
	}
	if len(line) == 0 || line[0] != prefix {
		return 0, fmt.Errorf("%w: expected %q, got %q", ErrProtocol, prefix, line)
	}
	i, err := strconv.Atoi(line[1:])
	if err != nil || i < 0 || i > limit {
		return 0, fmt.Errorf("%w: invalid size for value %q", ErrProtocol, line)
	}
	return i, nil
}

// ReadCommandLimit reads one command, an array of bulk strings, from r.
// It returns io.EOF if the client closed the connection between commands,
// and io.ErrUnexpectedEOF if it closed partway through a command.
func ReadCommandLimit(r *bufio.Reader, maxArgs, maxBulk int) ([][]byte, error) {
	n, err := readHeader(r, '*', maxArgs)
	if err != nil {
		return nil, err
	}
	args := make([][]byte, 0, n)
	for range n {
		size, err := readHeader(r, '$', maxBulk)
		if err != nil {
			return nil, unexpected(err)
		}
		buf := make([]byte, size+2)
		_, err = io.ReadFull(r, buf)
		if err != nil {
			return nil, unexpected(err)
		}
		if buf[size] != '\r' || buf[size+1] != '\n' {
			return nil, fmt.Errorf("%w: line not terminated by CRLF", ErrProtocol)
		}
		args = append(args, buf[:size])
	}
	return args, nil
}

// ReadCommand reads one command, an array of bulk strings, from r.
// It returns io.EOF if the client closed the connection between commands,
// and io.ErrUnexpectedEOF if it closed partway through a command.
func ReadCommand(r *bufio.Reader) ([][]byte, error) {
	return ReadCommandLimit(r, maxArgs, maxBulk)
}

var replacer = strings.NewReplacer("\r", " ", "\n", " ")

// WriteSimple writes a simple string, with no embedded newlines.
func WriteSimple(w *bufio.Writer, s string) {
	fmt.Fprintf(w, "+%s\r\n", replacer.Replace(s))
}

// WriteErrorPrefix writes an error message with the given prefix.
func WriteErrorPrefix(w *bufio.Writer, prefix string, msg string) {
	fmt.Fprintf(w, "-%s %s\r\n", prefix, replacer.Replace(msg))
}

// WriteError writes an error message, with no embedded newlines.
func WriteError(w *bufio.Writer, msg string) {
	WriteErrorPrefix(w, "ERR", msg)
}

// WriteInt writes an int64 value.
func WriteInt(w *bufio.Writer, n int64) {
	fmt.Fprintf(w, ":%d\r\n", n)
}

// WriteBulk writes a bulk string (or the NULL string).
func WriteBulk(w *bufio.Writer, b []byte) {
	if b == nil {
		w.WriteString("$-1\r\n")
	} else {
		fmt.Fprintf(w, "$%d\r\n", len(b))
		w.Write(b)
		w.WriteString("\r\n")
	}
}

// WriteArray writes the array header only.
func WriteArray(w *bufio.Writer, n int) {
	fmt.Fprintf(w, "*%d\r\n", n)
}

// WriteBulks writes an array header followed by 0 or more bulk strings.
func WriteBulks(w *bufio.Writer, bs [][]byte) {
	WriteArray(w, len(bs))
	for _, b := range bs {
		WriteBulk(w, b)
	}
}

// WriteBool writes a bool as either a 1 or 0 using the int protocol.
func WriteBool(w *bufio.Writer, b bool) {
	if b {
		WriteInt(w, 1)
	} else {
		WriteInt(w, 0)
	}
}
