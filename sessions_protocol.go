package main

import "encoding/json"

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
// (campo "type" decide qual dos dois ponteiros abaixo é relevante).
type RelayMessage struct {
	Type   string        `json:"type"`
	Agents []PanePayload `json:"agents"`
	Agent  *PanePayload  `json:"agent"`
}

// decodeRelayMessage decodifica uma mensagem WebSocket bruta do relay.
// Tipos não reconhecidos (ex. "sessions") decodificam sem erro; quem chama
// decide o que fazer com Type desconhecido.
func decodeRelayMessage(raw []byte) (RelayMessage, error) {
	var msg RelayMessage
	err := json.Unmarshal(raw, &msg)
	return msg, err
}
