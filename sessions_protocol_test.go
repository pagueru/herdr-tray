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
