package main

import (
	"testing"
	"time"

	"github.com/tailscale/win"
)

func TestSessionModelRowCountAndValue(t *testing.T) {
	store := NewSessionStore()
	store.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working", Title: "Fazendo algo", LastActiveAt: time.Now().UnixMilli()},
	}})

	m := newSessionTableModel(store)
	m.refresh()

	if m.RowCount() != 1 {
		t.Fatalf("RowCount() = %d, want 1", m.RowCount())
	}
	if v := m.Value(0, 0); v != "w1:p1" {
		t.Fatalf("Value(0,0) = %v, want w1:p1", v)
	}
	if v := m.Value(0, 1); v != "working" {
		t.Fatalf("Value(0,1) = %v, want working", v)
	}
}

func TestSessionModelValueOutOfRangeIsSafe(t *testing.T) {
	m := newSessionTableModel(NewSessionStore())
	m.refresh() // 0 linhas

	if v := m.Value(0, 0); v != "" {
		t.Fatalf("Value fora de faixa deveria devolver \"\", got %v", v)
	}
}

func TestSessionModelIDMatchesPaneID(t *testing.T) {
	store := NewSessionStore()
	store.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working"},
	}})
	m := newSessionTableModel(store)
	m.refresh()

	if id := m.ID(0); id != "w1:p1" {
		t.Fatalf("ID(0) = %v, want w1:p1 (necessario para o TableView preservar selecao apos reset)", id)
	}
	if id := m.ID(5); id != nil {
		t.Fatalf("ID fora de faixa deveria devolver nil, got %v", id)
	}
}

// TestSetTopmostNeverActivates cobre ERR-20260905-003: SetWindowPos sem
// SWP_NOACTIVATE ativa a janela (rouba foreground) ao aplicar topmost,
// quebrando a precondicao documentada do TrackPopupMenu (a janela do
// systray precisa ser a foreground window) e travando o menu de contexto
// do tray. Confirmado por teste manual controlado em 2026-09-08: com a
// flag ausente, o menu trava ao mostrar a janela sessoes; com ela, nao.
func TestSetTopmostNeverActivates(t *testing.T) {
	var gotFlags uint32
	orig := setWindowPosFn
	defer func() { setWindowPosFn = orig }()
	setWindowPosFn = func(hWnd, hWndInsertAfter win.HWND, x, y, width, height int32, flags uint32) bool {
		gotFlags = flags
		return true
	}

	setTopmostHWND(0, true)

	if gotFlags&win.SWP_NOACTIVATE == 0 {
		t.Fatal("setTopmost deve sempre incluir SWP_NOACTIVATE (ver ERR-20260905-003)")
	}
}

func TestBlinkColorForRow(t *testing.T) {
	blocked := Session{Status: "blocked", Acked: false}
	acked := Session{Status: "blocked", Acked: true}
	idle := Session{Status: "working", Acked: false}

	if c, blink := blinkColorForRow(blocked, true); !blink || c == 0 {
		t.Fatalf("sessao blocked nao-acked na fase visivel deveria piscar: blink=%v cor=%v", blink, c)
	}
	if _, blink := blinkColorForRow(blocked, false); blink {
		t.Fatal("sessao blocked nao-acked na fase invisivel do ticker nao deveria pintar")
	}
	if _, blink := blinkColorForRow(acked, true); blink {
		t.Fatal("sessao reconhecida (Acked) nao deveria piscar")
	}
	if _, blink := blinkColorForRow(idle, true); blink {
		t.Fatal("sessao nao-bloqueada nao deveria piscar")
	}
}
