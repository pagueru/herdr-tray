package main

import (
	"os/exec"
	"reflect"
	"testing"
	"time"

	"github.com/tailscale/win"
)

func TestSessionsArgs(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		topmost bool
		want    []string
	}{
		{
			name: "sem topmost",
			url:  "http://192.168.1.185:8375/?token=abc",
			want: []string{"--sessions", "--url", "http://192.168.1.185:8375/?token=abc"},
		},
		{
			name:    "com topmost",
			url:     "http://127.0.0.1:8375/",
			topmost: true,
			want:    []string{"--sessions", "--url", "http://127.0.0.1:8375/", "--topmost"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sessionsArgs(tt.url, tt.topmost); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("sessionsArgs() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSetTopmostHWNDNuncaAtiva(t *testing.T) {
	// SWP_NOACTIVATE é obrigatório: sem ela SetWindowPos rouba foreground ao
	// aplicar topmost. Foi uma das duas causas do ERR-20260905-003 e a
	// regressão continua possível, agora sobre o HWND do WebView2.
	orig := setWindowPosFn
	defer func() { setWindowPosFn = orig }()

	var gotFlags uint32
	var gotPos win.HWND
	setWindowPosFn = func(hWnd, hWndInsertAfter win.HWND, x, y, width, height int32, flags uint32) bool {
		gotPos, gotFlags = hWndInsertAfter, flags
		return true
	}

	setTopmostHWND(win.HWND(1), true)
	if gotPos != win.HWND_TOPMOST {
		t.Errorf("posição = %v, want HWND_TOPMOST", gotPos)
	}
	if gotFlags&win.SWP_NOACTIVATE == 0 {
		t.Error("SWP_NOACTIVATE ausente: a janela roubaria foreground")
	}

	setTopmostHWND(win.HWND(1), false)
	if gotPos != win.HWND_NOTOPMOST {
		t.Errorf("posição = %v, want HWND_NOTOPMOST", gotPos)
	}
}

func TestShowNaoDuplicaJanelaComProcessoVivo(t *testing.T) {
	origNew := newSessionsCmd
	defer func() { newSessionsCmd = origNew }()

	calls := 0
	// `ping` mantém o processo vivo ~5s sem abrir janela e sem depender de
	// stdin -- `timeout /t` falha em teste porque exige console de verdade
	// ("input redirection is not supported").
	newSessionsCmd = func(name string, args ...string) *exec.Cmd {
		calls++
		return exec.Command("ping", "-n", "6", "127.0.0.1")
	}

	s := &sessionsSpawner{exePath: "herdr-tray.exe"}
	if err := s.Show("http://127.0.0.1:8375/", false); err != nil {
		t.Fatalf("primeiro Show: %v", err)
	}
	if calls != 1 {
		t.Fatalf("primeiro Show deveria spawnar, calls = %d", calls)
	}
	if err := s.Show("http://127.0.0.1:8375/", false); err != nil {
		t.Fatalf("segundo Show: %v", err)
	}
	if calls != 1 {
		t.Errorf("com o processo vivo, Show não deveria spawnar de novo, calls = %d", calls)
	}
	s.stop()
}

func TestShowReabreDepoisDoProcessoMorrer(t *testing.T) {
	origNew := newSessionsCmd
	defer func() { newSessionsCmd = origNew }()

	calls := 0
	newSessionsCmd = func(name string, args ...string) *exec.Cmd {
		calls++
		// Sai imediatamente.
		return exec.Command("cmd", "/c", "exit")
	}

	s := &sessionsSpawner{exePath: "herdr-tray.exe"}
	if err := s.Show("http://127.0.0.1:8375/", false); err != nil {
		t.Fatalf("primeiro Show: %v", err)
	}
	// A goroutine de Wait fecha `done` quando o processo sai. Esperar o canal
	// em vez de dormir mantém o teste determinístico.
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		t.Fatal("processo não saiu em 10s")
	}
	if err := s.Show("http://127.0.0.1:8375/", false); err != nil {
		t.Fatalf("segundo Show: %v", err)
	}
	if calls != 2 {
		t.Errorf("após o processo morrer, Show deveria spawnar de novo, calls = %d", calls)
	}
	s.stop()
}
