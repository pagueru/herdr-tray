package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// lookPath é sobrescrevível em teste.
var lookPath = exec.LookPath

// newCmd é sobrescrevível em teste e é o único ponto que cria *exec.Cmd
// neste arquivo. Esconde a janela por padrão: SEM isso, todo comando
// auxiliar (taskkill, netstat, powershell) chamado a partir do tray
// (-H=windowsgui, sem console próprio) abre uma janela nova e some,
// piscando na tela do usuário — achado ao vivo em 2026-09-05 (primeiro em
// reg.exe via ticker de 5s, depois em taskkill via Stop(), sempre o mesmo
// padrão: HideWindow faltando num call site novo). Centralizar aqui em vez
// de repetir SysProcAttr em cada call site evita reintroduzir a classe
// inteira do bug da próxima vez que alguém rodar `newCmd(...)`.
var newCmd = func(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	return cmd
}

// newGUICmd cria comando para um processo com JANELA PRÓPRIA -- hoje só o
// modo --sessions do próprio exe. Diferente de newCmd de propósito:
// HideWindow define wShowWindow = SW_HIDE no STARTUPINFO e CREATE_NO_WINDOW
// existe para processo de console, e nenhum dos dois é o que se quer numa
// janela que o usuário pediu para ver. Sobrescrevível em teste.
var newGUICmd = func(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}

// osCommandRunner executa comandos reais do sistema operacional.
type osCommandRunner struct{}

func (osCommandRunner) Start(name string, args []string, dir string, env []string, logFile *os.File) (*exec.Cmd, error) {
	cmd := newCmd(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if env != nil {
		cmd.Env = env
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// KillTree mata a árvore do PID. Um erro do taskkill é ignorado quando o
// processo já não existe mais (race entre o caller checar o cmd e o
// processo morrer sozinho antes do kill) — o estado desejado já foi
// alcançado, e reportar isso como falha real é ruído (ERR visto ao vivo em
// 2026-09-05: "Falha ao parando: exit status 255").
func (osCommandRunner) KillTree(pid int) error {
	err := newCmd("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()
	if err != nil && !processExists(pid) {
		return nil
	}
	return err
}

// processExists reaproveita a mesma consulta usada para validar órfãos: PID
// sem CommandLine não existe mais.
func processExists(pid int) bool {
	return processCommandLine(pid) != ""
}

// osProcessInspector inspeciona porta e processo dono via ferramentas do Windows.
type osProcessInspector struct{}

func (osProcessInspector) PortOpen(host string, port int) bool { return portOpen(host, port) }
func (osProcessInspector) PIDOnPort(port int) int              { return pidOnPort(port) }
func (osProcessInspector) IsMatchingProcess(pid int, substr string) bool {
	return isProcessMatching(pid, substr)
}

// dialHost normaliza um host de bind para um endereço discável localmente:
// "" e "0.0.0.0" (bind em todas as interfaces) viram loopback.
func dialHost(host string) string {
	if host == "" || host == "0.0.0.0" {
		return "127.0.0.1"
	}
	return host
}

// portOpen verifica se algo escuta em host:port (timeout 300ms).
func portOpen(host string, port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", dialHost(host), port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// pidOnPort retorna o PID do processo LISTENING na porta alvo, ou 0.
// netstat lista a porta em qualquer endereço de bind, não só loopback.
func pidOnPort(port int) int {
	out, err := newCmd("netstat", "-ano").Output()
	if err != nil {
		return 0
	}
	want := fmt.Sprintf(":%d ", port)
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "LISTENING") || !strings.Contains(line, want) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 5 {
			if pid, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
				return pid
			}
		}
	}
	return 0
}

// processCommandLine devolve a linha de comando completa do PID via
// Get-CimInstance, ou "" se não encontrar.
func processCommandLine(pid int) string {
	out, err := newCmd("powershell", "-NoProfile", "-Command",
		fmt.Sprintf("(Get-CimInstance Win32_Process -Filter 'ProcessId=%d').CommandLine", pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// isProcessMatching verifica se a CommandLine do PID contém a substring
// esperada. Usado para validar órfão do próprio app antes de matar — nunca
// mata processo externo arbitrário. Comparar por CommandLine em vez de nome
// de exe é necessário porque `uv run` spawna python.exe como filho: o dono
// real da porta nunca é "uv.exe" (confirmado ao vivo em 2026-09-05).
func isProcessMatching(pid int, substr string) bool {
	if substr == "" {
		return false
	}
	return strings.Contains(processCommandLine(pid), substr)
}

// waitHTTPReady sonda uma URL até responder 2xx ou o timeout expirar.
func waitHTTPReady(url string, timeout time.Duration) bool {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return true
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}
