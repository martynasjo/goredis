package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
)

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

		handleConnection(conn)
	}
}

func handleConnection(conn net.Conn) {
	defer conn.Close()

	fmt.Println("Connected!", conn.RemoteAddr())

	for {
		buff := make([]byte, 1024)
		n, err := conn.Read(buff)
		if err != nil {
			if errors.Is(err, io.EOF) {
				fmt.Printf("Client closed the connection: %s\n", conn.RemoteAddr())
				return
			}

			log.Printf("Failed to read from connection: %v\n", err)
			return
		}
		log.Printf("%v\n", buff[:n])

		_, err = conn.Write([]byte("+PONG\r\n"))
		if err != nil {
			log.Printf("Failed to write to connection: %v\n", err)
			return
		}
	}
}
