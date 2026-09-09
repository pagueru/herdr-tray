package main

import (
	"embed"
	"encoding/json"
	"log"
)

//go:embed web/desktop.css web/chrome.css web/desktop.js
var webFS embed.FS

// overrideScript monta o único script injetado no WebView2 via Init().
//
// Duas folhas, em duas variáveis, porque têm ciclos de vida diferentes: o
// toggle desktop/mobile desliga o <style> do LAYOUT, e os controles de janela
// não podem ir junto -- sem barra de título nativa, isso deixaria a janela sem
// botão de fechar.
func overrideScript() string {
	js, err := webFS.ReadFile("web/desktop.js")
	if err != nil {
		log.Printf("ler desktop.js embutido: %v", err)
		return ""
	}
	return cssVar("__DSK_CSS", "web/desktop.css") +
		cssVar("__DSK_CHROME_CSS", "web/chrome.css") +
		string(js)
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
