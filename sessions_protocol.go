package main

import (
	"bytes"
	"encoding/json"
)

// PanePayload é o formato de um pane dentro de "agents" ou "agent_update",
// só os campos que este cliente usa (ver herdr-remote/CLAUDE.md, secao
// "WebSocket Protocol" e "Pane activity" -- o relay manda bem mais campos,
// o resto é ignorado pelo encoding/json por padrão). Um agent_update é
// tipicamente PARCIAL -- campo ausente no JSON fica no zero-value da
// linguagem (string vazia, int64 zero), e é responsabilidade de quem
// consome (SessionStore.mergePane) nunca tratar isso como "apagar o campo".
type PanePayload struct {
	PaneID       string `json:"pane_id"`
	Agent        string `json:"agent"`
	Label        string `json:"label"`
	Status       string `json:"status"`
	Title        string `json:"title"`
	LastActiveAt int64  `json:"last_active_at"`
	LastSeenAt   int64  `json:"last_seen_at"`
}

// RelayMessage é o envelope comum de toda mensagem do relay
// (campo "type" decide qual dos dois campos abaixo é relevante).
type RelayMessage struct {
	Type   string        `json:"type"`
	Agents []PanePayload `json:"agents"`
	Agent  *PanePayload  `json:"agent"`
	// On vem só no "phone_mode_request" (patch local do relay, TODO-038).
	On *bool `json:"on"`
}

// relayEnvelope é o envelope cru. `agent` fica como RawMessage porque o relay
// usa o MESMO nome de campo para duas coisas diferentes: em "agent_update" é
// o objeto do pane, e em "blocked" é a STRING do harness ("claude", "omp") --
// ver `blocked_message` em herdr-remote/relay/herdr_relay.py.
type relayEnvelope struct {
	Type   string          `json:"type"`
	Agents []PanePayload   `json:"agents"`
	Agent  json.RawMessage `json:"agent"`
	On     *bool           `json:"on"`
}

// decodeRelayMessage decodifica uma mensagem WebSocket bruta do relay.
//
// Tipos não reconhecidos (ex. "sessions") decodificam sem erro; quem chama
// decide o que fazer com Type desconhecido.
//
// O campo `agent` é interpretado pela FORMA, não pelo tipo da mensagem: só
// vira pane quando é objeto JSON. Antes disso, toda mensagem "blocked" era
// descartada com `cannot unmarshal string into Go struct field
// RelayMessage.agent` (visto em produção no tray.log, LRN-20260909-003), o
// que jogava fora a mensagem inteira -- pane_id, status e prompt incluídos.
// Checar a forma, e não `Type == "agent_update"`, mantém isso funcionando se
// outro tipo de mensagem passar a carregar o objeto de pane.
func decodeRelayMessage(raw []byte) (RelayMessage, error) {
	var env relayEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return RelayMessage{}, err
	}
	// Todo campo novo do envelope entra AQUI: os retornos antecipados abaixo
	// (agent ausente ou string) devolvem este literal.
	msg := RelayMessage{Type: env.Type, Agents: env.Agents, On: env.On}

	trimmed := bytes.TrimSpace(env.Agent)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return msg, nil
	}
	if trimmed[0] != '{' {
		// String (o harness em "blocked") ou qualquer outra forma escalar:
		// não é pane, e não é erro.
		return msg, nil
	}

	// Objeto: aí sim tem de decodificar direito. Objeto malformado continua
	// sendo erro -- tolerar a string não pode virar tolerar qualquer coisa,
	// ou o merge receberia zero-value achando que o relay mandou isso.
	var pane PanePayload
	if err := json.Unmarshal(trimmed, &pane); err != nil {
		return msg, err
	}
	msg.Agent = &pane
	return msg, nil
}
