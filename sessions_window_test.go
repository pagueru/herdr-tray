package main

import (
	"testing"
	"time"

	"github.com/tailscale/win"
)

func TestSessionModelRowCountAndValue(t *testing.T) {
	store := NewSessionStore()
	store.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{
			PaneID: "w1:p1", Agent: "claude", Status: "working", Title: "Fazendo algo",
			LastActiveAt: time.Date(2026, 9, 8, 14, 31, 0, 0, time.Local).UnixMilli(),
		},
	}})

	m := newSessionTableModel(store)
	m.refresh()

	if m.RowCount() != 1 {
		t.Fatalf("RowCount() = %d, want 1", m.RowCount())
	}
	if v := m.Value(0, 0); v != "w1:p1" {
		t.Fatalf("Value(0,0) = %v, want w1:p1 (coluna Pane)", v)
	}
	if v := m.Value(0, 1); v != "claude" {
		t.Fatalf("Value(0,1) = %v, want claude (coluna Agent)", v)
	}
	if v := m.Value(0, 2); v != "working · 14:31" {
		t.Fatalf(`Value(0,2) = %v, want "working · 14:31" (coluna Status com horario)`, v)
	}
	if v := m.Value(0, 3); v != "Fazendo algo" {
		t.Fatalf("Value(0,3) = %v, want Fazendo algo (coluna Titulo)", v)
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

// TestRefreshPublishesRowChangedWhenPaneSetIsUnchanged cobre a segunda
// metade de ERR-20260905-003: um refresh que so atualiza CONTEUDO de panes
// ja existentes (status, tempo) nao pode disparar RowsReset -- isso
// dispara SetCurrentIndex/LVIS_FOCUSED no walk e pode roubar o foreground
// da MainWindow, travando o TrackPopupMenu do systray (confirmado por
// teste manual controlado). Deve publicar RowChanged por linha em vez
// disso.
func TestRefreshPublishesRowChangedWhenPaneSetIsUnchanged(t *testing.T) {
	store := NewSessionStore()
	store.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working"},
		{PaneID: "w1:p2", Status: "idle"},
	}})
	m := newSessionTableModel(store)
	m.refresh() // primeiro refresh: conjunto novo, RowsReset esperado (nao contado abaixo)

	var resetCount int
	var changedRows []int
	m.RowsReset().Attach(func() { resetCount++ })
	m.RowChanged().Attach(func(row int) { changedRows = append(changedRows, row) })

	// Mesmo conjunto de PaneID, so o status de um pane mudou.
	store.ApplyMessage(RelayMessage{Type: "agent_update", Agent: &PanePayload{
		PaneID: "w1:p1", Status: "blocked",
	}})
	m.refresh()

	if resetCount != 0 {
		t.Fatalf("resetCount = %d, want 0 (conjunto de panes nao mudou)", resetCount)
	}
	if len(changedRows) != 2 {
		t.Fatalf("changedRows = %v, want 2 linhas notificadas", changedRows)
	}
}

// TestRefreshPublishesRowsResetWhenPaneSetChanges cobre o caso em que um
// pane aparece/some -- ai sim precisa de RowsReset, unico jeito do walk
// saber que o numero de linhas mudou.
func TestRefreshPublishesRowsResetWhenPaneSetChanges(t *testing.T) {
	store := NewSessionStore()
	store.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working"},
	}})
	m := newSessionTableModel(store)
	m.refresh()

	var resetCount int
	m.RowsReset().Attach(func() { resetCount++ })

	store.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working"},
		{PaneID: "w1:p2", Status: "idle"},
	}})
	m.refresh()

	if resetCount != 1 {
		t.Fatalf("resetCount = %d, want 1 (pane novo apareceu)", resetCount)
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

func TestHeightForRowCountClampsToMinAndMax(t *testing.T) {
	cases := []struct {
		rows int
		want int
	}{
		{0, sessionsMinHeightPx},
		{1, sessionsMinHeightPx}, // 24 + 1*22 = 46, abaixo do minimo
		{20, 24 + 20*22},         // dentro da faixa, sem clamp
		{100, sessionsMaxHeightPx},
	}
	for _, c := range cases {
		if got := heightForRowCount(c.rows); got != c.want {
			t.Fatalf("heightForRowCount(%d) = %d, want %d", c.rows, got, c.want)
		}
	}
}
