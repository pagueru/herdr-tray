package main

import "testing"

func TestDecodeAgentsSnapshot(t *testing.T) {
	raw := []byte(`{"type":"agents","agents":[{"pane_id":"w1:p1","agent":"claude","label":"foo","status":"working","title":"Doing X","last_active_at":1000,"last_seen_at":2000}]}`)

	msg, err := decodeRelayMessage(raw)
	if err != nil {
		t.Fatalf("decodeRelayMessage: %v", err)
	}
	if msg.Type != "agents" {
		t.Fatalf("Type = %q, want agents", msg.Type)
	}
	if len(msg.Agents) != 1 {
		t.Fatalf("len(Agents) = %d, want 1", len(msg.Agents))
	}
	p := msg.Agents[0]
	if p.PaneID != "w1:p1" || p.Status != "working" || p.Title != "Doing X" {
		t.Fatalf("pane decodificado errado: %+v", p)
	}
	if p.LastActiveAt != 1000 || p.LastSeenAt != 2000 {
		t.Fatalf("timestamps errados: %+v", p)
	}
}

func TestDecodeAgentUpdate(t *testing.T) {
	raw := []byte(`{"type":"agent_update","agent":{"pane_id":"w1:p2","status":"blocked","last_active_at":5000}}`)

	msg, err := decodeRelayMessage(raw)
	if err != nil {
		t.Fatalf("decodeRelayMessage: %v", err)
	}
	if msg.Type != "agent_update" {
		t.Fatalf("Type = %q, want agent_update", msg.Type)
	}
	if msg.Agent == nil || msg.Agent.PaneID != "w1:p2" || msg.Agent.Status != "blocked" {
		t.Fatalf("agent_update decodificado errado: %+v", msg.Agent)
	}
}

func TestDecodeIgnoresUnknownType(t *testing.T) {
	raw := []byte(`{"type":"sessions","sources":[{"host":"local"}]}`)

	msg, err := decodeRelayMessage(raw)
	if err != nil {
		t.Fatalf("decodeRelayMessage não deveria falhar em tipo desconhecido: %v", err)
	}
	if msg.Type != "sessions" {
		t.Fatalf("Type = %q, want sessions", msg.Type)
	}
}

func TestDecodeInvalidJSON(t *testing.T) {
	_, err := decodeRelayMessage([]byte(`{not json`))
	if err == nil {
		t.Fatal("decodeRelayMessage deveria falhar com JSON inválido")
	}
}

// A mensagem "blocked" do relay usa o MESMO nome de campo com outro tipo:
// `agent` é a string do harness ("claude"), não o objeto de pane que vem em
// "agent_update" (ver herdr-remote/relay/herdr_relay.py, blocked_message).
// Um decoder que assume objeto sempre falha e descarta a mensagem inteira --
// era o `cannot unmarshal string into Go struct field RelayMessage.agent`
// que aparecia no tray.log (LRN-20260909-003).
func TestDecodeBlockedComAgentString(t *testing.T) {
	raw := []byte(`{
		"type": "blocked",
		"pane_id": "w6:p4",
		"agent": "claude",
		"project": "herdr-tray",
		"host": "local",
		"prompt": "Escolha uma opcao",
		"prompt_id": "abc123",
		"interaction": "prompt"
	}`)

	msg, err := decodeRelayMessage(raw)
	if err != nil {
		t.Fatalf("mensagem blocked não deveria falhar na decodificação: %v", err)
	}
	if msg.Type != "blocked" {
		t.Errorf("Type = %q, want blocked", msg.Type)
	}
	if msg.Agent != nil {
		t.Error("com `agent` string, o ponteiro de pane deve ficar nil, não inventar pane")
	}
}

func TestDecodeAgentUpdateContinuaFuncionando(t *testing.T) {
	raw := []byte(`{"type":"agent_update","agent":{"pane_id":"w6:p4","agent":"claude","status":"working","title":"T"}}`)
	msg, err := decodeRelayMessage(raw)
	if err != nil {
		t.Fatalf("decodeRelayMessage: %v", err)
	}
	if msg.Agent == nil {
		t.Fatal("agent_update deve popular o pane")
	}
	if msg.Agent.PaneID != "w6:p4" || msg.Agent.Status != "working" || msg.Agent.Agent != "claude" {
		t.Errorf("pane decodificado errado: %+v", *msg.Agent)
	}
}

func TestDecodeAgentObjetoMalformadoAindaEhErro(t *testing.T) {
	// Tolerar string não pode virar tolerar QUALQUER coisa: um objeto com
	// campo de tipo errado segue sendo erro, senão o merge receberia zero-value
	// achando que o relay mandou isso.
	raw := []byte(`{"type":"agent_update","agent":{"pane_id":123}}`)
	if _, err := decodeRelayMessage(raw); err == nil {
		t.Error("objeto malformado deveria continuar sendo erro de decodificação")
	}
}

func TestDecodeAgentNuloOuAusente(t *testing.T) {
	for _, raw := range []string{
		`{"type":"sessions"}`,
		`{"type":"agent_update","agent":null}`,
	} {
		msg, err := decodeRelayMessage([]byte(raw))
		if err != nil {
			t.Errorf("%s: erro inesperado: %v", raw, err)
		}
		if msg.Agent != nil {
			t.Errorf("%s: Agent deveria ser nil", raw)
		}
	}
}

func TestDecodePhoneModeRequest(t *testing.T) {
	msg, err := decodeRelayMessage([]byte(`{"type":"phone_mode_request","on":true}`))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if msg.Type != "phone_mode_request" || msg.On == nil || !*msg.On {
		t.Fatalf("pedido do modo celular perdido no decode: %+v", msg)
	}
}
