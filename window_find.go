package main

import (
	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

// O "Sempre visível" do tray precisa agir na janela JÁ ABERTA, e a janela vive
// em outro processo (o modo --sessions). SetWindowPos atravessa processos --
// medido ao vivo em 2026-09-09: aplicar HWND_NOTOPMOST no HWND da janela a
// partir de outro processo desliga o topmost --, então o tray não precisa de
// IPC nenhum para isso: acha o HWND e aplica.
//
// A busca é por PID, não por título nem classe. Título com acento e em dash
// levou FindWindow a um comportamento que não se explica (medido: com classe
// "webview" E título juntos acha; com cada um sozinho devolve 0), e classe
// "webview" é genérica de qualquer app feito com go-webview2. O PID do
// processo filho é a única identidade que o tray tem de verdade.

// sessionsWindowTitle é o título da janela do modo --sessions. Só rótulo
// (Alt+Tab, barra de tarefas) -- a janela é encontrada por PID.
const sessionsWindowTitle = "herdr — sessões"

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows  = user32.NewProc("EnumWindows")
	enumWindowsProcs = windows.NewCallback(enumWindowsCallback)
)

// enumState carrega o alvo e o resultado de uma varredura. Uma varredura por
// vez, na thread do loop de eventos do tray -- nenhum outro caminho chama
// isto.
type enumState struct {
	wantPID uint32
	found   win.HWND
}

var currentEnum *enumState

func enumWindowsCallback(hwnd win.HWND, _ uintptr) uintptr {
	if currentEnum == nil {
		return 0 // para a enumeração: sem estado, não há o que procurar
	}
	if !win.IsWindowVisible(hwnd) {
		return 1 // continua
	}
	var pid uint32
	win.GetWindowThreadProcessId(hwnd, &pid)
	if pid != currentEnum.wantPID {
		return 1
	}
	currentEnum.found = hwnd
	return 0 // achou: para
}

// findWindowByPID devolve a primeira janela visível de topo do processo dado.
func findWindowByPID(pid int) win.HWND {
	if pid <= 0 {
		return 0
	}
	st := &enumState{wantPID: uint32(pid)}
	currentEnum = st
	defer func() { currentEnum = nil }()
	// Retorno ignorado: EnumWindows devolve falso quando o callback pede para
	// parar, que é exatamente o caminho de sucesso aqui.
	_, _, _ = procEnumWindows.Call(enumWindowsProcs, 0)
	return st.found
}

// ownWindow valida que o HWND achado pertence mesmo ao processo esperado.
// Segunda camada sobre a varredura, e o ponto testável sem GUI.
func ownWindow(hwnd win.HWND, hwndPID uint32, wantPID int) win.HWND {
	if hwnd == 0 || wantPID <= 0 {
		return 0
	}
	if int(hwndPID) != wantPID {
		return 0
	}
	return hwnd
}

// windowHWND devolve o HWND da janela de sessões deste spawner, ou 0 se não
// houver janela aberta.
func (s *sessionsSpawner) windowHWND() win.HWND {
	if !s.alive() || s.cmd == nil || s.cmd.Process == nil {
		return 0
	}
	pid := s.cmd.Process.Pid
	hwnd := findWindowByPID(pid)
	if hwnd == 0 {
		return 0
	}
	var got uint32
	win.GetWindowThreadProcessId(hwnd, &got)
	return ownWindow(hwnd, got, pid)
}

// SetTopmost liga/desliga o always-on-top da janela aberta. Sem janela, é
// inócuo de propósito: o valor do checkbox continua valendo para a próxima
// abertura, via sessionsArgs.
func (s *sessionsSpawner) SetTopmost(topmost bool) {
	hwnd := s.windowHWND()
	if hwnd == 0 {
		return
	}
	setTopmostHWND(hwnd, topmost)
}
