package main

import (
	"os"
	"testing"
	"time"

	"github.com/tailscale/win"
)

// Teste de integração real: spawna a janela de sessões como o tray faz, acha o
// HWND dela por PID e alterna o topmost de fora, conferindo o WS_EX_TOPMOST
// depois de cada mudança.
//
// Fora da suíte por default: exige janela de verdade, o relay no ar e o exe já
// compilado. Rodar com:
//
//	HERDR_TRAY_LIVE=1 HERDR_TRAY_LIVE_URL="http://<host>:<porta>/?token=<token>" \
//	  go test -run TestLiveTopmost -v
//
// É o único caminho para verificar o "Sempre visível" sem clicar no menu do
// tray, e foi escrito porque o bug que ele cobre (o checkbox não desligava o
// topmost da janela já aberta) passou pela verificação manual.
func TestLiveTopmostAlternaNaJanelaAberta(t *testing.T) {
	if os.Getenv("HERDR_TRAY_LIVE") == "" {
		t.Skip("teste ao vivo: defina HERDR_TRAY_LIVE=1 e HERDR_TRAY_LIVE_URL")
	}
	url := os.Getenv("HERDR_TRAY_LIVE_URL")
	if url == "" {
		t.Fatal("HERDR_TRAY_LIVE_URL é obrigatório (URL do relay com token)")
	}
	exe := os.Getenv("HERDR_TRAY_LIVE_EXE")
	if exe == "" {
		exe = "herdr-tray-live.exe"
	}

	s := &sessionsSpawner{exePath: exe}
	// Abre COM topmost, que é o default do checkbox no menu.
	if err := s.Show(url, true); err != nil {
		t.Fatalf("Show: %v", err)
	}
	t.Cleanup(func() {
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
	})

	t.Logf("processo da janela: pid=%d", s.cmd.Process.Pid)
	hwnd := waitForWindow(t, s, 20*time.Second)

	// O HWND existe uns 200ms antes de o processo filho terminar de se montar,
	// então "achei a janela" NÃO é "a janela está pronta". A condição de
	// prontidão aqui é o topmost que foi pedido na linha de comando ter sido
	// aplicado; se nunca aparecer, o defeito é na abertura.
	if !waitForTopmost(hwnd, true, 15*time.Second) {
		t.Fatal("aberta com --topmost, a janela nunca ficou topmost")
	}

	// O que o bug quebrava: desmarcar o checkbox com a janela já aberta.
	s.SetTopmost(false)
	if waitForTopmost(hwnd, false, 3*time.Second) {
		t.Log("SetTopmost(false) desligou o topmost da janela aberta")
	} else {
		t.Error("SetTopmost(false) NÃO desligou o topmost da janela aberta")
	}

	s.SetTopmost(true)
	if waitForTopmost(hwnd, true, 3*time.Second) {
		t.Log("SetTopmost(true) religou o topmost")
	} else {
		t.Error("SetTopmost(true) NÃO religou o topmost")
	}
}

// waitForTopmost espera o WS_EX_TOPMOST chegar ao estado desejado.
func waitForTopmost(hwnd win.HWND, want bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if isTopmost(hwnd) == want {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

func waitForWindow(t *testing.T, s *sessionsSpawner, timeout time.Duration) win.HWND {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if hwnd := s.windowHWND(); hwnd != 0 {
			return hwnd
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("janela não apareceu em %s (windowHWND devolveu 0)", timeout)
	return 0
}

func isTopmost(hwnd win.HWND) bool {
	const wsExTopmost = 0x00000008
	ex := uint32(win.GetWindowLongPtr(hwnd, win.GWL_EXSTYLE))
	return ex&wsExTopmost != 0
}
