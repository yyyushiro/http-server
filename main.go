package main

import (
	"bufio"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

// readTimeout is the time a client has to send one whole request,
// including the idle wait on a keep-alive connection.
// It is a var, not a const, so that tests can shorten it.
var readTimeout = 10 * time.Second

func main() {

	registerHandler("GET", "/", rootHandler)
	registerHandler("POST", "/echo", echoHandler)
	registerHandler("GET", "/secret", requireBearer(secretHandler))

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

// It starts acceptance of connections.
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
	for {
		// The deadline is reset for every request, so it bounds one request at a time.
		if err := conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
			return
		}
		req, err := parseRequest(reader)
		if err != nil {
			// A timeout is not a StatusError, so it falls through to the silent close below.
			var se *StatusError
			if errors.As(err, &se) {
				res := NewResponse()
				res.StatusCode = se.Code
				res.Headers["Connection"] = "close"
				writeResponse(conn, res)
				return
			}
			return
		}
		res := router(req)
		writeResponse(conn, res)
		connection := req.Headers["connection"]
		if strings.EqualFold(connection, "close") {
			break
		}
	}

}

func writeResponse(conn net.Conn, res *Response) {
	writer := bufio.NewWriter(conn)
	writer.WriteString(res.ToHTTP())
	writer.Flush()
}

func parseRequest(reader *bufio.Reader) (*Request, error) {
	first, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSuffix(first, "\r\n")
	words := strings.Split(trimmed, " ")
	if len(words) != 3 {
		return nil, fmt.Errorf("wrong request path, %w", &StatusError{Code: 400})
	}

	method, path, version := words[0], words[1], words[2]

	// get headers
	headers := make(map[string]string)
	for {
		header, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}

		trimmed := strings.TrimSuffix(header, "\r\n")
		if len(trimmed) == 0 {
			break // the end of headers
		}
		words := strings.SplitN(trimmed, ":", 2)
		if len(words) != 2 {
			return nil, fmt.Errorf("Wrong header, %w", &StatusError{Code: 400})
		}

		key, value := words[0], strings.TrimSpace(words[1])
		if key != strings.TrimSpace(key) || len(key) == 0 {
			return nil, fmt.Errorf("Invalid key: %v, %w", key, &StatusError{Code: 400})
		}

		lowered := strings.ToLower(key)
		if lowered == "content-length" {
			length, ok := headers["content-length"]
			if ok && length != value {
				return nil, fmt.Errorf("Content-Length registered twice, %w", &StatusError{Code: 400})
			}
		}
		headers[lowered] = value
	}

	// get body
	length := 0
	raw, ok := headers["content-length"]
	if ok {
		length, err = strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("Parse Content-Length: %w, %w", err, &StatusError{Code: 400}) // 400
		}
		if length < 0 {
			return nil, fmt.Errorf("Content-Length exceeds range: %v, %w", length, &StatusError{Code: 400}) // 400
		}
		if length > 10*1024*1024 {
			return nil, fmt.Errorf("Content-Length exceeds range: %v, %w", length, &StatusError{Code: 413}) // 413
		}
	}
	buf := make([]byte, length)
	n, err := io.ReadFull(reader, buf)
	if err != nil {
		return nil, fmt.Errorf("Supposed to read %v, but read %v: %v", length, n, err)
	}

	return &Request{
		method,
		path,
		version,
		headers,
		string(buf),
	}, nil
}

type RequestHandler func(req *Request) *Response

func rootHandler(req *Request) *Response {
	return &Response{
		StatusCode: 200,
		Body:       "Hello World!",
	}
}

func echoHandler(req *Request) *Response {
	return &Response{
		StatusCode: 200,
		Body:       req.Body,
	}
}

// staticToken is the only token the protected route accepts.
const staticToken = "secret-token"

func secretHandler(req *Request) *Response {
	return &Response{
		StatusCode: 200,
		Body:       "Secret Area",
	}
}

// requireBearer wraps a handler so that it only runs when the request
// carries "Authorization: Bearer <staticToken>". Otherwise it answers 401.
// Header names are lowercased by parseRequest, hence "authorization".
func requireBearer(next RequestHandler) RequestHandler {
	return func(req *Request) *Response {
		header, ok := req.Headers["authorization"]
		if !ok {
			return unauthorized("Bearer")
		}

		// RFC 7235: credentials = auth-scheme 1*SP token. The scheme is case-insensitive.
		scheme, credentials, found := strings.Cut(header, " ")
		credentials = strings.TrimLeft(credentials, " ")
		if !found || !strings.EqualFold(scheme, "Bearer") || credentials == "" {
			return unauthorized(`Bearer error="invalid_token"`)
		}

		// A plain == stops at the first differing byte, which leaks timing information.
		if subtle.ConstantTimeCompare([]byte(credentials), []byte(staticToken)) != 1 {
			return unauthorized(`Bearer error="invalid_token"`)
		}
		return next(req)
	}
}

// unauthorized builds a 401 response. The connection stays open: the request itself was well-formed.
func unauthorized(challenge string) *Response {
	res := NewResponse()
	res.StatusCode = 401
	res.Headers["WWW-Authenticate"] = challenge
	return res
}

func router(req *Request) *Response {
	if route[req.Path] == nil {
		return &Response{
			StatusCode: 404,
		}
	}
	if route[req.Path][req.Method] == nil {
		methods := slices.Collect(maps.Keys(route[req.Path]))
		res := NewResponse()
		res.StatusCode = 405
		res.Headers["Allow"] = strings.Join(methods, ", ")
		return res
	}
	return route[req.Path][req.Method](req)
}

func registerHandler(method string, path string, handler RequestHandler) {
	if route[path] != nil {
		route[path][method] = handler
		return
	}
	route[path] = make(map[string]RequestHandler)
	route[path][method] = handler
}

func (res *Response) ToHTTP() string {
	if len(res.Headers) == 0 {
		return fmt.Sprintf("HTTP/1.1 %v %v\r\nContent-Length: %v\r\n\r\n%s", res.StatusCode, statusCodeToMessage[res.StatusCode], len(res.Body), res.Body)
	}
	formattedHeaders := formatHeaders(res.Headers)
	return fmt.Sprintf("HTTP/1.1 %v %v\r\nContent-Length: %v\r\n%s\r\n%s", res.StatusCode, statusCodeToMessage[res.StatusCode], len(res.Body), formattedHeaders, res.Body)
}

func formatHeaders(headers map[string]string) string {
	formatted := ""
	for key, value := range headers {
		formatted = formatted + key + ": " + value + "\r\n"
	}
	return formatted
}

type Request struct {
	Method  string
	Path    string
	Version string
	Headers map[string]string
	Body    string
}

type Response struct {
	StatusCode int
	Headers    map[string]string
	Body       string
}

func NewResponse() *Response {
	return &Response{
		Headers: make(map[string]string),
	}
}

var statusCodeToMessage = map[int]string{
	200: "OK",
	400: "Bad Request",
	401: "Unauthorized",
	404: "Not Found",
	405: "Method Not Allowed",
	413: "Content Too Large",
	431: "Request Header Fields Too Large",
}

var route = make(map[string]map[string]RequestHandler)

type StatusError struct {
	Code int
}

func (s *StatusError) Error() string {
	return fmt.Sprintf("StatusCode: %v, Message: %v", s.Code, statusCodeToMessage[s.Code])
}
