package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TunnelMode espelha HERDR_TUNNEL_MODE de herdr-remote/relay/start.ps1.
type TunnelMode string

const (
	TunnelNone  TunnelMode = "none"
	TunnelNamed TunnelMode = "named"
	TunnelTemp  TunnelMode = "temp"
)

func homeCloudflaredConfig(home string) string {
	return filepath.Join(home, ".cloudflared", "config-herdr.yml")
}

// resolveTunnelMode replica o fallback de start.ps1: modo "named" sem nome
// ou sem arquivo de config vira "temp" (com aviso); modo vazio/ausente vira
// "none"; modo desconhecido é erro — start.ps1:153-156 sai com código 1;
// devolver "none" em silêncio (design anterior) esconderia um typo em
// HERDR_TUNNEL_MODE e destravaria incorretamente a exigência de token.
func resolveTunnelMode(env []string, cloudflaredConfigPath string) (TunnelMode, string, error) {
	mode, hasMode := envValue(env, "HERDR_TUNNEL_MODE")
	normalized := strings.ToLower(strings.TrimSpace(mode))
	if !hasMode || normalized == "" {
		return TunnelNone, "", nil
	}
	name, _ := envValue(env, "HERDR_TUNNEL_NAME")
	switch TunnelMode(normalized) {
	case TunnelNone:
		return TunnelNone, "", nil
	case TunnelNamed:
		if strings.TrimSpace(name) == "" {
			log.Printf("HERDR_TUNNEL_MODE=named requer HERDR_TUNNEL_NAME; usando túnel temporário")
			return TunnelTemp, "", nil
		}
		if _, err := os.Stat(cloudflaredConfigPath); err != nil {
			log.Printf("config do túnel nomeado não encontrada em %s; usando túnel temporário", cloudflaredConfigPath)
			return TunnelTemp, "", nil
		}
		return TunnelNamed, name, nil
	case TunnelTemp:
		return TunnelTemp, "", nil
	default:
		return TunnelNone, "", fmt.Errorf("HERDR_TUNNEL_MODE inválido: %q (esperado none, named ou temp)", mode)
	}
}

// NewTunnelManager monta o ProcessManager do túnel cloudflared. Devolve
// (nil, nil) tanto para modo "none" quanto para cloudflared ausente no
// PATH — replica o soft-fail de start.ps1:213-216: sem cloudflared, o relay
// segue funcionando, só o túnel não sobe.
func NewTunnelManager(env []string, port int) (*ProcessManager, error) {
	home, _ := os.UserHomeDir()
	cfgPath := homeCloudflaredConfig(home)

	mode, name, err := resolveTunnelMode(env, cfgPath)
	if err != nil {
		return nil, err
	}
	if mode == TunnelNone {
		return nil, nil
	}

	cloudflared, err := lookPath("cloudflared")
	if err != nil {
		log.Printf("cloudflared não encontrado no PATH; túnel desabilitado, relay seguirá local. Instale com: winget install --id Cloudflare.cloudflared -e")
		return nil, nil
	}

	var args []string
	if mode == TunnelNamed {
		args = []string{"tunnel", "--config", cfgPath, "run", name}
	} else {
		args = []string{"tunnel", "--url", fmt.Sprintf("http://localhost:%d", port)}
	}

	pm := NewProcessManager(
		"tunnel", cloudflared, args, "", env,
		filepath.Join(os.Getenv("LOCALAPPDATA"), "herdr-tray", "tunnel.log"),
	)
	// Settle de 4s (mesmo de start.ps1) e nada mais: quem decide "vivo ou
	// morto" é o Start() genérico via watchProcess (s.cmd == nil), não esta
	// closure — evita a auto-referência frágil do design anterior.
	pm.readyCheck = func() bool {
		time.Sleep(4 * time.Second)
		return true
	}
	return pm, nil
}
