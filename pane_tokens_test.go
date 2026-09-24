package main

import "testing"

func TestParsePaneTokens(t *testing.T) {
	raw := []byte(`{"id":"cli:pane:list","result":{"panes":[
		{"pane_id":"w4:p5C","agent":"claude","tokens":{"smart_rename_display":"x","cache":"CH87.3% 14:32"}},
		{"pane_id":"w4:p64","tokens":{"smart_rename_display":"bash"}},
		{"pane_id":"w4:p70"}]}}`)
	got, err := parsePaneTokens(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got["w4:p5C"]["cache"] != "CH87.3% 14:32" {
		t.Fatalf("cache ausente: %v", got)
	}
	if _, ok := got["w4:p70"]; ok {
		t.Fatalf("pane sem tokens não deveria entrar: %v", got)
	}
}

func TestPaneTokensCacheVazioAntesDoPrimeiroRefresh(t *testing.T) {
	var c paneTokensCache
	if got := c.Get(); got == nil || len(got) != 0 {
		t.Fatalf("esperava mapa vazio não-nil (vira {} no JS), veio %v", got)
	}
	c.set(map[string]map[string]string{"w1:p1": {"cache": "CH1.0%"}})
	if c.Get()["w1:p1"]["cache"] != "CH1.0%" {
		t.Fatalf("set não refletiu no Get: %v", c.Get())
	}
}

func TestParsePaneTokensInvalido(t *testing.T) {
	if _, err := parsePaneTokens([]byte("não é json")); err == nil {
		t.Fatal("esperava erro para JSON inválido")
	}
}
