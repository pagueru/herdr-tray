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

func TestSessionStoreAttentionCountsBlockedAndUnseenDone(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "blocked", LastActiveAt: 1000, LastSeenAt: 500},
		{PaneID: "w1:p2", Status: "working"},
		{PaneID: "w1:p3", Status: "blocked"},
		// Terminou e ninguem abriu: conta.
		{PaneID: "w1:p4", Status: "done", LastActiveAt: 9000, LastSeenAt: 8000},
		// Terminou e o operador ja olhou: nao conta.
		{PaneID: "w1:p5", Status: "done", LastActiveAt: 8000, LastSeenAt: 9000},
		{PaneID: "w1:p6", Status: "idle", LastActiveAt: 9000, LastSeenAt: 9000},
		{PaneID: "w1:p7", Status: "unknown"},
	}})

	att := s.Attention()
	if att.Blocked != 2 {
		t.Fatalf("Blocked = %d, want 2", att.Blocked)
	}
	if att.Unseen != 1 {
		t.Fatalf("Unseen = %d, want 1", att.Unseen)
	}
	if att.Total() != 3 {
		t.Fatalf("Total() = %d, want 3", att.Total())
	}
	if att.Worst() != "blocked" {
		t.Fatalf("Worst() = %q, want blocked", att.Worst())
	}
}

func TestSessionStoreAttentionOrangeWhenOnlyUnseenDone(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "done", LastActiveAt: 9000, LastSeenAt: 8000},
		{PaneID: "w1:p2", Status: "done", LastActiveAt: 9000, LastSeenAt: 8000},
	}})

	att := s.Attention()
	if att.Unseen != 2 || att.Blocked != 0 {
		t.Fatalf("Attention() = %+v, want 2 unseen e 0 blocked", att)
	}
	if att.Worst() != "unseen" {
		t.Fatalf("Worst() = %q, want unseen", att.Worst())
	}
}

func TestSessionStoreAttentionEmptyWithoutPending(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "working"},
		{PaneID: "w1:p2", Status: "idle", LastActiveAt: 9000, LastSeenAt: 9000},
	}})

	att := s.Attention()
	if att.Total() != 0 || att.Worst() != "" {
		t.Fatalf("Attention() = %+v (Worst %q), want zero e vazio", att, att.Worst())
	}
}

// Um agent_update parcial (so status) nao pode apagar o last_seen_at que ja
// tinhamos: sem ele, um `done` ja visto voltaria a contar como pendencia.
func TestSessionStorePartialUpdateKeepsLastSeenAt(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p1", Status: "done", LastActiveAt: 8000, LastSeenAt: 9000},
	}})
	s.ApplyMessage(RelayMessage{Type: "agent_update", Agent: &PanePayload{
		PaneID: "w1:p1", Status: "done",
	}})

	if got := s.Snapshot()[0].LastSeenAt.UnixMilli(); got != 9000 {
		t.Fatalf("LastSeenAt = %d, want 9000 (update parcial nao pode apagar)", got)
	}
	if att := s.Attention(); att.Total() != 0 {
		t.Fatalf("attention = %+v, um done ja visto nao deveria contar", att)
	}
}

func TestSessionStoreBlockedIDs(t *testing.T) {
	s := NewSessionStore()
	s.ApplyMessage(RelayMessage{Type: "agents", Agents: []PanePayload{
		{PaneID: "w1:p2", Status: "blocked"},
		{PaneID: "w1:p1", Status: "blocked"},
		{PaneID: "w1:p3", Status: "working"},
		{PaneID: "w1:p4", Status: "done", LastActiveAt: 9000, LastSeenAt: 8000},
	}})

	// Ordenado: o pisca compara conjuntos, mas ordem estavel deixa o teste e o
	// log previsiveis.
	got := s.BlockedIDs()
	if len(got) != 2 || got[0] != "w1:p1" || got[1] != "w1:p2" {
		t.Fatalf("BlockedIDs() = %v, want [w1:p1 w1:p2]", got)
	}
	// done nao visto NAO pisca: o pisca e do que precisa de resposta.
	if s.Attention().Unseen != 1 {
		t.Fatalf("unseen = %d, want 1", s.Attention().Unseen)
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
