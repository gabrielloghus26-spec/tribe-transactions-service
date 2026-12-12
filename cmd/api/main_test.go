package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRunFailsFastOnInvalidConfig(t *testing.T) {
	t.Parallel()

	err := run(slog.New(slog.NewTextHandler(io.Discard, nil)), func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("run() error = %v, want a DATABASE_URL error", err)
	}
}

// TestServeShutsDownGracefully cancels the context while a request is in
// flight and checks that the request still completes before serve returns.
func TestServeShutsDownGracefully(t *testing.T) {
	t.Parallel()

	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "done")
	})

	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- serve(ctx, ln, handler, 5*time.Second) }()

	type result struct {
		body string
		err  error
	}
	response := make(chan result, 1)
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+ln.Addr().String(), http.NoBody)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			response <- result{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		response <- result{body: string(body), err: err}
	}()

	<-started
	cancel() // like SIGTERM arriving mid-request

	select {
	case err := <-served:
		t.Fatalf("serve returned %v before the in-flight request finished", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	if r := <-response; r.err != nil || r.body != "done" {
		t.Errorf("in-flight request = (%q, %v), want (\"done\", nil)", r.body, r.err)
	}
	if err := <-served; err != nil {
		t.Errorf("serve() error = %v, want nil", err)
	}

	// The listener is closed: new connections are refused.
	if conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", ln.Addr().String()); err == nil {
		_ = conn.Close()
		t.Error("server still accepts connections after shutdown")
	}
}

func TestServeReportsListenerFailure(t *testing.T) {
	t.Parallel()

	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = ln.Close() // Serve fails immediately on a closed listener

	if err := serve(t.Context(), ln, http.NotFoundHandler(), time.Second); err == nil {
		t.Error("serve() error = nil, want an error")
	}
}
