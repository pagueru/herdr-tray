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

func TestOverrideScriptEmbuteColumnsAntesDoDesktop(t *testing.T) {
	js := overrideScript()
	// columns.js define window.__DSK_COLS, que o desktop.js consome na
	// instalação do layout: fora de ordem, o layout instala sem modelo de
	// coluna e a lista sai vazia.
	iCols := strings.Index(js, "window.__DSK_COLS")
	iUse := strings.Index(js, "const COLS = window.__DSK_COLS")
	if iCols < 0 {
		t.Fatal("columns.js não foi embutido (window.__DSK_COLS ausente)")
	}
	if iUse < 0 {
		t.Fatal("desktop.js não foi embutido (consumo de __DSK_COLS ausente)")
	}
	if iCols > iUse {
		t.Errorf("columns.js precisa vir ANTES do desktop.js (definição em %d, uso em %d)", iCols, iUse)
	}
}

func TestOverrideScriptTemChromeCSSSeparado(t *testing.T) {
	js := overrideScript()
	// Folha separada é o que mantém os controles de janela vivos quando o
	// toggle desliga o layout.
	if !strings.Contains(js, "window.__DSK_CHROME_CSS") {
		t.Error("chrome.css deveria ir em variável própria")
	}
	if !strings.Contains(js, "#dsk-winctl") {
		t.Error("chrome.css embutido não contém o estilo dos controles de janela")
	}
}
