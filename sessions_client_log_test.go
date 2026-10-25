package main

import (
	"bytes"
	"context"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// syncBuffer é o destino do log nos testes: a goroutine do cliente escreve
// enquanto o teste lê.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureLog(t *testing.T) *syncBuffer {
	t.Helper()
	b := &syncBuffer{}
	prev := log.Writer()
	log.SetOutput(b)
	t.Cleanup(func() { log.SetOutput(prev) })
	return b
}

func waitFor(t *testing.T, b *syncBuffer, substr string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(b.String(), substr) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("log sem %q depois de 2s", substr)
}

func waitDone(t *testing.T, c *SessionClient) {
	t.Helper()
	select {
	case <-c.done:
	case <-time.After(2 * time.Second):
		t.Fatal("run não saiu depois do Stop")
	}
}

const dropMsg = "conexão com o relay caiu"

func TestSessionClientLogsDropOnce(t *testing.T) {
	logs := captureLog(t)
	client := NewSessionClient("ws://127.0.0.1:1", "SECRETtok1234567890", NewSessionStore(), nil)
	client.reconnectDelay = 10 * time.Millisecond
	client.Start()
	time.Sleep(300 * time.Millisecond)
	client.Stop()
	waitDone(t, client)

	got := logs.String()
	if n := strings.Count(got, dropMsg); n != 1 {
		t.Fatalf("%d linhas de queda, want 1:\n%s", n, got)
	}
	if !strings.Contains(got, "127.0.0.1:1") {
		t.Fatalf("queda sem host e porta: %s", got)
	}
	if strings.Contains(got, "SECRETtok1234567890") {
		t.Fatal("token no log")
	}
}

func TestSessionClientLogsRecovery(t *testing.T) {
	logs := captureLog(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	client := NewSessionClient("ws://"+addr+"/", "", NewSessionStore(), nil)
	client.reconnectDelay = 10 * time.Millisecond
	client.Start()
	defer client.Stop()
	waitFor(t, logs, dropMsg)

	l2, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _, _ = c.Read(ctx)
	}))
	srv.Listener.Close()
	srv.Listener = l2
	srv.Start()
	defer srv.Close()

	waitFor(t, logs, "voltou após")
	got := logs.String()
	if n := strings.Count(got, dropMsg); n != 1 {
		t.Fatalf("%d linhas de queda, want 1:\n%s", n, got)
	}
	if n := strings.Count(got, "voltou após"); n != 1 {
		t.Fatalf("%d linhas de volta, want 1:\n%s", n, got)
	}
	if !strings.Contains(got, "tentativa(s)") {
		t.Fatalf("volta sem contagem de tentativas: %s", got)
	}
}

func TestSessionClientStopDoesNotLogDrop(t *testing.T) {
	logs := captureLog(t)
	connected := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		connected <- struct{}{}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _, _ = c.Read(ctx)
	}))
	defer srv.Close()

	client := NewSessionClient("ws"+srv.URL[len("http"):], "", NewSessionStore(), nil)
	client.Start()
	select {
	case <-connected:
	case <-time.After(2 * time.Second):
		t.Fatal("não conectou")
	}
	client.Stop()
	waitDone(t, client)
	if strings.Contains(logs.String(), dropMsg) {
		t.Fatalf("Stop registrou queda: %s", logs.String())
	}
}
