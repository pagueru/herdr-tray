package main

import (
	"testing"

	"github.com/tailscale/win"
)

func TestOwnWindowSoAceitaHandleDoProprioProcesso(t *testing.T) {
	tests := []struct {
		name     string
		hwnd     win.HWND
		hwndPID  uint32
		wantPID  int
		expected win.HWND
	}{
		{
			name:     "handle do processo esperado",
			hwnd:     win.HWND(42),
			hwndPID:  1234,
			wantPID:  1234,
			expected: win.HWND(42),
		},
		{
			// FindWindow acha por título, e título não é identidade: outra
			// janela homônima (outro app, ou uma instância zumbi) devolveria
			// um handle que não é nosso, e aplicar topmost nela seria mexer na
			// janela de terceiro.
			name:     "handle de outro processo e rejeitado",
			hwnd:     win.HWND(42),
			hwndPID:  9999,
			wantPID:  1234,
			expected: 0,
		},
		{
			name:     "handle nulo passa direto",
			hwnd:     0,
			hwndPID:  1234,
			wantPID:  1234,
			expected: 0,
		},
		{
			name:     "sem pid esperado nao ha o que validar",
			hwnd:     win.HWND(42),
			hwndPID:  1234,
			wantPID:  0,
			expected: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ownWindow(tt.hwnd, tt.hwndPID, tt.wantPID)
			if got != tt.expected {
				t.Errorf("ownWindow(%v, %d, %d) = %v, want %v",
					tt.hwnd, tt.hwndPID, tt.wantPID, got, tt.expected)
			}
		})
	}
}

func TestSetTopmostSemJanelaNaoQuebra(t *testing.T) {
	// O checkbox do tray pode ser alternado sem janela aberta nenhuma: nesse
	// caso não há o que aplicar, e a chamada tem de ser inócua (o valor vale
	// para a próxima abertura, via sessionsArgs).
	orig := setWindowPosFn
	defer func() { setWindowPosFn = orig }()
	called := false
	setWindowPosFn = func(hWnd, hWndInsertAfter win.HWND, x, y, width, height int32, flags uint32) bool {
		called = true
		return true
	}

	s := &sessionsSpawner{exePath: "herdr-tray.exe"}
	s.SetTopmost(false) // sem processo: alive() é falso

	if called {
		t.Error("sem janela aberta, SetTopmost não deveria chamar SetWindowPos")
	}
}
