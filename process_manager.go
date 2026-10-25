package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// stopWaitTimeout limita quanto Stop() espera o watchProcess confirmar a
// saída depois do kill. Sobrescrevível em teste.
var stopWaitTimeout = 10 * time.Second

// ServerState reflete o ciclo de vida observado de um processo gerenciado.
type ServerState int

const (
	StateStopped ServerState = iota
	StateStarting
	StateRunning
	StateStopping
	StateFailed
)

func (s ServerState) String() string {
	switch s {
	case StateStarting:
		return "iniciando"
	case StateRunning:
		return "rodando"
	case StateStopping:
		return "parando"
	case StateFailed:
		return "falhou"
	default:
		return "parado"
	}
}

// CommandRunner abstrai a execução de comandos do processo (borda testável).
type CommandRunner interface {
	Start(name string, args []string, dir string, env []string, logFile *os.File) (*exec.Cmd, error)
	KillTree(pid int) error
}

// ProcessInspector abstrai a inspeção de porta/processo (borda testável).
type ProcessInspector interface {
	PortOpen(host string, port int) bool
	PIDOnPort(port int) int
	IsMatchingProcess(pid int, substr string) bool
}

// ProcessManager controla o ciclo de vida de UM processo externo (relay OU
// túnel — a mesma máquina de estados serve para os dois, parametrizada por
// comando/args/dir/env). Estado sob mutex; uma única goroutine é dona do
// Wait do processo.
type ProcessManager struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	logFile *os.File
	state   ServerState
	lastErr error
	waitCh  chan struct{}

	label   string // "relay" | "tunnel", só para mensagens de erro
	command string
	args    []string
	dir     string
	env     []string
	logPath string

	// host/port > 0 habilitam a checagem de porta ocupada no Start e a
	// busca de órfão pela porta no Stop (o túnel não define porta fixa).
	host string
	port int
	// processMatch é a substring esperada na CommandLine do PID (validação
	// de órfão do próprio app antes de matar — nunca mata processo externo).
	processMatch string

	runner     CommandRunner
	inspector  ProcessInspector
	readyCheck func() bool
}

// NewProcessManager cria um gerenciador com estado inicial parado.
func NewProcessManager(label, command string, args []string, dir string, env []string, logPath string) *ProcessManager {
	return &ProcessManager{
		state:      StateStopped,
		label:      label,
		command:    command,
		args:       args,
		dir:        dir,
		env:        env,
		logPath:    logPath,
		host:       "127.0.0.1",
		runner:     osCommandRunner{},
		inspector:  osProcessInspector{},
		readyCheck: func() bool { return true },
	}
}

// Status retorna o estado atual do processo.
func (s *ProcessManager) Status() ServerState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// IsRunning informa se o processo está no estado de execução.
func (s *ProcessManager) IsRunning() bool {
	return s.Status() == StateRunning
}

// Refresh sincroniza o estado com a realidade da porta — reconhece um
// processo já rodando de uma sessão anterior (boot, migração de autostart)
// E o inverso: se um processo adotado assim morrer por fora, sem `cmd`
// nenhum watchProcess está rodando pra perceber, e sem este ramo o estado
// ficaria preso em Running para sempre. Só age quando `cmd == nil` — nunca
// interfere com Starting/Stopping de um Start() em curso. Chamado
// periodicamente pelo ticker da UI, não só na construção do Stack.
func (s *ProcessManager) Refresh() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil || s.port == 0 {
		return
	}
	open := s.inspector.PortOpen(s.host, s.port)
	switch {
	case open && s.state != StateRunning:
		s.state = StateRunning
	case !open && s.state == StateRunning:
		s.state = StateStopped
	}
}

// Start sobe o processo sem janela de console. Se `port` estiver configurada
// e já ocupada por processo externo, recusa subir sem matar nada. Define
// StateStarting e aguarda `readyCheck`. Se o readyCheck não confirmar mas o
// processo AINDA ESTIVER VIVO, não mata — assume Running com aviso (replica
// start.ps1, que só falha por HasExited, nunca por demora). Só falha de
// verdade quando o processo morreu sozinho antes de ficar pronto.
func (s *ProcessManager) Start() error {
	s.mu.Lock()
	if s.state == StateStarting || s.state == StateRunning || s.state == StateStopping {
		err := fmt.Errorf("%s em estado %s", s.label, s.state)
		s.mu.Unlock()
		return err
	}
	if s.port > 0 && s.inspector.PortOpen(s.host, s.port) {
		pid := s.inspector.PIDOnPort(s.port)
		s.mu.Unlock()
		if pid > 0 {
			return fmt.Errorf("porta %d em uso por processo externo (PID %d)", s.port, pid)
		}
		return fmt.Errorf("porta %d já está em uso", s.port)
	}
	logFile, err := openLogFile(s.logPath)
	if err != nil {
		s.state = StateFailed
		s.lastErr = err
		s.mu.Unlock()
		return fmt.Errorf("abrir log de %s: %w", s.label, err)
	}
	cmd, err := s.runner.Start(s.command, s.args, s.dir, s.env, logFile)
	if err != nil {
		_ = logFile.Close()
		s.state = StateFailed
		s.lastErr = err
		s.mu.Unlock()
		return fmt.Errorf("iniciar %s: %w", s.label, err)
	}
	s.cmd = cmd
	s.logFile = logFile
	s.state = StateStarting
	s.waitCh = make(chan struct{})
	go s.watchProcess(cmd, logFile)
	s.mu.Unlock()

	ready := s.readyCheck()

	s.mu.Lock()
	stillAlive := s.cmd != nil
	if ready && stillAlive {
		if s.state == StateStarting {
			s.state = StateRunning
		}
		s.mu.Unlock()
		return nil
	}
	if !stillAlive {
		err := s.lastErr
		s.mu.Unlock()
		if err == nil {
			err = fmt.Errorf("%s encerrou antes de ficar pronto", s.label)
		}
		return err
	}
	if s.state == StateStarting {
		s.state = StateRunning
	}
	s.mu.Unlock()
	log.Printf("%s: não confirmou prontidão a tempo, mas segue vivo — assumindo rodando", s.label)
	return nil
}

// Stop derruba o processo. Só usa taskkill no PID que este manager
// spawnou; para órfão do próprio app (cmd == nil, `port` configurada),
// valida via `processMatch` antes de matar. Processo externo arbitrário
// nunca é morto.
func (s *ProcessManager) Stop() error {
	s.mu.Lock()
	if s.cmd != nil && s.cmd.Process != nil {
		pid := s.cmd.Process.Pid
		s.state = StateStopping
		ch := s.waitCh
		s.mu.Unlock()
		err := s.runner.KillTree(pid)
		if ch != nil {
			select {
			case <-ch:
			case <-time.After(stopWaitTimeout):
				if err == nil {
					err = fmt.Errorf("%s: tempo esgotado aguardando o processo encerrar", s.label)
				}
			}
		}
		s.mu.Lock()
		s.cmd = nil
		s.logFile = nil
		if s.state != StateFailed {
			s.state = StateStopped
		}
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()
	return s.stopPortOwner()
}

func (s *ProcessManager) stopPortOwner() error {
	if s.port == 0 {
		return nil
	}
	pid := s.inspector.PIDOnPort(s.port)
	if pid == 0 {
		return nil
	}
	if s.processMatch != "" && !s.inspector.IsMatchingProcess(pid, s.processMatch) {
		err := fmt.Errorf("processo externo na porta %d (PID %d): não será encerrado", s.port, pid)
		s.mu.Lock()
		s.lastErr = err
		s.mu.Unlock()
		return err
	}
	if err := s.runner.KillTree(pid); err != nil {
		return err
	}
	s.mu.Lock()
	s.state = StateStopped
	s.mu.Unlock()
	return nil
}

// watchProcess é a goroutine única dona do Wait: ao terminar, fecha o log,
// limpa o cmd e define o estado final (Stopped, a menos que já seja Failed).
func (s *ProcessManager) watchProcess(cmd *exec.Cmd, logFile *os.File) {
	_ = cmd.Wait()
	if logFile != nil {
		_ = logFile.Close()
	}
	s.mu.Lock()
	s.cmd = nil
	s.logFile = nil
	if s.state != StateFailed {
		s.state = StateStopped
	}
	if s.waitCh != nil {
		close(s.waitCh)
		s.waitCh = nil
	}
	s.mu.Unlock()
}

func openLogFile(path string) (*os.File, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	// Falha ao girar (filho adotado ainda segurando o arquivo) segue em append.
	if _, err := rotateIfLarge(path, logRotateLimit); err != nil {
		log.Printf("rotacionar %s: %v", filepath.Base(path), err)
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}
