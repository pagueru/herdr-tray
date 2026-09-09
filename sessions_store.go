package main

import (
	"sort"
	"sync"
	"time"
)

// Session é o estado local de um pane, já convertido para os tipos que a
// janela usa (timestamps do relay chegam em epoch ms; Acked controla o
// blink da linha bloqueada até o operador selecionar).
type Session struct {
	PaneID       string
	Agent        string
	Status       string
	Title        string
	Label        string
	LastActiveAt time.Time
	Acked        bool
}

func (s Session) Since() time.Duration {
	return time.Since(s.LastActiveAt)
}

// StatusLine formata o status com o horário (HH:MM) da última atividade
// embutido, ex. "working · 14:31" -- substitui a coluna Tempo separada
// (duração relativa) do design anterior.
func (s Session) StatusLine() string {
	return s.Status + " · " + s.LastActiveAt.Format("15:04")
}

// SessionStore mantém o snapshot local das sessões, thread-safe: escrito
// pela goroutine do SessionClient, lido pela goroutine de UI via Snapshot().
type SessionStore struct {
	mu    sync.Mutex
	panes map[string]Session
}

func NewSessionStore() *SessionStore {
	return &SessionStore{panes: make(map[string]Session)}
}

// ApplyMessage replica agent_state.py (apply_agent_message): "agents" é um
// snapshot completo que substitui a LISTA de panes (um pane que sumiu do
// snapshot é removido), mas cada pane individual faz merge contra o que já
// tínhamos dele -- nunca contra um registro vazio -- para não perder Acked
// nem campos não repetidos no snapshot. "agent_update" faz merge de um pane
// só. Qualquer outro Type (ex. "sessions") é ignorado.
func (s *SessionStore) ApplyMessage(msg RelayMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch msg.Type {
	case "agents":
		next := make(map[string]Session, len(msg.Agents))
		for _, p := range msg.Agents {
			next[p.PaneID] = s.mergePane(s.panes[p.PaneID], p)
		}
		s.panes = next
	case "agent_update":
		if msg.Agent == nil || msg.Agent.PaneID == "" {
			return
		}
		s.panes[msg.Agent.PaneID] = s.mergePane(s.panes[msg.Agent.PaneID], *msg.Agent)
	}
}

// mergePane aplica um PanePayload sobre o Session existente (zero value se
// for pane novo). Um update parcial (ex.: só status, sem title) NÃO deve
// apagar os campos que já tínhamos -- só sobrescreve o que veio preenchido
// (string não-vazia, epoch ms não-zero). Uma NOVA transição para "blocked"
// (não estava blocked antes) reseta Acked, para a linha voltar a piscar.
func (s *SessionStore) mergePane(current Session, p PanePayload) Session {
	wasBlocked := current.Status == "blocked"
	current.PaneID = p.PaneID
	if p.Status != "" {
		current.Status = p.Status
	}
	if p.Agent != "" {
		current.Agent = p.Agent
	}
	if p.Title != "" {
		current.Title = p.Title
	}
	if p.Label != "" {
		current.Label = p.Label
	}
	if p.LastActiveAt != 0 {
		current.LastActiveAt = time.UnixMilli(p.LastActiveAt)
	}
	if current.Status == "blocked" && !wasBlocked {
		current.Acked = false
	}
	return current
}

// Ack marca uma sessão como reconhecida (para de piscar) até a próxima
// transição para "blocked".
func (s *SessionStore) Ack(paneID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.panes[paneID]; ok {
		sess.Acked = true
		s.panes[paneID] = sess
	}
}

// Snapshot devolve as sessões ordenadas por PaneID (ordem estável para a
// TableView, que reescreve a lista inteira a cada PublishRowsReset).
func (s *SessionStore) Snapshot() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, 0, len(s.panes))
	for _, sess := range s.panes {
		out = append(out, sess)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PaneID < out[j].PaneID })
	return out
}

// PendingCount conta sessões em "blocked" -- usado no tooltip do tray, que
// deve refletir pendências reais mesmo já reconhecidas na tela (Acked só
// para o blink, não resolve o bloqueio no agente).
func (s *SessionStore) PendingCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, sess := range s.panes {
		if sess.Status == "blocked" {
			n++
		}
	}
	return n
}

// HasUnackedBlocked conta só sessões "blocked" ainda não reconhecidas --
// usado pelo ticker de blink para decidir se há algo de fato piscando
// neste tick. Diferente de PendingCount: uma sessão blocked já Acked não
// deve mais disparar Invalidate() a cada 500ms (repaint sem mudança visual
// nenhuma, percebido como flicker).
func (s *SessionStore) HasUnackedBlocked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sess := range s.panes {
		if sess.Status == "blocked" && !sess.Acked {
			return true
		}
	}
	return false
}
