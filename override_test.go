package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOverrideScriptEmbutiCSSComoLiteralJSON(t *testing.T) {
	js := overrideScript()

	if !strings.HasPrefix(js, "window.__DSK_CSS = ") {
		t.Fatalf("script deve começar definindo __DSK_CSS, começa com %q", js[:40])
	}
	// O CSS tem quebras de linha e aspas: se não for serializado como JSON,
	// o script injetado quebra em runtime sem nenhum erro visível.
	line := js[:strings.Index(js, "\n")]
	raw := strings.TrimSuffix(strings.TrimPrefix(line, "window.__DSK_CSS = "), ";")
	var css string
	if err := json.Unmarshal([]byte(raw), &css); err != nil {
		t.Fatalf("__DSK_CSS não é um literal JSON válido: %v", err)
	}
	if !strings.Contains(css, ".agent.dsk") {
		t.Errorf("CSS embutido não contém a regra .agent.dsk")
	}
	if !strings.Contains(css, "dsk-blink") {
		t.Errorf("CSS embutido não contém a animação de linha bloqueada")
	}
}

func TestOverrideScriptContemOJSDoOverride(t *testing.T) {
	js := overrideScript()
	for _, marker := range []string{"window.__dsk", "herdr_dsk_mode", "waitFor"} {
		if !strings.Contains(js, marker) {
			t.Errorf("script injetado não contém %q", marker)
		}
	}
}
