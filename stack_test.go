package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type eventRunner struct {
	label  string
	events *[]string
}

func (r eventRunner) Start(name string, args []string, dir string, env []string, logFile *os.File) (*exec.Cmd, error) {
	*r.events = append(*r.events, r.label+":start")
	// "ping" demora ~30s: precisa estar vivo quando Stop() rodar logo em
	// seguida, senão watchProcess já zerou s.cmd e Stop() cairia no branch
	// "sem cmd" sem nunca chamar KillTree (não registraria o ":stop").
	cmd := exec.Command("ping", "127.0.0.1", "-n", "30")
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
func (r eventRunner) KillTree(pid int) error {
	*r.events = append(*r.events, r.label+":stop")
	// Mata de verdade o "ping" de 30s (senão sobrevive ao teste em background).
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
	return nil
}

type failingRunner struct{}

func (failingRunner) Start(name string, args []string, dir string, env []string, logFile *os.File) (*exec.Cmd, error) {
	return nil, fmt.Errorf("boom")
}
func (failingRunner) KillTree(pid int) error { return nil }

func TestStackStartStopOrder(t *testing.T) {
	var events []string
	relay := NewProcessManager("relay", "relaystub", nil, "", nil, filepath.Join(t.TempDir(), "relay.log"))
	relay.runner = eventRunner{label: "relay", events: &events}

	tunnel := NewProcessManager("tunnel", "tunnelstub", nil, "", nil, filepath.Join(t.TempDir(), "tunnel.log"))
	tunnel.runner = eventRunner{label: "tunnel", events: &events}

	s := &Stack{relay: relay, tunnel: tunnel}

	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	want := []string{"relay:start", "tunnel:start", "tunnel:stop", "relay:stop"}
	if len(events) != len(want) {
		t.Fatalf("eventos = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("evento[%d] = %q, want %q (todos: %v)", i, events[i], want[i], events)
		}
	}
}

func TestStackStartRelayFailurePreventsTunnel(t *testing.T) {
	var events []string
	relay := NewProcessManager("relay", "relaystub", nil, "", nil, filepath.Join(t.TempDir(), "relay.log"))
	relay.runner = failingRunner{}

	tunnel := NewProcessManager("tunnel", "tunnelstub", nil, "", nil, filepath.Join(t.TempDir(), "tunnel.log"))
	tunnel.runner = eventRunner{label: "tunnel", events: &events}

	s := &Stack{relay: relay, tunnel: tunnel}
	if err := s.Start(); err == nil {
		t.Fatal("Start deveria falhar quando o relay falha")
	}
	if len(events) != 0 {
		t.Fatalf("túnel não deveria ter iniciado: %v", events)
	}
}

func TestReapOrphanedTunnelStopsWhenRelayDead(t *testing.T) {
	var events []string
	relay := NewProcessManager("relay", "relaystub", nil, "", nil, filepath.Join(t.TempDir(), "relay.log"))
	relay.runner = eventRunner{label: "relay", events: &events}
	tunnel := NewProcessManager("tunnel", "tunnelstub", nil, "", nil, filepath.Join(t.TempDir(), "tunnel.log"))
	tunnel.runner = eventRunner{label: "tunnel", events: &events}

	s := &Stack{relay: relay, tunnel: tunnel}
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := relay.Stop(); err != nil { // simula o relay morrendo sem passar por Stack.Stop
		t.Fatalf("Stop relay: %v", err)
	}

	s.ReapOrphanedTunnel()

	if tunnel.IsRunning() {
		t.Fatal("ReapOrphanedTunnel deveria ter derrubado o túnel órfão")
	}
}

func TestRefreshRelayDelegatesToProcessManager(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	relay := NewProcessManager("relay", "relaystub", nil, "", nil, filepath.Join(t.TempDir(), "relay.log"))
	relay.port = port
	relay.host = "127.0.0.1"
	s := &Stack{relay: relay, tunnel: nil}

	s.RefreshRelay()
	if !s.IsRunning() {
		t.Fatal("RefreshRelay deveria reconhecer o relay já rodando")
	}

	ln.Close()
	time.Sleep(50 * time.Millisecond)
	s.RefreshRelay()
	if s.IsRunning() {
		t.Fatal("RefreshRelay deveria reconhecer que o relay morreu")
	}
}

func TestNewStackRequiresTokenForLAN(t *testing.T) {
	env := []string{"HERDR_RELAY_HOST=192.168.1.185", "HERDR_TUNNEL_MODE=none"}
	if _, err := newStackFromEnv(env); err == nil {
		t.Fatal("esperava erro exigindo HERDR_RELAY_TOKEN para bind fora de loopback")
	}
}

func TestNewStackRequiresTokenForTunnel(t *testing.T) {
	env := []string{"HERDR_RELAY_HOST=127.0.0.1", "HERDR_TUNNEL_MODE=temp"}
	if _, err := newStackFromEnv(env); err == nil {
		t.Fatal("esperava erro exigindo HERDR_RELAY_TOKEN quando o túnel está ativo")
	}
}

func TestNewStackNoTokenRequiredLoopbackNoTunnel(t *testing.T) {
	env := []string{"HERDR_RELAY_HOST=127.0.0.1", "HERDR_TUNNEL_MODE=none", "HERDR_RELAY_TOKEN="}
	_, err := newStackFromEnv(env)
	if err != nil && strings.Contains(err.Error(), "HERDR_RELAY_TOKEN") {
		t.Fatalf("não deveria exigir token neste cenário: %v", err)
	}
}

func TestNewStackPropagatesInvalidTunnelMode(t *testing.T) {
	env := []string{"HERDR_RELAY_HOST=127.0.0.1", "HERDR_TUNNEL_MODE=bogus", "HERDR_RELAY_TOKEN=x"}
	if _, err := newStackFromEnv(env); err == nil {
		t.Fatal("esperava erro propagado de HERDR_TUNNEL_MODE inválido")
	}
}

// O token sai da URL do WebSocket e vai por header (TODO-022): erro de dial
// carrega a URL, e URL com token ia parar no tray.log.
func TestSessionsWSURLOmitsToken(t *testing.T) {
	env := []string{"HERDR_RELAY_HOST=192.168.1.185", "HERDR_RELAY_TOKEN=abc123", "HERDR_RELAY_PORT=9999", "HERDR_TUNNEL_MODE=none"}
	s, err := newStackFromEnv(env)
	if err != nil {
		t.Fatalf("newStackFromEnv: %v", err)
	}
	want := "ws://192.168.1.185:9999/"
	if got := s.SessionsWSURL(); got != want {
		t.Fatalf("SessionsWSURL() = %q, want %q", got, want)
	}
	if got := s.RelayToken(); got != "abc123" {
		t.Fatalf("RelayToken() = %q, want abc123", got)
	}
}

func TestSessionsWSURLDefaultsToLoopbackNoToken(t *testing.T) {
	env := []string{"HERDR_TUNNEL_MODE=none"}
	s, err := newStackFromEnv(env)
	if err != nil {
		t.Fatalf("newStackFromEnv: %v", err)
	}
	want := "ws://127.0.0.1:8375/"
	if got := s.SessionsWSURL(); got != want {
		t.Fatalf("SessionsWSURL() = %q, want %q", got, want)
	}
}

func TestSessionsHTTPURLEscapesToken(t *testing.T) {
	env := []string{"HERDR_TUNNEL_MODE=none", "HERDR_RELAY_TOKEN=a+b=c&d"}
	s, err := newStackFromEnv(env)
	if err != nil {
		t.Fatalf("newStackFromEnv: %v", err)
	}
	want := "http://127.0.0.1:8375/?token=a%2Bb%3Dc%26d"
	if got := s.SessionsHTTPURL(); got != want {
		t.Fatalf("SessionsHTTPURL() = %q, want %q (token deve ser URL-encoded)", got, want)
	}
}

func TestSessionsHTTPURLUsesSameHostPortAndToken(t *testing.T) {
	env := []string{
		"HERDR_RELAY_HOST=192.168.1.185",
		"HERDR_RELAY_TOKEN=abc123",
		"HERDR_RELAY_PORT=9999",
		"HERDR_TUNNEL_MODE=none",
	}
	s, err := newStackFromEnv(env)
	if err != nil {
		t.Fatalf("newStackFromEnv: %v", err)
	}
	want := "http://192.168.1.185:9999/?token=abc123"
	if got := s.SessionsHTTPURL(); got != want {
		t.Errorf("SessionsHTTPURL() = %q, want %q", got, want)
	}
	// A URL do WebSocket segue no mesmo host e porta, sem o token, que vai
	// por header.
	if ws := s.SessionsWSURL(); ws != "ws://192.168.1.185:9999/" {
		t.Errorf("SessionsWSURL() mudou: %q", ws)
	}
}

func TestSessionsHTTPURLWithoutToken(t *testing.T) {
	s, err := newStackFromEnv([]string{"HERDR_TUNNEL_MODE=none"})
	if err != nil {
		t.Fatalf("newStackFromEnv: %v", err)
	}
	if got := s.SessionsHTTPURL(); got != "http://127.0.0.1:8375/" {
		t.Errorf("SessionsHTTPURL() = %q", got)
	}
}
