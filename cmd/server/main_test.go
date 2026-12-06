package main

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

// slowClientLimit is how long the test lets a connection with unfinished
// headers stay open. It does not depend on the server's settings, so the
// same test runs against a server without timeouts.
const slowClientLimit = 10 * time.Second

func TestServerClosesConnectionWithUnfinishedHeaders(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := newServer(listener.Addr().String(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})

	// A complete request is answered, so a closed connection below is the
	// server's decision and not a broken server.
	normal := dial(t, listener.Addr().String())
	if _, err := io.WriteString(normal, "GET / HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(normal), nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("normal request: status=%d, want %d", response.StatusCode, http.StatusNoContent)
	}

	slow := dial(t, listener.Addr().String())
	if _, err := io.WriteString(slow, "GET / HTTP/1.1\r\nHost: localhost\r\n"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := slow.SetReadDeadline(start.Add(slowClientLimit)); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(slow)
	elapsed := time.Since(start).Round(100 * time.Millisecond)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("connection with unfinished headers is still open after %s", elapsed)
	}
	if err != nil {
		t.Fatalf("after %s: %v", elapsed, err)
	}
	t.Logf("server closed the connection with unfinished headers after %s, sent %q", elapsed, got)
}

func dial(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return conn
}
