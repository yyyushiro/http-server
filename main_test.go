package main

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// newTestConn starts a server that accepts one connection on a random port,
// and returns a client connection to it. Everything is closed when the test ends.
func newTestConn(t *testing.T) net.Conn {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Failed to start listener: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	go acceptConnection(listener)

	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("Failed to make connection: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(time.Second * 5))
	return conn
}

func Testルーターに登録されたパスとメソッドを指定すると200が返ってくる(t *testing.T) {
	registerHandler("GET", "/", rootHandler)
	conn := newTestConn(t)

	conn.Write([]byte("GET / HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if !strings.Contains(string(res), "200") {
		t.Fatalf("status code is incorrect")
	}
}

func Testルーターに登録されていないパスを指定すると404が帰ってくる(t *testing.T) {
	registerHandler("GET", "/", rootHandler)
	conn := newTestConn(t)

	conn.Write([]byte("GET /foo HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if !strings.Contains(string(res), "404") {
		t.Fatalf("status code is incorrect")
	}
}

func Testルーターに登録されたパスを指定し登録されていないメソッドを指定すると405とAllowヘッダが返ってくる(t *testing.T) {
	registerHandler("GET", "/", rootHandler)
	conn := newTestConn(t)

	conn.Write([]byte("POST / HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if !strings.Contains(string(res), "405") || !strings.Contains(string(res), "Allow") {
		t.Fatalf("status code or header is incorrect")
	}
}

func TestPOSTリクエストが成功する(t *testing.T) {
	registerHandler("POST", "/echo", echoHandler)
	conn := newTestConn(t)

	conn.Write([]byte("POST /echo HTTP/1.1\r\nContent-Length: 11\r\nConnection: close\r\n\r\nHello World"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if !strings.Contains(string(res), "Hello World") {
		t.Fatalf("body is incorrect: %v", res)
	}
}

func Test一つの接続で二つのリクエストを連続処理できる(t *testing.T) {
	registerHandler("GET", "/", rootHandler)
	conn := newTestConn(t)

	conn.Write([]byte("GET / HTTP/1.1\r\n\r\n"))
	conn.Write([]byte("GET / HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if strings.Count(string(res), "Hello World!") != 2 {
		t.Fatalf("Wrong response body")
	}
}

func Test不正なリクエストラインで400を返す(t *testing.T) {
	registerHandler("GET", "/", rootHandler)
	conn := newTestConn(t)

	// the request line has only two parts, so it is malformed
	conn.Write([]byte("GET /\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if !strings.HasPrefix(string(res), "HTTP/1.1 400") {
		t.Fatalf("expected 400, got: %q", res)
	}
}

func TestContentLengthが10MBを超えると413を返す(t *testing.T) {
	conn := newTestConn(t)

	// 10 MiB + 1. The body is not sent: the server must answer from the header alone.
	conn.Write([]byte("POST /echo HTTP/1.1\r\nContent-Length: 10485761\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if !strings.HasPrefix(string(res), "HTTP/1.1 413") {
		t.Fatalf("expected 413, got: %q", res)
	}
}

func Test何も送らない接続は読み取りタイムアウトで閉じられる(t *testing.T) {
	// set before the server goroutine starts, and restore when the test ends
	original := readTimeout
	readTimeout = 200 * time.Millisecond
	t.Cleanup(func() { readTimeout = original })

	conn := newTestConn(t)

	// Send nothing. If the server never times out, ReadAll fails at the 5s deadline of newTestConn.
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("server did not close the idle connection: %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("expected no response, got: %q", res)
	}
}

func Testトークンなしで保護ルートにアクセスすると401を返す(t *testing.T) {
	registerHandler("GET", "/secret", requireBearer(secretHandler))
	conn := newTestConn(t)

	conn.Write([]byte("GET /secret HTTP/1.1\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if !strings.HasPrefix(string(res), "HTTP/1.1 401") || !strings.Contains(string(res), "WWW-Authenticate: Bearer") {
		t.Fatalf("expected 401 with WWW-Authenticate, got: %q", res)
	}
}

func Test正しいトークンで保護ルートにアクセスすると200を返す(t *testing.T) {
	registerHandler("GET", "/secret", requireBearer(secretHandler))
	conn := newTestConn(t)

	conn.Write([]byte("GET /secret HTTP/1.1\r\nAuthorization: Bearer " + staticToken + "\r\nConnection: close\r\n\r\n"))
	res, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if !strings.HasPrefix(string(res), "HTTP/1.1 200") || !strings.Contains(string(res), "Secret Area") {
		t.Fatalf("expected 200 with the secret body, got: %q", res)
	}
}
