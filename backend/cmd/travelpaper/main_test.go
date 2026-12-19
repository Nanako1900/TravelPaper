package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestStartupRejectsInvalidSettingsWithoutLoggingValues(t *testing.T) {
	pass, secret := rand.Text(), rand.Text()+rand.Text()
	dsn := "postgres://" + url.UserPassword("local", pass).String() + "@localhost/travelpaper"
	for _, tt := range []struct {
		key, value, reason string
	}{
		{"AUTH_MODE", "", "AUTH_MODE must be dev or oidc"},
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

func (l *pipeListener) Close() error   { close(l.closed); return nil }
func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{} }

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
	go func() { done <- serve(ctx, srv, listener) }()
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
