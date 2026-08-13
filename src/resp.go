package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Command struct {
	name string
	args []string
}

func readCommand(reader *bufio.Reader) (Command, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return Command{}, err
	}

	line = strings.TrimSuffix(line, "\r\n")

	if len(line) < 2 || line[0] != '*' {
		return Command{}, fmt.Errorf("expected array, got %s", line)
	}

	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return Command{}, err
	}
	if n < 1 {
		return Command{}, fmt.Errorf("expected positive length, got %d", n)
	}

	parts := make([]string, 0, n)

	for range n {
		bulkHeader, err := reader.ReadString('\n')
		if err != nil {
			return Command{}, err
		}

		bulkHeader = strings.TrimSuffix(bulkHeader, "\r\n")

		if len(bulkHeader) < 2 || bulkHeader[0] != '$' {
			return Command{}, fmt.Errorf("expected bulk string, got %s", bulkHeader)
		}

		length, err := strconv.Atoi(bulkHeader[1:])
		if err != nil {
			return Command{}, err
		}
		if length < 0 {
			return Command{}, fmt.Errorf("expected positive or zero length, got %d", length)
		}

		valueBytes := make([]byte, length)

		_, err = io.ReadFull(reader, valueBytes)
		if err != nil {
			return Command{}, err
		}
		value := string(valueBytes)

		parts = append(parts, value)
		if _, err = reader.Discard(2); err != nil {
			return Command{}, err
		}
	}

	cmd := Command{
		name: parts[0],
		args: parts[1:],
	}

	return cmd, nil
}

func bulkString(val string) string {
	return fmt.Sprintf("$%d\r\n%s\r\n", len(val), val)
}

func simpleString(val string) string {
	return fmt.Sprintf("+%s\r\n", val)
}

func errorReply(msg string) string {
	return fmt.Sprintf("-ERR %s\r\n", msg)
}

func nullBulk() string {
	return "$-1\r\n"
}
