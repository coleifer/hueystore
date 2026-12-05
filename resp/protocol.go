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
var MaxArray = 1 << 16
var MaxString = 1 << 30

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err == io.EOF && line != "" {
		return "", io.ErrUnexpectedEOF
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
	if err != nil || i < 0 {
		return 0, fmt.Errorf("%w: invalid size", ErrProtocol)
	}
	if i > limit {
		return 0, fmt.Errorf("%w: invalid size for value", ErrProtocol)
	}
	return i, nil
}

func ReadCommand(r *bufio.Reader) ([][]byte, error) {
	return nil, nil
}
