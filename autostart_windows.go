package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	runKey       = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	runVal       = "herdr-tray"
	legacyRunVal = "herdr-remote-relay"
)

// AutostartStore abstrai o registro de autostart (borda testável).
type AutostartStore interface {
	IsEnabled() bool
	IsBroken() bool
	Enable() error
	Disable() error
}

// regStore implementa AutostartStore via reg.exe.
type regStore struct{}

func (regStore) IsEnabled() bool {
	val, ok := readAutostartValue(runVal)
	if !ok {
		return false
	}
	return fileExists(exePathFromValue(val))
}

func (regStore) IsBroken() bool {
	val, ok := readAutostartValue(runVal)
	if !ok {
		return false
	}
	return isBrokenPath(val)
}

// canonicalExePath é o único caminho de instalação válido em produção (ver
// README, seção Deploy): o exe do repositório é só para desenvolvimento.
func canonicalExePath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "herdr-tray", "bin", "herdr-tray.exe")
}

// isBrokenPath reporta quebrado tanto o caso já coberto (arquivo apagado)
// quanto o achado ao vivo em 2026-09-05: o registro aponta pro exe de
// desenvolvimento, que existe no disco e por isso passava como "funcionando"
// mesmo nunca sendo o binário que o usuário realmente atualiza.
func isBrokenPath(val string) bool {
	path := exePathFromValue(val)
	if !fileExists(path) {
		return true
	}
	return !strings.EqualFold(filepath.Clean(path), filepath.Clean(canonicalExePath()))
}

// Enable registra o exe atual e remove a entrada legada do relay antigo, se
// existir, para não subir os dois autostarts no mesmo boot.
func (regStore) Enable() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := newCmd("reg", regAddArgs(runVal, fmt.Sprintf(`"%s" -start-server`, exe))...).Run(); err != nil {
		return err
	}
	_ = newCmd("reg", regDeleteArgs(legacyRunVal)...).Run() // ignora erro: pode já não existir
	return nil
}

func (regStore) Disable() error {
	return newCmd("reg", regDeleteArgs(runVal)...).Run()
}

func regAddArgs(name, data string) []string {
	return []string{"add", runKey, "/v", name, "/t", "REG_SZ", "/d", data, "/f"}
}

func regQueryArgs(name string) []string {
	return []string{"query", runKey, "/v", name}
}

func regDeleteArgs(name string) []string {
	return []string{"delete", runKey, "/v", name, "/f"}
}

func readAutostartValue(name string) (string, bool) {
	out, err := newCmd("reg", regQueryArgs(name)...).Output()
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "REG_SZ") {
			continue
		}
		idx := strings.Index(line, "REG_SZ")
		val := strings.TrimSpace(line[idx+len("REG_SZ"):])
		if val != "" {
			return val, true
		}
	}
	return "", false
}

func exePathFromValue(val string) string {
	val = strings.TrimSpace(val)
	if strings.HasPrefix(val, `"`) {
		if end := strings.Index(val[1:], `"`); end >= 0 {
			return val[1 : 1+end]
		}
	}
	if i := strings.IndexAny(val, " "); i >= 0 {
		return val[:i]
	}
	return val
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
