package main

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func Testルーターに登録されたパスとメソッドを指定すると200が返ってくる(t *testing.T) {
	registerHandler("GET", "/", rootHandler)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		t.Fatalf("Failed to start listener: %v", err)
	}
	defer listener.Close()

	go acceptConnection(listener)

	conn, err := net.Dial("tcp", "localhost:8080")
	if err != nil {
		t.Fatalf("Failed to make connection: %v", conn)
	}
	conn.SetDeadline(time.Now().Add(time.Second * 5))

	conn.Write([]byte("GET / HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Falied to read response: %v", err)
	}
	if !strings.Contains(string(res), "200") {
		t.Fatalf("status code is incorrect")
	}
}

func Testルーターに登録されていないパスを指定すると404が帰ってくる(t *testing.T) {
	registerHandler("GET", "/", rootHandler)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		t.Fatalf("Failed to start listener: %v", err)
	}
	defer listener.Close()

	go acceptConnection(listener)

	conn, err := net.Dial("tcp", "localhost:8080")
	if err != nil {
		t.Fatalf("Failed to make connection: %v", conn)
	}
	conn.SetDeadline(time.Now().Add(time.Second * 5))

	conn.Write([]byte("GET /foo HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Falied to read response: %v", err)
	}
	if !strings.Contains(string(res), "404") {
		t.Fatalf("status code is incorrect")
	}
}

func Testルーターに登録されたパスを指定し登録されていないメソッドを指定すると405とAllowヘッダが返ってくる(t *testing.T) {
	registerHandler("GET", "/", rootHandler)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		t.Fatalf("Failed to start listener: %v", err)
	}
	defer listener.Close()

	go acceptConnection(listener)

	conn, err := net.Dial("tcp", "localhost:8080")
	if err != nil {
		t.Fatalf("Failed to make connection: %v", conn)
	}
	conn.SetDeadline(time.Now().Add(time.Second * 5))

	conn.Write([]byte("POST / HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Falied to read response: %v", err)
	}
	if !strings.Contains(string(res), "405") || !strings.Contains(string(res), "Allow") {
		t.Fatalf("status code or header is incorrect")
	}
}

func TestPOSTリクエストが成功する(t *testing.T) {
	registerHandler("POST", "/echo", echoHandler)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		t.Fatalf("Failed to start listener: %v", err)
	}
	defer listener.Close()

	go acceptConnection(listener)

	conn, err := net.Dial("tcp", "localhost:8080")
	if err != nil {
		t.Fatalf("Failed to make connection: %v", conn)
	}
	conn.SetDeadline(time.Now().Add(time.Second * 5))

	conn.Write([]byte("POST /echo HTTP/1.1\r\nContent-Length: 11\r\nConnection: close\r\n\r\nHello World"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Falied to read response: %v", err)
	}
	if !strings.Contains(string(res), "Hello World") {
		t.Fatalf("body is incorrect: %v", res)
	}
}

func Test一つの接続で二つのリクエストを連続処理できる(t *testing.T) {
	registerHandler("GET", "/", rootHandler)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		t.Fatalf("Failed to start listener: %v", err)
	}
	defer listener.Close()

	go acceptConnection(listener)

	conn, err := net.Dial("tcp", "localhost:8080")
	if err != nil {
		t.Fatalf("Failed to make connection: %v", conn)
	}
	conn.SetDeadline(time.Now().Add(time.Second * 5))

	conn.Write([]byte("GET / HTTP/1.1\r\n\r\n"))
	conn.Write([]byte("GET / HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Falied to read response: %v", err)
	}
	if strings.Count(string(res), "Hello World!") != 2 {
		t.Fatalf("Wrong response body")
	}
}
