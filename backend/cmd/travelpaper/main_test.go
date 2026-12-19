package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func TestStartupRejectsInvalidSettingsWithoutLoggingValues(t *testing.T) {
	pass, secret := rand.Text(), rand.Text()+rand.Text()
	dsn := "postgres://" + url.UserPassword("local", pass).String() + "@localhost/travelpaper"
	for _, tt := range []struct {
		key, value, reason string
	}{
		{"AUTH_MODE", "", "AUTH_MODE must be dev or nanako"},
		{"ENVIRONMENT", "prod", "ENVIRONMENT must be development, test or production"},
		{"ENVIRONMENT", "production", "AUTH_MODE=dev is forbidden in production"},
		{"SESSION_SECRET", secret[:31], "SESSION_SECRET must contain 32 to 1024 bytes"},
		{"DATABASE_URL", dsn + "?connect_timeout=wrong", "parse database configuration"},
		{"STATIC_DIR", t.TempDir(), "open STATIC_DIR/index.html"},
	} {
		t.Run(tt.key+" "+tt.reason, func(t *testing.T) {
			env := map[string]string{
				"ENVIRONMENT": "development", "AUTH_MODE": "dev",
				"DATABASE_URL": dsn, "SESSION_SECRET": secret,
				"ATTACHMENT_DIR": filepath.Join(t.TempDir(), "objects"),
			}
			env[tt.key] = tt.value
			var log bytes.Buffer
			if code := run(t.Context(), nil, func(k string) string { return env[k] }, &log); code != 1 {
				t.Fatalf("exit code = %d, want 1", code)
			}
			if !strings.Contains(log.String(), tt.reason) {
				t.Errorf("missing startup diagnostic %q", tt.reason)
			}
			for _, private := range []string{pass, secret[:31], "postgres://"} {
				if strings.Contains(log.String(), private) {
					t.Error("private value in startup diagnostic")
				}
			}
		})
	}
}

func TestMigrationCommandValidatesDirectionAndNeedsOnlyDatabase(t *testing.T) {
	for _, tt := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"migrate", "other"}, 2, "usage: travelpaper"},
		{[]string{"migrate", "down"}, 1, "DATABASE_URL must be a PostgreSQL URL with host and database"},
		{[]string{"migrate", "up"}, 1, "DATABASE_URL must be a PostgreSQL URL with host and database"},
	} {
		var log bytes.Buffer
		code := run(t.Context(), tt.args, func(string) string { return "" }, &log)
		if code != tt.code || !strings.Contains(log.String(), tt.want) {
			t.Errorf("run %v = %d %q, want %d with %q", tt.args, code, log.String(), tt.code, tt.want)
		}
	}
}

// A single in-memory connection keeps the shutdown test independent of ports.
type pipeListener struct {
	next   chan net.Conn
	closed chan struct{}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.next:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error { close(l.closed); return nil }
func (l *pipeListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 31918}
}

func TestListeningLogsBoundAddress(t *testing.T) {
	var out bytes.Buffer
	password, secret := rand.Text(), rand.Text()+rand.Text()
	dsn := "postgres://" + url.UserPassword("local", password).String() + "@localhost/travelpaper"
	logger := diagnostic.New(&out, slog.LevelInfo, dsn, secret)
	listener := &pipeListener{closed: make(chan struct{})}
	srv := &http.Server{Addr: "localhost:0", ReadHeaderTimeout: time.Second}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := serve(ctx, srv, listener, logger); err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{password, secret, "postgres://"} {
		if strings.Contains(out.String(), private) {
			t.Fatal("private value in listening log")
		}
	}
	var line map[string]any
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line["msg"] != "listening" || line["address"] != "127.0.0.1:31918" {
		t.Fatal("listening log must carry the listener's bound TCP address")
	}
}

func TestShutdownDrainsInFlightResponse(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started, finish := make(chan struct{}), make(chan struct{})
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-finish
		w.WriteHeader(http.StatusNoContent)
	})}
	listener := &pipeListener{next: make(chan net.Conn, 1), closed: make(chan struct{})}
	client, conn := net.Pipe()
	defer closeTestResource(t, client)
	listener.next <- conn
	done := make(chan error, 1)
	go func() { done <- serve(ctx, srv, listener, slog.New(slog.DiscardHandler)) }()
	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(client, "GET / HTTP/1.1\r\nHost: example.invalid\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach the handler")
	}
	cancel()
	select {
	case <-listener.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("listener was not closed")
	}
	close(finish)
	res, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, res.Body)
	if err := <-done; err != nil || res.StatusCode != 204 {
		t.Fatalf("shutdown interrupted in-flight response: %d, %v", res.StatusCode, err)
	}
}

func closeTestResource(t *testing.T, c io.Closer) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Error(err)
	}
}
