package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// herdrCmdTimeout limita cada chamada ao CLI: o item do menu não pode ficar
// pendurado num server travado.
const herdrCmdTimeout = 5 * time.Second

// herdrRunner executa o CLI do Herdr e devolve o stdout (borda testável).
type herdrRunner func(args ...string) ([]byte, error)

// openClaudeTab cria uma tab em dir e digita `claude` no pane dela. O shell do
// pane ainda subindo não perde o texto: medido ao vivo em 2026-10-03, o
// `pane run` logo após o `tab create` chega ao prompt (a entrada fica no buffer
// do pty), então não há espera entre os dois passos.
func openClaudeTab(run herdrRunner, dir string) error {
	out, err := run("tab", "create", "--cwd", dir, "--focus")
	if err != nil {
		return fmt.Errorf("criar tab: %w", err)
	}
	var resp struct {
		Result struct {
			RootPane struct {
				PaneID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return fmt.Errorf("resposta do tab create: %w", err)
	}
	pane := resp.Result.RootPane.PaneID
	if pane == "" {
		return errors.New("resposta do tab create sem root_pane.pane_id")
	}
	if _, err := run("pane", "run", pane, "claude"); err != nil {
		return fmt.Errorf("rodar claude em %s: %w", pane, err)
	}
	return nil
}

// execHerdr roda o CLI do Herdr com janela oculta (newCmd) e timeout curto. O
// erro leva o stderr, que é onde o Herdr devolve o JSON de erro.
func execHerdr(args ...string) ([]byte, error) {
	bin := herdrBinary()
	if bin == "" {
		return nil, errors.New("CLI do herdr não encontrado (HERDR_BIN ou PATH)")
	}
	cmd := newCmd(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	timer := time.AfterFunc(herdrCmdTimeout, func() { _ = cmd.Process.Kill() })
	err := cmd.Wait()
	timer.Stop()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%w: %s", err, msg)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}
