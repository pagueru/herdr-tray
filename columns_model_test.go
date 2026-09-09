package main

import (
	"os/exec"
	"strings"
	"testing"
)

// TestColumnsJS roda a suíte JS do modelo de colunas (web/columns.test.mjs)
// dentro do `go test`, para ela não virar teste que ninguém lembra de rodar.
//
// A lógica de coluna é JavaScript executado no WebView2 e não tem equivalente
// em Go; verificá-la abrindo janela só funciona olhando a tela. node cobre a
// parte que dá para cobrir sem GUI.
func TestColumnsJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node não encontrado no PATH; suíte JS do modelo de colunas não roda")
	}
	out, err := exec.Command(node, "web/columns.test.mjs").CombinedOutput()
	t.Log("\n" + strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("suíte JS falhou: %v", err)
	}
	if !strings.Contains(string(out), "passaram") {
		t.Fatal("saída da suíte JS não tem o resumo esperado")
	}
}
