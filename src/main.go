package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
)

type Command struct {
	name string
	args []string
}

func main() {
	ln, err := net.Listen("tcp", ":6379")
	if err != nil {
		log.Fatalf("Failed to start listener: %v", err)
	}

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Println("Connection error", err)
			continue
		}

		go handleConnection(conn)
	}
}

func handleConnection(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)

	fmt.Println("Connected!", conn.RemoteAddr())

	for {
		cmd, err := readCommand(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				fmt.Printf("Client closed the connection: %s\n", conn.RemoteAddr())
				return
			}

			log.Printf("Failed to read command: %v\n", err)
			return
		}

		log.Printf("%+v\n", cmd)

		output := executeCommand(cmd)

		_, err = conn.Write([]byte(output))
		if err != nil {
			log.Printf("Failed to write to connection: %v\n", err)
			return
		}
	}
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

	if len(parts) == 0 {
		return Command{}, fmt.Errorf("empty command")
	}

	cmd := Command{
		name: parts[0],
		args: parts[1:],
	}

	return cmd, nil
}

func executeCommand(cmd Command) string {

	switch strings.ToUpper(cmd.name) {
	case "PING":
		return "+PONG\r\n"
	case "ECHO":
		if len(cmd.args) != 1 {
			return fmt.Sprintf("-ERR wrong number of arguments for '%s' command\r\n", cmd.name)
		}
		word := cmd.args[0]

		return fmt.Sprintf("$%d\r\n%s\r\n", len(word), word)
	default:
		return fmt.Sprintf("-ERR unknown command '%s'\r\n", cmd.name)
	}
}
