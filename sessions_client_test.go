package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestSessionClientAppliesFirstSnapshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx := context.Background()
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"agents","agents":[{"pane_id":"w1:p1","status":"blocked"}]}`))
		time.Sleep(2 * time.Second) // mantém a conexão aberta o suficiente para o teste ler
	}))
	defer srv.Close()

	url := "ws" + srv.URL[len("http"):]
	store := NewSessionStore()
	changed := make(chan struct{}, 10)
	client := NewSessionClient(url, store, func() { changed <- struct{}{} })
	client.Start()
	defer client.Stop()

	select {
	case <-changed:
	case <-time.After(3 * time.Second):
		t.Fatal("onChange nao disparou dentro do timeout")
	}

	if got := store.Attention().Blocked; got != 1 {
		t.Fatalf("Attention().Blocked = %d, want 1", got)
	}
}

func TestSessionClientReconnectsAfterServerCloses(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		if n == 1 {
			c.Close(websocket.StatusNormalClosure, "bye") // primeira conexão cai na hora
			return
		}
		defer c.CloseNow()
		_ = c.Write(context.Background(), websocket.MessageText, []byte(`{"type":"agents","agents":[{"pane_id":"w1:p1","status":"working"}]}`))
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()

	url := "ws" + srv.URL[len("http"):]
	store := NewSessionStore()
	changed := make(chan struct{}, 10)
	client := NewSessionClient(url, store, func() { changed <- struct{}{} })
	client.reconnectDelay = 100 * time.Millisecond // acelera o teste
	client.Start()
	defer client.Stop()

	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("cliente nao reconectou e aplicou o snapshot da 2a conexao")
	}

	if hits.Load() < 2 {
		t.Fatalf("hits = %d, want >= 2 (deveria ter reconectado)", hits.Load())
	}
}

func TestSessionClientStopIsIdempotent(t *testing.T) {
	store := NewSessionStore()
	client := NewSessionClient("ws://127.0.0.1:1", store, nil)
	client.Start()
	client.Stop()
	client.Stop() // segunda chamada nao pode panicar (ex.: WM_DESTROY + WM_ENDSESSION no app real)
}
