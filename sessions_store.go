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
	// LastSeenAt é quando o operador abriu ou dirigiu o pane através do relay
	// (o relay carimba seen_at no foco e nas mensagens de SEEN_ON). É o que
	// distingue um `done` que ninguém viu de um `done` já resolvido -- ver
	// Attention().
	LastSeenAt time.Time
	Acked      bool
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
	if p.LastSeenAt != 0 {
		current.LastSeenAt = time.UnixMilli(p.LastSeenAt)
	}
	if current.Status == "blocked" && !wasBlocked {
		current.Acked = false
	}
	return current
}

// Ack marca uma sessão como reconhecida pelo operador. Continua aqui mesmo
// depois de a janela nativa sair: o campo Acked é o que impede uma sessão
// ainda bloqueada de "voltar a piscar" a cada snapshot completo do relay, e a
// lógica de reset em mergePane (nova transição para blocked) é coberta por
// testes que nasceram de dois bugs reais -- ver
// TestSessionStoreSnapshotPreservesAckAcrossFullResnapshot.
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

// Attention é o que conta como "esperando o operador" -- a mesma definição das
// seções Needs you e Ready · unseen da janela, e o número do badge:
//
//   - Blocked: agente parado num pedido de permissão/pergunta;
//   - Unseen:  `done` que o operador ainda não abriu (no relay, `active_at >
//     seen_at`; no Herdr, o `done` vira `idle` quando a tab é focada).
//
// Acked NÃO entra na conta: reconhecer na tela não resolve o bloqueio no
// agente, então um bloqueado continua pendente até ser respondido.
type Attention struct {
	Blocked int
	Unseen  int
}

func (a Attention) Total() int { return a.Blocked + a.Unseen }

// Worst é o bucket mais urgente, que decide a cor do badge: vermelho quando há
// alguém bloqueado, laranja quando só há `done` não visto, vazio sem nada.
func (a Attention) Worst() string {
	switch {
	case a.Blocked > 0:
		return "blocked"
	case a.Unseen > 0:
		return "unseen"
	default:
		return ""
	}
}

// BlockedIDs devolve os ids dos panes bloqueados. O pisca do botão da janela
// reage à CHEGADA de um bloqueio novo, então precisa dos ids: contar só o
// número piscaria quando um bloqueio troca por outro.
func (s *SessionStore) BlockedIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for id, sess := range s.panes {
		if sess.Status == "blocked" {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Attention conta o que está esperando o operador -- usado no tooltip do tray e
// no badge (ícone da bandeja + botão da janela).
func (s *SessionStore) Attention() Attention {
	s.mu.Lock()
	defer s.mu.Unlock()
	var att Attention
	for _, sess := range s.panes {
		switch {
		case sess.Status == "blocked":
			att.Blocked++
		case sess.Status == "done" && sess.LastActiveAt.After(sess.LastSeenAt):
			// Sem carimbo do relay (os dois zero), After é falso: um cliente
			// antigo não inventa pendência.
			att.Unseen++
		}
	}
	return att
}
