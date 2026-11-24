package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"strings"
)

func main() {
	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatalf("Failed to start listener: %v", err)
	}
	defer listener.Close()

	fmt.Println("Listening on :8080...")

	for {
		acceptConnection(listener)
	}
}

func acceptConnection(ln net.Listener) {
	conn, err := ln.Accept()
	if err != nil {
		log.Printf("Accept error: %v\n", err)
		return
	}
	go handleConnection(conn)
}

func handleConnection(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)

	first, err := reader.ReadString('\n')
	if err != nil {
		log.Printf("Request line error: %v\n", err)
		return
	}

	trimmed := strings.TrimSuffix(first, "\r\n")
	words := strings.Split(trimmed, " ")
	if len(words) != 3 {
		log.Println("Wrong request path")
		return
	}

	method, path, version := words[0], words[1], words[2]
	fmt.Println("Method: " + method + " Path: " + path + " Version: " + version)

	for {
		header, err := reader.ReadString('\n')
		if err != nil {
			log.Printf("Request line error: %v\n", err)
			return
		}

		trimmed := strings.TrimSuffix(header, "\r\n")
		if len(trimmed) == 0 {
			break // the end of headers
		}
		words := strings.SplitN(trimmed, ":", 2)
		if len(words) != 2 {
			log.Println("Invalid header")
			return
		}
		key, value := words[0], strings.TrimSpace(words[1])
		fmt.Println(key + ": " + value)
	}

	writer := bufio.NewWriter(conn)
	message := "hello world\n"
	response := fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Length: %v\r\n\r\n%s", len(message), message)
	writer.WriteString(response)
	writer.Flush()
}
