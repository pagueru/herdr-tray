package main

import (
	"bytes"
	"encoding/json"
	"os"
	"sync"
	"time"
)

// paneTokensTimeout limita o `herdr pane list`: medido ~12 ms, mas um server
// travado não pode pendurar o poll da janela.
const paneTokensTimeout = 2 * time.Second

// parsePaneTokens extrai os tokens de metadado por pane do JSON de `herdr pane list`.
// O relay descarta esse campo; a janela lê direto para não forkar o relay (ADR-014).
func parsePaneTokens(raw []byte) (map[string]map[string]string, error) {
	var out struct {
		Result struct {
			Panes []struct {
				PaneID string            `json:"pane_id"`
				Tokens map[string]string `json:"tokens"`
			} `json:"panes"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	tokens := map[string]map[string]string{}
	for _, p := range out.Result.Panes {
		if p.PaneID != "" && len(p.Tokens) > 0 {
			tokens[p.PaneID] = p.Tokens
		}
	}
	return tokens, nil
}

// herdrBinary resolve o CLI do Herdr na mesma ordem do relay (HERDR_BIN, depois PATH),
// com HERDR_BIN_PATH no meio porque é o que o Herdr injeta nos panes.
func herdrBinary() string {
	for _, env := range []string{"HERDR_BIN", "HERDR_BIN_PATH"} {
		if v := os.Getenv(env); v != "" {
			return v
		}
	}
	if p, err := lookPath("herdr"); err == nil {
		return p
	}
	return ""
}

// paneTokensCache guarda a última leitura. O bind do go-webview2 roda síncrono
// na thread de UI (msgcb em webview.go), então ele só lê daqui; quem roda o
// `herdr pane list` é a goroutine de refresh.
type paneTokensCache struct {
	mu     sync.Mutex
	tokens map[string]map[string]string
}

func (c *paneTokensCache) Get() map[string]map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tokens == nil {
		return map[string]map[string]string{}
	}
	return c.tokens
}

func (c *paneTokensCache) set(tokens map[string]map[string]string) {
	c.mu.Lock()
	c.tokens = tokens
	c.mu.Unlock()
}

// refreshEvery atualiza o cache já na entrada e depois a cada intervalo, pela
// vida do processo da janela (que é separado do tray e morre ao fechar).
func (c *paneTokensCache) refreshEvery(interval time.Duration, read func() map[string]map[string]string) {
	c.set(read())
	for range time.Tick(interval) {
		c.set(read())
	}
}

// readPaneTokens roda `herdr pane list` com janela oculta (newCmd) e timeout curto.
// Qualquer falha devolve mapa vazio: a coluna fica em branco, a janela não quebra.
func readPaneTokens() map[string]map[string]string {
	empty := map[string]map[string]string{}
	bin := herdrBinary()
	if bin == "" {
		return empty
	}
	cmd := newCmd(bin, "pane", "list")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		return empty
	}
	timer := time.AfterFunc(paneTokensTimeout, func() { _ = cmd.Process.Kill() })
	err := cmd.Wait()
	timer.Stop()
	if err != nil {
		return empty
	}
	tokens, err := parsePaneTokens(out.Bytes())
	if err != nil {
		return empty
	}
	return tokens
}
