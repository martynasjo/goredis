package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	Error          = "ERR"
	ErrorWrongType = "WRONGTYPE"
)

// TODO: might consider a running total limit as individual length constraints don't cover the product
const maxBulkLength int = 1 << 20
const maxArrayLength int = 128e3

type Command struct {
	name string
	args []string
}

func readCommand(reader *bufio.Reader) (Command, error) {
	respType, n, err := parseHeader(reader)
	if err != nil {
		return Command{}, err
	}
	if respType != '*' {
		return Command{}, fmt.Errorf("expected array, got %q", respType)
	}
	if n < 1 {
		return Command{}, fmt.Errorf("expected positive length, got %d", n)
	} else if n > maxArrayLength {
		return Command{}, fmt.Errorf("array length %d larger than max %d", n, maxArrayLength)
	}

	parts := make([]string, 0, n)

	for range n {
		respType, length, err := parseHeader(reader)
		if err != nil {
			return Command{}, err
		}
		if respType != '$' {
			return Command{}, fmt.Errorf("expected bulk string, got %q", respType)
		}
		if length < 0 {
			return Command{}, fmt.Errorf("expected positive or zero length, got %d", length)
		} else if length > maxBulkLength {
			return Command{}, fmt.Errorf("bulk string length %d larger than max %d", length, maxBulkLength)
		}

		valueBytes := make([]byte, length)

		_, err = io.ReadFull(reader, valueBytes)
		if err != nil {
			return Command{}, err
		}
		value := string(valueBytes)

		parts = append(parts, value)

		tail := make([]byte, 2)
		if _, err = io.ReadFull(reader, tail); err != nil {
			return Command{}, err
		}
		if tail[0] != '\r' || tail[1] != '\n' {
			return Command{}, fmt.Errorf("expected CRLF, got '%s' ", tail)
		}
	}

	cmd := Command{
		name: parts[0],
		args: parts[1:],
	}

	return cmd, nil
}

func parseHeader(reader *bufio.Reader) (byte, int, error) {
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return 0, 0, err
	}
	if len(line) < 4 {
		return 0, 0, fmt.Errorf("expected type, length and CRLF, got '%s'", line)
	}

	tail := line[len(line)-2:]
	if tail[0] != '\r' || tail[1] != '\n' {
		return 0, 0, fmt.Errorf("expected CRLF, got '%s' ", tail)
	}
	line = line[:len(line)-2]

	respType := line[0]
	n, err := strconv.Atoi(string(line[1:]))
	if err != nil {
		return 0, 0, err
	}

	return respType, n, nil
}

func bulkString(val string) string {
	return fmt.Sprintf("$%d\r\n%s\r\n", len(val), val)
}

func nullBulk() string {
	return "$-1\r\n"
}

func simpleString(val string) string {
	return fmt.Sprintf("+%s\r\n", val)
}

func integer(val int) string {
	return fmt.Sprintf(":%d\r\n", val)
}

func array(values []string) string {
	var b strings.Builder

	b.WriteString("*")
	b.WriteString(strconv.Itoa(len(values)))
	b.WriteString("\r\n")

	for _, value := range values {
		b.WriteString("$")
		b.WriteString(strconv.Itoa(len(value)))
		b.WriteString("\r\n")
		b.WriteString(value)
		b.WriteString("\r\n")
	}
	return b.String()
}

func nullArray() string {
	return "*-1\r\n"
}

func errorReply(prefix, msg string) string {
	return fmt.Sprintf("-%s %s\r\n", strings.ToUpper(prefix), msg)
}
