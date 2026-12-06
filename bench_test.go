package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// These benchmarks compare this server ("own") with a net/http server ("nethttp").
// net/http is used here only as the reference side; the server itself does not import it.
//
// Both servers answer GET / with the 12-byte body "Hello World!".
// The same raw TCP client talks to both, so the client cost is the same for both.
// The client runs in the same process as the server, so they share the CPUs.

// startOwnServer starts this server on a random port and returns its address.
func startOwnServer(b *testing.B) string {
	b.Helper()

	// register only once: the route table is shared by all benchmarks
	if route["/"]["GET"] == nil {
		registerHandler("GET", "/", rootHandler)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatalf("Failed to start listener: %v", err)
	}
	b.Cleanup(func() { ln.Close() })

	// acceptConnection logs and returns on error, so it would spin once the listener is closed.
	// Use a loop that ends on the first Accept error instead.
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleConnection(conn)
		}
	}()
	return ln.Addr().String()
}

// startNetHTTPServer starts a net/http server on a random port and returns its address.
func startNetHTTPServer(b *testing.B) string {
	b.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatalf("Failed to start listener: %v", err)
	}
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("Hello World!"))
		}),
	}
	go srv.Serve(ln)
	b.Cleanup(func() { srv.Close() })
	return ln.Addr().String()
}

// readResponse reads one response (status line, headers, body) from r and returns the status line.
// The body is read by Content-Length, the same way this server reads request bodies.
func readResponse(r *bufio.Reader) (string, error) {
	status, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}

	length := 0
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return "", err
		}
		if line == "\r\n" {
			break // the end of headers
		}
		name, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(name, "Content-Length") {
			length, err = strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return "", err
			}
		}
	}

	if _, err := io.CopyN(io.Discard, r, int64(length)); err != nil {
		return "", err
	}
	return status, nil
}

var servers = []struct {
	name  string
	start func(*testing.B) string
}{
	{"own", startOwnServer},
	{"nethttp", startNetHTTPServer},
}

// BenchmarkKeepAlive: every client goroutine keeps one connection and sends requests one after another.
func BenchmarkKeepAlive(b *testing.B) {
	for _, s := range servers {
		b.Run(s.name, func(b *testing.B) {
			addr := s.start(b)
			const request = "GET / HTTP/1.1\r\nHost: bench\r\n\r\n"

			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				conn, err := net.Dial("tcp", addr)
				if err != nil {
					b.Errorf("Failed to make connection: %v", err)
					return
				}
				defer conn.Close()
				r := bufio.NewReader(conn)

				for pb.Next() {
					if _, err := io.WriteString(conn, request); err != nil {
						b.Errorf("Failed to write request: %v", err)
						return
					}
					status, err := readResponse(r)
					if err != nil {
						b.Errorf("Failed to read response: %v", err)
						return
					}
					if !strings.HasPrefix(status, "HTTP/1.1 200") {
						b.Errorf("unexpected status line: %q", status)
						return
					}
				}
			})
		})
	}
}

// BenchmarkNewConnection: every request opens a new connection and asks the server to close it.
// Closed connections stay in TIME_WAIT for a while, so run this with a fixed, small iteration count
// (for example -benchtime=3000x) to avoid running out of ephemeral ports.
func BenchmarkNewConnection(b *testing.B) {
	for _, s := range servers {
		b.Run(s.name, func(b *testing.B) {
			addr := s.start(b)
			const request = "GET / HTTP/1.1\r\nHost: bench\r\nConnection: close\r\n\r\n"

			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					conn, err := net.Dial("tcp", addr)
					if err != nil {
						b.Errorf("Failed to make connection: %v", err)
						return
					}
					if _, err := io.WriteString(conn, request); err != nil {
						conn.Close()
						b.Errorf("Failed to write request: %v", err)
						return
					}
					status, err := readResponse(bufio.NewReader(conn))
					conn.Close()
					if err != nil {
						b.Errorf("Failed to read response: %v", err)
						return
					}
					if !strings.HasPrefix(status, "HTTP/1.1 200") {
						b.Errorf("unexpected status line: %q", status)
						return
					}
				}
			})
		})
	}
}
