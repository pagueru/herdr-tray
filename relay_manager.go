package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const relayPort = 8375

// relayDir é o caminho local do clone de herdr-remote. Fixo porque é uma
// instalação single-user; ajustável via HERDR_TRAY_RELAY_DIR.
func relayDir() string {
	if v := os.Getenv("HERDR_TRAY_RELAY_DIR"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Documents", "GitHub", "herdr-remote")
}

// uvExecutable resolve o binário do uv: override explícito primeiro
// (HERDR_TRAY_UV), depois caminho fixo (determinismo — evita depender da
// ordem do PATH, hoje com 3 uv.exe distintos, ERR-20260902-001), e só then
// `lookPath("uv")` — que reintroduz a ambiguidade original numa máquina sem
// o caminho fixo. O caminho resolvido é sempre logado por NewRelayManager,
// para não repetir o troubleshooting às cegas de 2026-09-05.
func uvExecutable() (string, error) {
	if v := os.Getenv("HERDR_TRAY_UV"); v != "" {
		if _, err := os.Stat(v); err == nil {
			return v, nil
		}
	}
	home := os.Getenv("USERPROFILE")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	fixed := filepath.Join(home, ".local", "bin", "uv.exe")
	if _, err := os.Stat(fixed); err == nil {
		return fixed, nil
	}
	return lookPath("uv")
}

// NewRelayManager monta o ProcessManager do relay: comando `uv run
// relay/herdr_relay.py`, ambiente `env` (já mesclado de
// config.env/secrets.env por loadRelayEnv), e readiness por HTTP em
// /api/vapid-public-key (rota pública, sem token — herdr_relay.py:1919,
// sempre 200 mesmo sem VAPID configurado — herdr_relay.py:2014-2020). A URL
// usa HERDR_RELAY_HOST, não 127.0.0.1 fixo: o relay faz bind EXCLUSIVO
// nesse host (herdr_relay.py:2600) e neste ambiente é 192.168.1.185, não
// loopback — confirmado ao vivo em 2026-09-05.
func NewRelayManager(env []string, port int) (*ProcessManager, error) {
	uv, err := uvExecutable()
	if err != nil {
		return nil, fmt.Errorf("uv não encontrado: %w", err)
	}
	dir := relayDir()
	script := filepath.Join(dir, "relay", "herdr_relay.py")
	if _, err := os.Stat(script); err != nil {
		return nil, fmt.Errorf("script do relay não encontrado em %s: %w", script, err)
	}

	relayHost, _ := envValue(env, "HERDR_RELAY_HOST")
	if strings.TrimSpace(relayHost) == "" {
		relayHost = "127.0.0.1"
	}

	pm := NewProcessManager(
		"relay", uv,
		[]string{"run", script},
		dir, env,
		filepath.Join(os.Getenv("LOCALAPPDATA"), "herdr-tray", "relay.log"),
	)
	pm.host = relayHost
	pm.port = port
	pm.processMatch = "herdr_relay"
	url := fmt.Sprintf("http://%s:%d/api/vapid-public-key", dialHost(relayHost), port)
	pm.readyCheck = func() bool { return waitHTTPReady(url, 45*time.Second) }
	log.Printf("relay: uv=%s dir=%s host=%s porta=%d", uv, dir, relayHost, port)
	return pm, nil
}
