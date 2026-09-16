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

func TestEstiloDeChromeNaoVaiNaFolhaDesligavel(t *testing.T) {
	// desktop.css é DESLIGADO pelo toggle desktop/mobile. Qualquer estilo que
	// precise valer nos dois modos (controles de janela, botão de toggle) tem
	// de morar em chrome.css, senão o elemento muda de aparência ao alternar
	// -- foi o que aconteceu com o #dskBtn, que ganhava borda e fonte menor no
	// modo desktop e voltava ao estilo do upstream no mobile.
	layout, err := webFS.ReadFile("web/desktop.css")
	if err != nil {
		t.Fatalf("ler desktop.css: %v", err)
	}
	for _, seletor := range []string{"#dskBtn {", "#dsk-winctl {"} {
		if strings.Contains(string(layout), seletor) {
			t.Errorf("%q não pode ser estilizado em desktop.css (folha desligável); use chrome.css", seletor)
		}
	}
}

func TestPushDesligadoFicaNaFolhaPermanente(t *testing.T) {
	// A janela desktop já tem WebSocket ao vivo pro relay; Web Push só serve
	// ao caso mobile (ADR-009/010) e aqui só produz o toast nativo do
	// Windows. O controle é escondido em chrome.css (a folha PERMANENTE) --
	// se fosse desktop.css (a desligável), reapareceria ao alternar pra
	// mobile com Ctrl+Shift+D.
	chrome, err := webFS.ReadFile("web/chrome.css")
	if err != nil {
		t.Fatalf("ler chrome.css: %v", err)
	}
	if !strings.Contains(string(chrome), "#pushToggle") {
		t.Error("chrome.css deveria esconder o controle de Push Notifications")
	}
	layout, err := webFS.ReadFile("web/desktop.css")
	if err != nil {
		t.Fatalf("ler desktop.css: %v", err)
	}
	if strings.Contains(string(layout), "#pushToggle") {
		t.Error("regra de esconder push não pode ir em desktop.css (folha desligável); use chrome.css")
	}
}

func TestOverrideScriptDesligaWebPushNoDesktop(t *testing.T) {
	js := overrideScript()
	if !strings.Contains(js, "disableDesktopPush") {
		t.Error("script injetado não contém disableDesktopPush")
	}
	// Regressão: window.ws não existe -- é binding léxico de state.js. Usar
	// window.ws silenciosamente nunca envia push_unsubscribe (a checagem
	// `typeof window.ws !== 'undefined'` é sempre false).
	if strings.Contains(js, "window.ws") {
		t.Error("script não pode acessar window.ws (binding léxico, não propriedade de window)")
	}
}

func TestCarryDoCronometroInstalaForaDoLayout(t *testing.T) {
	js := overrideScript()
	// O carry do `done` -> `idle` precisa de waitFor próprio, fora do
	// installLayout: a âncora tem de ser registrada nos dois modos de layout e
	// mesmo com as colunas Tempo/Hora ocultas, senão o número reinicia na
	// próxima vez que a sessão for aberta. E o render do autor tem de ser
	// chamado, não reimplementado (regra do override, ADR-014).
	for _, marker := range []string{
		"const installCarry = () =>",
		"waitFor(carryReady, installCarry, 'carry')",
		"const origRender = window.render",
		"return origRender.apply(this, arguments)",
	} {
		if !strings.Contains(js, marker) {
			t.Errorf("script injetado não contém %q", marker)
		}
	}
}

func TestAlcaDeRedimensionarNaoPodeSerRecortada(t *testing.T) {
	// A alça fica fora da caixa da célula (right negativo) para invadir a gap
	// e ter área de clique confortável. Se a célula recortar o conteúdo, a
	// alça fica invisível E não clicável -- foi o que impediu o
	// redimensionamento de funcionar na primeira versão.
	css, err := webFS.ReadFile("web/desktop.css")
	if err != nil {
		t.Fatalf("ler desktop.css: %v", err)
	}
	bloco := blocoCSS(string(css), "#dsk-head .dsk-th")
	if bloco == "" {
		t.Fatal("bloco de #dsk-head .dsk-th não encontrado")
	}
	if strings.Contains(bloco, "overflow: hidden") {
		t.Error("#dsk-head .dsk-th não pode ter overflow: hidden -- recorta a alça; trunque em .dsk-th-label")
	}
}

// blocoCSS devolve as DECLARAÇÕES da primeira regra com o seletor dado, sem
// comentários -- senão um comentário que menciona a propriedade proibida
// derruba o teste, o que aconteceu com o comentário que explica justamente por
// que a propriedade não está ali.
func blocoCSS(css, seletor string) string {
	needle := seletor + " {"
	i := strings.Index(css, needle)
	if i < 0 {
		return ""
	}
	rest := css[i+len(needle):]
	j := strings.Index(rest, "}")
	if j < 0 {
		return ""
	}
	return semComentarios(rest[:j])
}

func semComentarios(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		fim := strings.Index(s[i:], "*/")
		if fim < 0 {
			return b.String() // comentário sem fecho: descarta o resto
		}
		s = s[i+fim+2:]
	}
}
