package resp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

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
	line, err := r.ReadString('\n')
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

func ReadCommand(r *bufio.Reader) ([][]byte, error) {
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
