package main

import (
	"os"
	"path/filepath"
	"strings"
)

// loadRelayEnv lê config.env e secrets.env (mesmo formato aceito por
// Import-RelayConfig em herdr-remote/relay/start.ps1) e devolve o ambiente
// do processo atual mesclado com os overrides dos arquivos — sem nunca
// sobrescrever uma variável já definida no ambiente real.
func loadRelayEnv(homeDir string) []string {
	env := os.Environ()
	set := make(map[string]bool, len(env))
	for _, kv := range env {
		if i := strings.IndexByte(kv, '='); i > 0 {
			set[kv[:i]] = true
		}
	}

	merged := append([]string{}, env...)
	for _, rel := range []string{
		filepath.Join(homeDir, ".config", "herdr-remote", "config.env"),
		filepath.Join(homeDir, ".config", "herdr-remote", "secrets.env"),
	} {
		for name, value := range parseEnvFile(rel) {
			if set[name] {
				continue
			}
			merged = append(merged, name+"="+value)
			set[name] = true
		}
	}
	return merged
}

// parseEnvFile faz o parsing de um arquivo KEY=value: ignora linhas vazias e
// comentários (#), separa no primeiro '=', valida o nome como identificador,
// remove aspas simples ou duplas envolventes do valor. Arquivo ausente
// devolve mapa vazio.
func parseEnvFile(path string) map[string]string {
	result := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return result
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		sep := strings.IndexByte(line, '=')
		if sep < 1 {
			continue
		}
		name := strings.TrimSpace(line[:sep])
		if !isValidEnvName(name) {
			continue
		}
		value := strings.TrimSpace(line[sep+1:])
		result[name] = unquote(value)
	}
	return result
}

func isValidEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		isLetter := (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_'
		isDigit := r >= '0' && r <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if i > 0 && !isLetter && !isDigit {
			return false
		}
	}
	return true
}

func unquote(value string) string {
	if len(value) >= 2 {
		first, last := value[0], value[len(value)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}

// envValue busca uma variável dentro de um slice "KEY=value".
func envValue(env []string, key string) (string, bool) {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):], true
		}
	}
	return "", false
}
