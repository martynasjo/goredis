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
	"sync"
)

type Command struct {
	name string
	args []string
}

type Store struct {
	mu   sync.Mutex
	data map[string]string
}

func (s *Store) Set(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data[key] = value
}

func (s *Store) Get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	value, ok := s.data[key]

	return value, ok
}

func NewStore() *Store {
	return &Store{
		data: make(map[string]string),
	}
}

func main() {
	store := NewStore()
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

		go handleConnection(conn, store)
	}
}

func handleConnection(conn net.Conn, store *Store) {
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

		output := executeCommand(cmd, store)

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

	cmd := Command{
		name: parts[0],
		args: parts[1:],
	}

	return cmd, nil
}

func executeCommand(cmd Command, store *Store) string {

	switch strings.ToUpper(cmd.name) {
	case "PING":
		return "+PONG\r\n"
	case "ECHO":
		if len(cmd.args) != 1 {
			return errWrongArgs(cmd.name)
		}
		word := cmd.args[0]

		return fmt.Sprintf("$%d\r\n%s\r\n", len(word), word)
	case "SET":
		if len(cmd.args) != 2 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		value := cmd.args[1]

		store.Set(key, value)

		return "+OK\r\n"
	case "GET":
		if len(cmd.args) != 1 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]

		if value, ok := store.Get(key); ok {
			return fmt.Sprintf("$%d\r\n%s\r\n", len(value), value)
		}

		return "$-1\r\n"
	default:
		return fmt.Sprintf("-ERR unknown command '%s'\r\n", cmd.name)
	}
}

func errWrongArgs(name string) string {
	return fmt.Sprintf("-ERR wrong number of arguments for '%s' command\r\n", name)
}
