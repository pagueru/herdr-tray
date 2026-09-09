package main

import (
	"embed"
	"encoding/json"
	"log"
)

//go:embed web/desktop.css web/desktop.js
var webFS embed.FS

// overrideScript monta o único script injetado no WebView2 via Init(): a
// folha de estilo vira um literal JSON atribuído a window.__DSK_CSS, e o
// desktop.js a lê de lá. Serializar como JSON não é preciosismo -- o CSS tem
// quebras de linha e aspas, e concatenar cru quebraria o script em runtime
// sem nenhum erro visível na janela.
func overrideScript() string {
	css, err := webFS.ReadFile("web/desktop.css")
	if err != nil {
		log.Printf("ler desktop.css embutido: %v", err)
		css = nil
	}
	js, err := webFS.ReadFile("web/desktop.js")
	if err != nil {
		log.Printf("ler desktop.js embutido: %v", err)
		return ""
	}
	lit, err := json.Marshal(string(css))
	if err != nil {
		log.Printf("serializar css: %v", err)
		lit = []byte(`""`)
	}
	return "window.__DSK_CSS = " + string(lit) + ";\n" + string(js)
}
