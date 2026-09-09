package main

import (
	"testing"
	"time"
)

func TestSessionStoreAppliesFullSnapshot(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{
		Type: "agents",
		Agents: []PanePayload{
			{PaneID: "w1:p1", Status: "working", Title: "A", LastActiveAt: 1000},
			{PaneID: "w1:p2", Status: "blocked", Title: "B", LastActiveAt: 2000},
		},
	})

	snap := s.Snapshot()
	if len(snap) != 2 {
		t.Fatalf("len(snap) = %d, want 2", len(snap))
	}
}

func TestSessionStoreMergesIncrementalUpdate(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working", Title: "A", LastActiveAt: 1000},
	}})
	s.ApplyMessage(RelayMessage{Type: "agent_update", Agent: &PanePayload{
		PaneID: "w1:p1", Status: "blocked", Title: "A", LastActiveAt: 9000,
	}})

	snap := s.Snapshot()
	if len(snap) != 1 {
		t.Fatalf("len(snap) = %d, want 1 (update deveria substituir, nao duplicar)", len(snap))
	}
	if snap[0].Status != "blocked" {
		t.Fatalf("Status = %q, want blocked (update nao aplicado)", snap[0].Status)
	}
}

func TestSessionStoreIgnoresUnknownMessageType(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working"},
	}})
	s.ApplyMessage(RelayMessage{Type: "sessions"})

	if len(s.Snapshot()) != 1 {
		t.Fatal("mensagem de tipo desconhecido nao deveria alterar o estado")
	}
}

func TestSessionStorePendingCountsOnlyBlocked(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "blocked"},
		{PaneID: "w1:p2", Status: "working"},
		{PaneID: "w1:p3", Status: "blocked"},
	}})

	if got := s.PendingCount(); got != 2 {
		t.Fatalf("PendingCount() = %d, want 2", got)
	}
}

// TestSessionStoreHasUnackedBlockedIgnoresAcked cobre o flicker reportado
// manualmente: o ticker de blink usava PendingCount (inclui Acked) para
// decidir se chama Invalidate(), entao uma sessao ja reconhecida (parou de
// piscar vermelho) continuava disparando repaint da tabela inteira a cada
// 500ms sem nenhuma mudanca visual. HasUnackedBlocked deve ignorar Acked.
func TestSessionStoreHasUnackedBlockedIgnoresAcked(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "blocked"},
	}})

	if !s.HasUnackedBlocked() {
		t.Fatal("sessao blocked recem-chegada deveria contar como nao reconhecida")
	}

	s.Ack("w1:p1")

	if s.HasUnackedBlocked() {
		t.Fatal("sessao blocked ja Acked nao deveria mais disparar o blink, mas PendingCount() continua > 0")
	}
	if got := s.PendingCount(); got != 1 {
		t.Fatalf("PendingCount() = %d, want 1 (continua contando pendencia real pro tooltip mesmo Acked)", got)
	}
}

func TestSessionStoreAckClearsBlink(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "blocked"},
	}})

	before := s.Snapshot()[0]
	if before.Acked {
		t.Fatal("sessao nova nao deveria comecar Acked")
	}

	s.Ack("w1:p1")

	after := s.Snapshot()[0]
	if !after.Acked {
		t.Fatal("Ack nao marcou a sessao como reconhecida")
	}
}

func TestSessionStoreNewBlockedStatusResetsAck(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "blocked"},
	}})
	s.Ack("w1:p1")

	// Sessao volta a working e bloqueia de novo depois -- precisa piscar de novo.
	s.ApplyMessage(RelayMessage{Type: "agent_update", Agent: &PanePayload{PaneID: "w1:p1", Status: "working"}})
	s.ApplyMessage(RelayMessage{Type: "agent_update", Agent: &PanePayload{PaneID: "w1:p1", Status: "blocked"}})

	if s.Snapshot()[0].Acked {
		t.Fatal("uma nova transicao para blocked deveria resetar Acked")
	}
}

// TestSessionStoreSnapshotPreservesAckAcrossFullResnapshot cobre o bug real
// achado na revisao do oracle: o merge de um "agents" (snapshot completo)
// comparava contra um mapa NOVO vazio em vez do estado anterior, entao um
// reconnect (que sempre manda um "agents" completo de novo) apagava Acked de
// toda sessao ja reconhecida e ela voltava a piscar sem motivo.
func TestSessionStoreSnapshotPreservesAckAcrossFullResnapshot(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "blocked", Title: "A"},
	}})
	s.Ack("w1:p1")

	// Simula reconexao: o relay manda o snapshot completo de novo, pane
	// continua blocked (nao houve nova transicao).
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "blocked", Title: "A"},
	}})

	if !s.Snapshot()[0].Acked {
		t.Fatal("um novo snapshot completo com o MESMO status blocked nao deveria resetar Acked")
	}
}

// TestSessionStorePartialUpdateDoesNotClearOtherFields cobre o segundo bug
// achado na revisao: um agent_update parcial (so status, sem title/timestamp)
// sobrescrevia Title com "" e LastActiveAt com o epoch zero (1970), fazendo a
// coluna Tempo mostrar centenas de milhares de horas.
func TestSessionStorePartialUpdateDoesNotClearOtherFields(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working", Title: "Fazendo algo", LastActiveAt: 5000},
	}})

	// Update parcial: so o status mudou, title/timestamp ausentes no JSON.
	s.ApplyMessage(RelayMessage{Type: "agent_update", Agent: &PanePayload{
		PaneID: "w1:p1", Status: "blocked",
	}})

	got := s.Snapshot()[0]
	if got.Title != "Fazendo algo" {
		t.Fatalf("Title = %q, esperado preservado de 'Fazendo algo'", got.Title)
	}
	if got.LastActiveAt.UnixMilli() != 5000 {
		t.Fatalf("LastActiveAt = %v, esperado preservado (epoch ms 5000)", got.LastActiveAt)
	}
}

// TestSessionStorePreservesAgentAcrossPartialUpdate cobre o campo Agent
// (harness: claude/opencode), decodificado do protocolo mas hoje
// descartado no merge -- mesmo padrao de Title/Label, um update parcial
// sem Agent nao pode apagar o que ja tinhamos.
func TestSessionStorePreservesAgentAcrossPartialUpdate(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Agent: "claude", Status: "working"},
	}})

	s.ApplyMessage(RelayMessage{Type: "agent_update", Agent: &PanePayload{
		PaneID: "w1:p1", Status: "blocked",
	}})

	got := s.Snapshot()[0]
	if got.Agent != "claude" {
		t.Fatalf("Agent = %q, esperado preservado de 'claude'", got.Agent)
	}
}

func TestSessionSinceDuration(t *testing.T) {
	sess := Session{LastActiveAt: time.Now().Add(-90 * time.Second)}
	d := sess.Since()
	if d < 89*time.Second || d > 91*time.Second {
		t.Fatalf("Since() = %v, esperado ~90s", d)
	}
}

// TestSessionStatusLineFormatsStatusAndTime cobre a substituicao da
// duracao relativa por horario absoluto HH:MM embutido na coluna Status
// (decisao do redesign de UI, ver research/2026-09-08-redesign-...).
func TestSessionStatusLineFormatsStatusAndTime(t *testing.T) {
	sess := Session{Status: "working", LastActiveAt: time.Date(2026, 9, 8, 14, 31, 0, 0, time.Local)}
	got := sess.StatusLine()
	want := "working · 14:31"
	if got != want {
		t.Fatalf("StatusLine() = %q, want %q", got, want)
	}
}
