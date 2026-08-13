package main

import (
	"log"
	"net"
)

func main() {
	store := NewStore()
	go store.StartSweeper()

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
