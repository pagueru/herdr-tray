package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// SessionClient mantém uma conexão WebSocket com o relay, aplicando cada
// mensagem recebida no SessionStore e reconectando com backoff se a conexão
// cair -- nunca bloqueia o chamador (roda inteiro numa goroutine própria).
type SessionClient struct {
	url            string
	token          string
	store          *SessionStore
	onChange       func()
	reconnectDelay time.Duration
	stopCh         chan struct{}
	stopOnce       sync.Once

	// Modo celular acionado pelo celular (TODO-038): o relay repassa o pedido
	// por esta conexão e o tray publica o estado de volta. mu guarda a troca
	// da conexão, a última mensagem publicada e o handler; o Write em si a
	// coder/websocket aceita concorrente com o Read.
	mu      sync.Mutex
	conn    *websocket.Conn
	last    []byte
	onPhone func(on bool)
}

// trayHeader identifica esta conexão no relay como a do herdr-tray, a única
// que recebe o pedido de modo celular.
const trayHeader = "X-Herdr-Tray"

// SetPhoneRequestHandler define quem atende o "phone_mode_request" do relay.
func (c *SessionClient) SetPhoneRequestHandler(h func(on bool)) {
	c.mu.Lock()
	c.onPhone = h
	c.mu.Unlock()
}

// Publish manda msg ao relay agora, se conectado, e a guarda para reenviar a
// cada reconexão (o relay reiniciado não sabe o estado do tray).
func (c *SessionClient) Publish(msg any) {
	data, err := json.Marshal(msg)
	if err != nil {
		log.Printf("sessions: mensagem para o relay não serializa: %v", err)
		return
	}
	c.mu.Lock()
	c.last = data
	conn := c.conn
	c.mu.Unlock()
	if conn != nil {
		c.write(conn, data)
	}
}

func (c *SessionClient) write(conn *websocket.Conn, data []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		log.Printf("sessions: escrever no relay falhou: %v", err)
	}
}

// NewSessionClient recebe o token à parte da URL: ele vai no header
// Authorization, nunca na query string (TODO-022).
func NewSessionClient(url, token string, store *SessionStore, onChange func()) *SessionClient {
	return &SessionClient{
		url:            url,
		token:          token,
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

	header := http.Header{trayHeader: []string{"1"}}
	if c.token != "" {
		header.Set("Authorization", "Bearer "+c.token)
	}
	conn, _, err := websocket.Dial(ctx, c.url, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		return err
	}
	defer conn.CloseNow()

	c.mu.Lock()
	c.conn = conn
	last := c.last
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.mu.Unlock()
	}()
	if last != nil {
		c.write(conn, last)
	}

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
		if msg.Type == "phone_mode_request" {
			c.mu.Lock()
			h := c.onPhone
			c.mu.Unlock()
			if h != nil && msg.On != nil {
				h(*msg.On)
			}
			continue
		}
		c.store.ApplyMessage(msg)
		if c.onChange != nil {
			c.onChange()
		}
	}
}
