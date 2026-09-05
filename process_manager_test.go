package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStartStop(t *testing.T) {
	orig := newCmd
	defer func() { newCmd = orig }()
	newCmd = func(name string, args ...string) *exec.Cmd {
		if name == "stub" {
			return exec.Command("ping", "127.0.0.1", "-n", "30")
		}
		return orig(name, args...)
	}

	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.readyCheck = func() bool { return true }

	if pm.IsRunning() {
		t.Fatal("não deveria estar rodando no início")
	}
	if err := pm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !pm.IsRunning() {
		t.Fatal("deveria estar rodando após Start")
	}
	if err := pm.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if pm.IsRunning() {
		t.Fatal("não deveria estar rodando após Stop")
	}
}

func TestProcessDiesAlone(t *testing.T) {
	orig := newCmd
	defer func() { newCmd = orig }()
	newCmd = func(name string, args ...string) *exec.Cmd {
		if name == "stub" {
			return exec.Command("cmd", "/c", "exit 0")
		}
		return orig(name, args...)
	}

	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.readyCheck = func() bool { return true }
	if err := pm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for pm.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if pm.IsRunning() {
		t.Fatal("IsRunning deveria ser false após o processo morrer sozinho")
	}
	if err := pm.Start(); err != nil {
		t.Fatalf("Start após morte: %v", err)
	}
}

// TestStartAcceptsIfStillAliveDespiteReadyCheckFalse: readyCheck nunca
// confirma, mas o processo segue vivo — Start não mata, aceita como
// rodando (replica start.ps1, que só falha em HasExited, nunca por demora).
func TestStartAcceptsIfStillAliveDespiteReadyCheckFalse(t *testing.T) {
	orig := newCmd
	defer func() { newCmd = orig }()
	newCmd = func(name string, args ...string) *exec.Cmd {
		if name == "stub" {
			return exec.Command("ping", "127.0.0.1", "-n", "30")
		}
		return orig(name, args...)
	}

	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.readyCheck = func() bool { return false }

	if err := pm.Start(); err != nil {
		t.Fatalf("Start não deveria falhar quando o processo segue vivo: %v", err)
	}
	if !pm.IsRunning() {
		t.Fatal("deveria assumir Running mesmo com readyCheck falso, pois o processo segue vivo")
	}
	_ = pm.Stop()
}

// TestStartFailsIfProcessDiesBeforeReady: o processo morre sozinho antes do
// readyCheck confirmar — falha real, propagada.
func TestStartFailsIfProcessDiesBeforeReady(t *testing.T) {
	orig := newCmd
	defer func() { newCmd = orig }()
	newCmd = func(name string, args ...string) *exec.Cmd {
		if name == "stub" {
			return exec.Command("cmd", "/c", "exit 1")
		}
		return orig(name, args...)
	}

	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.readyCheck = func() bool {
		time.Sleep(300 * time.Millisecond) // dá tempo do watchProcess registrar a morte
		return false
	}
	if err := pm.Start(); err == nil {
		t.Fatal("Start deveria falhar quando o processo morre antes de ficar pronto")
	}
	if pm.IsRunning() {
		t.Fatal("não deveria estar rodando após falha")
	}
}

func TestRefreshRecognizesAlreadyRunning(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.port = port
	pm.host = "127.0.0.1"

	if pm.IsRunning() {
		t.Fatal("não deveria estar rodando antes do Refresh")
	}
	pm.Refresh()
	if !pm.IsRunning() {
		t.Fatal("Refresh deveria reconhecer a porta já aberta como Running")
	}
}

// TestRefreshTurnsOffWhenPortCloses: um processo adotado por Refresh (sem
// `cmd`, logo sem watchProcess rodando) que depois morre por fora precisa
// ser reconhecido como parado no próximo Refresh — senão o estado ficaria
// preso em Running para sempre.
func TestRefreshTurnsOffWhenPortCloses(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.port = port
	pm.host = "127.0.0.1"

	pm.Refresh()
	if !pm.IsRunning() {
		t.Fatal("deveria reconhecer o processo já rodando")
	}

	ln.Close()
	time.Sleep(50 * time.Millisecond)
	pm.Refresh()
	if pm.IsRunning() {
		t.Fatal("deveria reconhecer que o processo morreu e voltar a Stopped")
	}
}

type mockInspector struct {
	open bool
	pid  int
	isMe bool
}

func (m *mockInspector) PortOpen(host string, port int) bool           { return m.open }
func (m *mockInspector) PIDOnPort(port int) int                        { return m.pid }
func (m *mockInspector) IsMatchingProcess(pid int, substr string) bool { return m.isMe }

type mockRunner struct{ killed []int }

func (m *mockRunner) Start(name string, args []string, dir string, env []string, logFile *os.File) (*exec.Cmd, error) {
	return nil, fmt.Errorf("mock: Start não deveria ser chamado neste teste")
}
func (m *mockRunner) KillTree(pid int) error {
	m.killed = append(m.killed, pid)
	return nil
}

func TestStopRefusesExternal(t *testing.T) {
	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.inspector = &mockInspector{open: true, pid: 12345, isMe: false}
	runner := &mockRunner{}
	pm.runner = runner
	pm.port = 9999
	pm.processMatch = "stub-marker"
	pm.state = StateRunning

	if err := pm.Stop(); err == nil {
		t.Fatal("Stop deveria recusar matar processo externo")
	}
	if len(runner.killed) != 0 {
		t.Fatalf("Stop não deveria chamar taskkill em processo externo: %v", runner.killed)
	}
}

func TestStopKillsOrphan(t *testing.T) {
	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.inspector = &mockInspector{open: true, pid: 7777, isMe: true}
	runner := &mockRunner{}
	pm.runner = runner
	pm.port = 9999
	pm.processMatch = "stub-marker"
	pm.state = StateRunning

	if err := pm.Stop(); err != nil {
		t.Fatalf("Stop deveria matar órfão do próprio app: %v", err)
	}
	if len(runner.killed) != 1 || runner.killed[0] != 7777 {
		t.Fatalf("Stop deveria chamar taskkill no órfão 7777, got %v", runner.killed)
	}
	if pm.IsRunning() {
		t.Fatal("estado deveria voltar a Stopped após matar o órfão")
	}
}

// noKillRunner sobe o processo de verdade (Start real) mas simula um
// taskkill que falha silenciosamente sem matar nada — reproduz o cenário do
// TODO-017: watchProcess nunca fecha waitCh porque o processo nunca sai.
type noKillRunner struct{ osCommandRunner }

func (noKillRunner) KillTree(pid int) error { return nil }

// TestStopTimesOutWhenProcessNeverExits: achado na revisão do oracle
// (2026-09-05) — antes deste fix, Stop() fazia `<-ch` incondicional; se o
// kill falhasse com o processo vivo, a UI travava para sempre (busy nunca
// voltava a false). Este teste prova que Stop() sempre retorna em tempo
// finito, com erro, mesmo quando o processo gerenciado nunca termina.
func TestStopTimesOutWhenProcessNeverExits(t *testing.T) {
	origTimeout := stopWaitTimeout
	stopWaitTimeout = 100 * time.Millisecond
	defer func() { stopWaitTimeout = origTimeout }()

	orig := newCmd
	defer func() { newCmd = orig }()
	newCmd = func(name string, args ...string) *exec.Cmd {
		if name == "stub" {
			return exec.Command("ping", "127.0.0.1", "-n", "30")
		}
		return orig(name, args...)
	}

	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.readyCheck = func() bool { return true }
	pm.runner = noKillRunner{}

	if err := pm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	pid := pm.cmd.Process.Pid
	defer func() {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	}()

	done := make(chan error, 1)
	go func() { done <- pm.Stop() }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Stop deveria retornar erro de timeout quando o processo nunca sai")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stop travou além do timeout configurado — busy nunca voltaria a false na UI")
	}
}

func TestStartRefusesIfPortBusyByExternal(t *testing.T) {
	pm := NewProcessManager("stub", "stub", nil, "", nil, filepath.Join(t.TempDir(), "stub.log"))
	pm.inspector = &mockInspector{open: true, pid: 555, isMe: false}
	pm.port = 9999

	if err := pm.Start(); err == nil {
		t.Fatal("Start deveria recusar subir com a porta ocupada")
	}
	if pm.IsRunning() {
		t.Fatal("Start não deveria marcar como rodando")
	}
}
