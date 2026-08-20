package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
)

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

			_, err = conn.Write([]byte(errorReply(Error, fmt.Sprintf("protocol error: %s", err))))
			if err != nil {
				log.Printf("Failed to write to connection: %v\n", err)
			}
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
