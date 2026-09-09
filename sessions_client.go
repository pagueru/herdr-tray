package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// SessionClient mantém uma conexão WebSocket com o relay, aplicando cada
// mensagem recebida no SessionStore e reconectando com backoff se a conexão
// cair -- nunca bloqueia o chamador (roda inteiro numa goroutine própria).
type SessionClient struct {
	url            string
	store          *SessionStore
	onChange       func()
	reconnectDelay time.Duration
	stopCh         chan struct{}
	stopOnce       sync.Once
}

func NewSessionClient(url string, store *SessionStore, onChange func()) *SessionClient {
	return &SessionClient{
		url:            url,
		store:          store,
		onChange:       onChange,
		reconnectDelay: 3 * time.Second,
		stopCh:         make(chan struct{}),
	}
}

func (c *SessionClient) Start() {
	go c.run()
}

// Stop é idempotente: onExit do tray pode ser disparado mais de uma vez em
// cenários reais (WM_DESTROY seguido de WM_ENDSESSION), e close(chan) duas
// vezes panicaria sem o sync.Once.
func (c *SessionClient) Stop() {
	c.stopOnce.Do(func() { close(c.stopCh) })
}

func (c *SessionClient) run() {
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}

		if err := c.connectAndRead(); err != nil {
			log.Printf("sessions: conexão com o relay caiu: %v", err)
		}

		select {
		case <-c.stopCh:
			return
		case <-time.After(c.reconnectDelay):
		}
	}
}

func (c *SessionClient) connectAndRead() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		select {
		case <-c.stopCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	conn, _, err := websocket.Dial(ctx, c.url, nil)
	if err != nil {
		return err
	}
	defer conn.CloseNow()

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		msg, err := decodeRelayMessage(data)
		if err != nil {
			log.Printf("sessions: mensagem inválida do relay: %v", err)
			continue
		}
		c.store.ApplyMessage(msg)
		if c.onChange != nil {
			c.onChange()
		}
	}
}
