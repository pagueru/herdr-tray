package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.env")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseEnvFileBasic(t *testing.T) {
	path := writeTemp(t, "# comentário\n\nHERDR_RELAY_HOST=192.168.1.185\nHERDR_TUNNEL_NAME=\"herdr\"\nHERDR_TUNNEL_MODE='named'\n")
	got := parseEnvFile(path)
	want := map[string]string{
		"HERDR_RELAY_HOST":  "192.168.1.185",
		"HERDR_TUNNEL_NAME": "herdr",
		"HERDR_TUNNEL_MODE": "named",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("got[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func TestParseEnvFileMissing(t *testing.T) {
	got := parseEnvFile(filepath.Join(t.TempDir(), "nao-existe.env"))
	if len(got) != 0 {
		t.Fatalf("arquivo ausente deveria devolver mapa vazio, got %v", got)
	}
}

func TestParseEnvFileRejectsInvalidName(t *testing.T) {
	path := writeTemp(t, "1BAD=x\nHERDR_OK=y\n")
	got := parseEnvFile(path)
	if _, ok := got["1BAD"]; ok {
		t.Fatal("nome de variável inválido não deveria ser aceito")
	}
	if got["HERDR_OK"] != "y" {
		t.Fatalf("HERDR_OK deveria ser aceito, got %v", got)
	}
}

func TestEnvValue(t *testing.T) {
	env := []string{"A=1", "HERDR_RELAY_HOST=192.168.1.185"}
	v, ok := envValue(env, "HERDR_RELAY_HOST")
	if !ok || v != "192.168.1.185" {
		t.Fatalf("envValue = %q, %v, want 192.168.1.185, true", v, ok)
	}
	if _, ok := envValue(env, "AUSENTE"); ok {
		t.Fatal("chave ausente não deveria ser encontrada")
	}
}

func TestLoadRelayEnvDoesNotOverrideExisting(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "herdr-remote")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.env"), []byte("HERDR_RELAY_PORT=9999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_RELAY_PORT", "8375")

	env := loadRelayEnv(home)
	v, ok := envValue(env, "HERDR_RELAY_PORT")
	if !ok || v != "8375" {
		t.Fatalf("variável de ambiente real deveria vencer o arquivo: got %q, %v", v, ok)
	}
}
