package main

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func Test基本的なリクエストを受け取ってレスポンスを返せる(t *testing.T) {
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("Failed to make listener: %v", err)
		return
	}
	defer ln.Close()
	go acceptConnection(ln)

	conn, err := net.Dial(ln.Addr().Network(), ln.Addr().String())
	if err != nil {
		t.Fatalf("Failed to make connection: %v", err)
		return
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))

	conn.Write([]byte("GET / HTTP/1.1\r\n\r\n"))

	response, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Reading response: %v", err)
	}

	statusOK := strings.Contains(string(response), "200 OK")
	bodyOK := strings.Contains(string(response), "hello world")
	if !statusOK || !bodyOK {
		t.Error("error in status or response body")
		return
	}
}
