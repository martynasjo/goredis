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
	"time"
)

type Command struct {
	name string
	args []string
}

type entry struct {
	value     string
	expiresAt time.Time
}

func (e entry) isExpired() bool {
	return !e.expiresAt.IsZero() && time.Now().After(e.expiresAt)
}

type Store struct {
	mu       sync.Mutex
	data     map[string]entry
	expiring map[string]struct{}
}

func (s *Store) Set(key, value string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e := entry{
		value: value,
	}
	if ttl != 0 {
		e.expiresAt = time.Now().Add(ttl)
		s.expiring[key] = struct{}{}
	} else {
		delete(s.expiring, key)
	}

	s.data[key] = e
}

func (s *Store) Get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[key]
	if !ok {
		return "", false
	}
	if e.isExpired() {
		delete(s.data, key)
		delete(s.expiring, key)
		return "", false
	}

	return e.value, true
}

func (s *Store) Sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()

	i := 0
	for key := range s.expiring {
		e, ok := s.data[key]
		if !ok {
			delete(s.expiring, key)
			continue
		}
		if e.isExpired() {
			delete(s.data, key)
			delete(s.expiring, key)
		}
		i++
		if i >= 20 {
			return
		}
	}
}

func NewStore() *Store {
	return &Store{
		data:     make(map[string]entry),
		expiring: make(map[string]struct{}),
	}
}

func main() {
	store := NewStore()
	go startSweeper(store)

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
		if len(cmd.args) != 2 && len(cmd.args) != 4 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		value := cmd.args[1]
		var ttl time.Duration

		if len(cmd.args) == 4 {

			duration, err := strconv.Atoi(cmd.args[3])

			if err != nil || duration <= 0 {
				return fmt.Sprintf("-ERR invalid duration '%s'\r\n", cmd.args[3])
			}

			switch strings.ToUpper(cmd.args[2]) {
			case "EX":
				ttl = time.Duration(duration) * time.Second
			case "PX":
				ttl = time.Duration(duration) * time.Millisecond
			default:
				return fmt.Sprintf("-ERR invalid duration type '%s'\r\n", cmd.args[2])
			}
		}

		store.Set(key, value, ttl)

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

func startSweeper(s *Store) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		s.Sweep()
	}
}
