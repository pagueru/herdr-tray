package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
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
	return !fileExists(exePathFromValue(val))
}

// Enable registra o exe atual e remove a entrada legada do relay antigo, se
// existir, para não subir os dois autostarts no mesmo boot.
func (regStore) Enable() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := hiddenCommand("reg", regAddArgs(runVal, fmt.Sprintf(`"%s" -start-server`, exe))...).Run(); err != nil {
		return err
	}
	_ = hiddenCommand("reg", regDeleteArgs(legacyRunVal)...).Run() // ignora erro: pode já não existir
	return nil
}

func (regStore) Disable() error {
	return hiddenCommand("reg", regDeleteArgs(runVal)...).Run()
}

// hiddenCommand monta um exec.Cmd sem janela de console — sem isso, todo
// `reg.exe` chamado a partir do tray (que roda -H=windowsgui, sem console
// próprio) abre uma janela nova e some, piscando na tela do usuário a cada
// invocação (achado ao vivo em 2026-09-05: reg query rodando a cada tick de
// 5s do ticker da UI piscava um cmd na tela).
func hiddenCommand(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	return cmd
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
	out, err := hiddenCommand("reg", regQueryArgs(name)...).Output()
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
