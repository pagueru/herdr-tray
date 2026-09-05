package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveTunnelModeNone(t *testing.T) {
	mode, name, err := resolveTunnelMode(nil, filepath.Join(t.TempDir(), "nao-existe.yml"))
	if err != nil || mode != TunnelNone || name != "" {
		t.Fatalf("got %v, %q, %v, want TunnelNone, \"\", nil", mode, name, err)
	}
}

func TestResolveTunnelModeNamed(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config-herdr.yml")
	if err := os.WriteFile(cfgPath, []byte("tunnel: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"HERDR_TUNNEL_MODE=named", "HERDR_TUNNEL_NAME=herdr"}
	mode, name, err := resolveTunnelMode(env, cfgPath)
	if err != nil || mode != TunnelNamed || name != "herdr" {
		t.Fatalf("got %v, %q, %v, want TunnelNamed, \"herdr\", nil", mode, name, err)
	}
}

func TestResolveTunnelModeNamedFallsBackWithoutConfig(t *testing.T) {
	env := []string{"HERDR_TUNNEL_MODE=named", "HERDR_TUNNEL_NAME=herdr"}
	mode, _, err := resolveTunnelMode(env, filepath.Join(t.TempDir(), "nao-existe.yml"))
	if err != nil || mode != TunnelTemp {
		t.Fatalf("got %v, %v, want TunnelTemp, nil (fallback sem config)", mode, err)
	}
}

func TestResolveTunnelModeNamedFallsBackWithoutName(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config-herdr.yml")
	if err := os.WriteFile(cfgPath, []byte("tunnel: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"HERDR_TUNNEL_MODE=named"}
	mode, _, err := resolveTunnelMode(env, cfgPath)
	if err != nil || mode != TunnelTemp {
		t.Fatalf("got %v, %v, want TunnelTemp, nil (fallback sem nome)", mode, err)
	}
}

func TestResolveTunnelModeTemp(t *testing.T) {
	env := []string{"HERDR_TUNNEL_MODE=temp"}
	mode, _, err := resolveTunnelMode(env, filepath.Join(t.TempDir(), "nao-existe.yml"))
	if err != nil || mode != TunnelTemp {
		t.Fatalf("got %v, %v, want TunnelTemp, nil", mode, err)
	}
}

func TestResolveTunnelModeInvalid(t *testing.T) {
	env := []string{"HERDR_TUNNEL_MODE=bogus"}
	_, _, err := resolveTunnelMode(env, filepath.Join(t.TempDir(), "nao-existe.yml"))
	if err == nil {
		t.Fatal("esperava erro para HERDR_TUNNEL_MODE inválido")
	}
}
