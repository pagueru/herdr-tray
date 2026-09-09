package main

import (
	"embed"
	"encoding/json"
	"log"
	"strings"
)

//go:embed web/desktop.css web/chrome.css web/columns.js web/desktop.js
var webFS embed.FS

// overrideScript monta o único script injetado no WebView2 via Init().
//
// As folhas vão em variáveis separadas porque têm ciclos de vida diferentes: o
// toggle desktop/mobile desliga o <style> do LAYOUT, e os controles de janela
// não podem ir junto -- sem barra de título nativa, isso deixaria a janela sem
// botão de fechar.
//
// A ordem dos scripts importa: columns.js define window.__DSK_COLS, que o
// desktop.js consome na instalação do layout.
func overrideScript() string {
	js, err := webFS.ReadFile("web/desktop.js")
	if err != nil {
		log.Printf("ler desktop.js embutido: %v", err)
		return ""
	}
	cols, err := webFS.ReadFile("web/columns.js")
	if err != nil {
		log.Printf("ler columns.js embutido: %v", err)
		return ""
	}
	var b strings.Builder
	b.WriteString(cssVar("__DSK_CSS", "web/desktop.css"))
	b.WriteString(cssVar("__DSK_CHROME_CSS", "web/chrome.css"))
	b.Write(cols)
	b.WriteString("\n")
	b.Write(js)
	return b.String()
}

// cssVar embute uma folha como literal JSON atribuído a window.<name>.
// Serializar como JSON não é preciosismo: o CSS tem quebras de linha e aspas,
// e concatenar cru quebraria o script em runtime sem nenhum erro visível na
// janela.
func cssVar(name, path string) string {
	css, err := webFS.ReadFile(path)
	if err != nil {
		log.Printf("ler %s embutido: %v", path, err)
		css = nil
	}
	lit, err := json.Marshal(string(css))
	if err != nil {
		log.Printf("serializar %s: %v", path, err)
		lit = []byte(`""`)
	}
	return "window." + name + " = " + string(lit) + ";\n"
}
