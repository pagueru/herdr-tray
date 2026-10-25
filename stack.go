package main

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Stack orquestra relay e túnel como uma unidade, na mesma ordem de
// herdr-remote/relay/start.ps1: relay primeiro (fatal se falhar), túnel
// depois (soft-fail — se cair, o relay continua rodando local). Stop na
// ordem inversa: túnel primeiro, depois relay.
type Stack struct {
	relay        *ProcessManager
	tunnel       *ProcessManager // nil quando o modo resolvido é "none" ou cloudflared ausente
	sessionsWS   string
	sessionsHTTP string
	token        string
}

// NewStack lê o ambiente real (config.env/secrets.env + os.Environ()) e
// monta o Stack.
func NewStack() (*Stack, error) {
	home, _ := os.UserHomeDir()
	env := loadRelayEnv(home)
	return newStackFromEnv(env)
}

// newStackFromEnv valida o token exigido e o modo do túnel ANTES de
// instanciar qualquer manager (fail-fast, e testável sem depender de
// uv/cloudflared instalados).
func newStackFromEnv(env []string) (*Stack, error) {
	relayHost, _ := envValue(env, "HERDR_RELAY_HOST")
	if strings.TrimSpace(relayHost) == "" {
		relayHost = "127.0.0.1"
	}
	loopback := map[string]bool{"127.0.0.1": true, "::1": true, "localhost": true}
	normalizedHost := strings.ToLower(strings.Trim(strings.TrimSpace(relayHost), "[]"))

	home, _ := os.UserHomeDir()
	cfgPath := homeCloudflaredConfig(home)
	tunnelMode, _, tunnelErr := resolveTunnelMode(env, cfgPath)
	if tunnelErr != nil {
		return nil, tunnelErr
	}

	requiresToken := !loopback[normalizedHost] || tunnelMode != TunnelNone
	if requiresToken {
		token, _ := envValue(env, "HERDR_RELAY_TOKEN")
		if strings.TrimSpace(token) == "" {
			return nil, fmt.Errorf("HERDR_RELAY_TOKEN é obrigatório para bind fora de loopback ou túnel ativo")
		}
	}

	port := relayPort
	if v, ok := envValue(env, "HERDR_RELAY_PORT"); ok && v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			port = p
		}
	}

	relay, err := NewRelayManager(env, port)
	if err != nil {
		return nil, err
	}
	relay.Refresh()

	tunnel, err := NewTunnelManager(env, port)
	if err != nil {
		return nil, err
	}

	// A URL do WebSocket vai SEM token: o cliente manda o token por header
	// Authorization, e o erro de dial (que carrega a URL) não o leva mais ao
	// tray.log (TODO-022).
	token, _ := envValue(env, "HERDR_RELAY_TOKEN")
	host := fmt.Sprintf("%s:%d", relayHost, port)
	sessionsURL := url.URL{Scheme: "ws", Host: host, Path: "/"}

	// Mesmo host com esquema http: é o que a janela de sessões carrega no
	// WebView2. A própria página do relay lê o token da query string e
	// autodetecta o relay que a serviu (web/js/state.js:30), então não há
	// nada a configurar do lado do cliente.
	httpURL := url.URL{Scheme: "http", Host: host, Path: "/"}
	if token != "" {
		q := httpURL.Query()
		q.Set("token", token)
		httpURL.RawQuery = q.Encode()
	}

	return &Stack{
		relay: relay, tunnel: tunnel,
		sessionsWS:   sessionsURL.String(),
		sessionsHTTP: httpURL.String(),
		token:        token,
	}, nil
}

func (s *Stack) Start() error {
	if err := s.relay.Start(); err != nil {
		return fmt.Errorf("relay: %w", err)
	}
	if s.tunnel == nil {
		return nil
	}
	if err := s.tunnel.Start(); err != nil {
		return fmt.Errorf("relay ok, túnel falhou: %w", err)
	}
	return nil
}

func (s *Stack) Stop() error {
	var tunnelErr error
	if s.tunnel != nil {
		tunnelErr = s.tunnel.Stop()
	}
	if relayErr := s.relay.Stop(); relayErr != nil {
		return relayErr
	}
	return tunnelErr
}

func (s *Stack) IsRunning() bool { return s.relay.IsRunning() }

// RefreshRelay reavalia o estado do relay contra a porta real — chamado
// periodicamente pelo ticker da UI, não só na construção do Stack, para que
// um relay adotado por Refresh() (sem `cmd`, sem watchProcess) que depois
// morra por fora seja reconhecido como parado (ver ProcessManager.Refresh).
func (s *Stack) RefreshRelay() { s.relay.Refresh() }

// ReapOrphanedTunnel derruba o túnel se o relay morreu sem passar pelo
// Stop() do Stack (crash, kill externo) — replica start.ps1:262-284, cujo
// loop de supervisão acopla a vida do túnel à do relay. Chamado
// periodicamente pela UI.
func (s *Stack) ReapOrphanedTunnel() {
	if s.tunnel == nil {
		return
	}
	if !s.relay.IsRunning() && s.tunnel.IsRunning() {
		_ = s.tunnel.Stop()
	}
}

// SessionsWSURL é a URL de conexão do cliente WebSocket de sessões (mesmo
// host/porta que o relay já usa, sem token: ver RelayToken).
func (s *Stack) SessionsWSURL() string { return s.sessionsWS }

// RelayToken é o token do relay, enviado pelo cliente WebSocket em header.
func (s *Stack) RelayToken() string { return s.token }

// SessionsHTTPURL é a URL da web UI que o relay serve, usada pela janela de
// sessões no WebView2.
func (s *Stack) SessionsHTTPURL() string { return s.sessionsHTTP }

func (s *Stack) StatusText() string {
	if s.tunnel == nil {
		return fmt.Sprintf("relay %s (sem túnel)", s.relay.Status())
	}
	return fmt.Sprintf("relay %s, túnel %s", s.relay.Status(), s.tunnel.Status())
}
