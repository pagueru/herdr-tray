package main

import (
	"fmt"
	"log"
	"os/exec"

	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

// Dimensões iniciais da janela. Sem auto-resize por número de sessões (o
// layout web rola sozinho), o que remove o SetHeightPixels que existia na
// janela nativa.
const (
	sessionsWindowWidth  = 1000
	sessionsWindowHeight = 620
)

// sessionsArgs monta a linha de comando do processo da janela. O tray chama
// o PRÓPRIO executável com estes argumentos: é o mesmo binário em outro
// modo, não um segundo exe pra deployar.
func sessionsArgs(url string, topmost bool) []string {
	args := []string{"--sessions", "--url", url}
	if topmost {
		args = append(args, "--topmost")
	}
	return args
}

// setWindowPosFn é indireção para teste: SetWindowPos real exige HWND de
// janela viva, não testável sem GUI.
var setWindowPosFn = win.SetWindowPos

// setTopmostHWND liga/desliga o always-on-top. SWP_NOACTIVATE é obrigatório:
// sem ela, SetWindowPos ativa a janela e rouba foreground a cada aplicação
// (uma das duas causas do ERR-20260905-003).
func setTopmostHWND(hwnd win.HWND, topmost bool) {
	pos := win.HWND_NOTOPMOST
	if topmost {
		pos = win.HWND_TOPMOST
	}
	setWindowPosFn(hwnd, pos, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE)
}

// acquireSessionsInstance impede duas janelas de sessões abertas ao mesmo
// tempo. Mutex PRÓPRIO, distinto do `Local\herdr-tray` do tray: o processo
// da janela é filho do tray e pegaria o mutex do pai, achando que é uma
// segunda instância do tray e saindo na hora.
var sessionsInstanceHandle windows.Handle

func acquireSessionsInstance() bool {
	name, err := windows.UTF16PtrFromString(`Local\herdr-tray-sessions`)
	if err != nil {
		log.Printf("single instance da janela: %v", err)
		return true
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(h)
		return false
	}
	if err != nil {
		log.Printf("single instance da janela: %v", err)
		return true
	}
	sessionsInstanceHandle = h
	return true
}

// sessionsSpawner é o dono do ciclo de vida do processo da janela, do lado
// do tray.
type sessionsSpawner struct {
	exePath string
	cmd     *exec.Cmd
	// done é fechado pela goroutine de Wait quando o processo sai. É assim
	// que o tray sabe que a janela foi fechada: no Windows,
	// os.Process.Signal(0) NÃO funciona como teste de vida (só os.Kill é
	// suportado), e ler cmd.ProcessState sem Wait é corrida.
	done chan struct{}
}

// Show abre a janela de sessões. Se o processo anterior ainda está vivo, não
// faz nada: a janela já está na tela (e topmost, quando ligada). Limitação
// conhecida e aceita -- não traz a janela para frente, porque fazer isso
// exigiria SetForegroundWindow de outro processo, sujeito às regras de
// foreground do Windows, para um ganho pequeno.
func (s *sessionsSpawner) Show(url string, topmost bool) error {
	if s.alive() {
		return nil
	}
	cmd := newGUICmd(s.exePath, sessionsArgs(url, topmost)...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("abrir janela de sessoes: %w", err)
	}
	done := make(chan struct{})
	s.cmd, s.done = cmd, done
	// Wait é obrigatório mesmo sem interesse no código de saída: sem ele o
	// processo fica zumbi e nunca se sabe que a janela fechou.
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	return nil
}

func (s *sessionsSpawner) alive() bool {
	if s.cmd == nil || s.done == nil {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// stop derruba a janela junto com o tray, em onExit. Sem isso, "Sair" no
// menu deixaria a janela de sessões órfã na tela.
func (s *sessionsSpawner) stop() {
	if !s.alive() {
		return
	}
	if err := s.cmd.Process.Kill(); err != nil {
		log.Printf("encerrar janela de sessoes: %v", err)
	}
}
