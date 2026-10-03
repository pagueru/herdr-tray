package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// fakeHerdr grava as chamadas e devolve respostas em fila (uma por chamada).
type fakeHerdr struct {
	calls [][]string
	outs  [][]byte
	errs  []error
}

func (f *fakeHerdr) run(args ...string) ([]byte, error) {
	i := len(f.calls)
	f.calls = append(f.calls, args)
	var out []byte
	if i < len(f.outs) {
		out = f.outs[i]
	}
	var err error
	if i < len(f.errs) {
		err = f.errs[i]
	}
	return out, err
}

const tabCreatedJSON = `{"id":"cli:tab:create","result":{"root_pane":{"pane_id":"w1:p7","tab_id":"w1:t3"},"tab":{"tab_id":"w1:t3"},"type":"tab_created"}}`

func TestOpenClaudeTabCriaTabEDigitaClaude(t *testing.T) {
	f := &fakeHerdr{outs: [][]byte{[]byte(tabCreatedJSON), []byte(`{"result":{"type":"ok"}}`)}}

	if err := openClaudeTab(f.run, `C:\Users\rapha`); err != nil {
		t.Fatalf("openClaudeTab: %v", err)
	}

	want := [][]string{
		{"tab", "create", "--cwd", `C:\Users\rapha`, "--focus"},
		{"pane", "run", "w1:p7", "claude"},
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("chamadas = %v, quer %v", f.calls, want)
	}
}

func TestOpenClaudeTabFalhaNoTabCreateNaoRodaClaude(t *testing.T) {
	f := &fakeHerdr{errs: []error{errors.New("server fora")}}

	err := openClaudeTab(f.run, `C:\Users\rapha`)
	if err == nil || !strings.Contains(err.Error(), "server fora") {
		t.Fatalf("erro = %v, quer o erro do tab create", err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("pane run não deveria rodar: %v", f.calls)
	}
}

func TestOpenClaudeTabSemPaneIdNaResposta(t *testing.T) {
	f := &fakeHerdr{outs: [][]byte{[]byte(`{"result":{"tab":{"tab_id":"w1:t3"}}}`)}}

	if err := openClaudeTab(f.run, `C:\Users\rapha`); err == nil {
		t.Fatal("resposta sem root_pane.pane_id deveria falhar")
	}
	if len(f.calls) != 1 {
		t.Fatalf("pane run não deveria rodar: %v", f.calls)
	}
}

func TestOpenClaudeTabRespostaInvalida(t *testing.T) {
	f := &fakeHerdr{outs: [][]byte{[]byte("não é json")}}

	if err := openClaudeTab(f.run, `C:\Users\rapha`); err == nil {
		t.Fatal("JSON inválido deveria falhar")
	}
}

func TestOpenClaudeTabFalhaNoPaneRun(t *testing.T) {
	f := &fakeHerdr{
		outs: [][]byte{[]byte(tabCreatedJSON)},
		errs: []error{nil, errors.New("pane sumiu")},
	}

	err := openClaudeTab(f.run, `C:\Users\rapha`)
	if err == nil || !strings.Contains(err.Error(), "pane sumiu") {
		t.Fatalf("erro = %v, quer o erro do pane run", err)
	}
}

func TestExecHerdrSemBinario(t *testing.T) {
	orig := lookPath
	defer func() { lookPath = orig }()
	lookPath = func(string) (string, error) { return "", errors.New("não achou") }
	t.Setenv("HERDR_BIN", "")
	t.Setenv("HERDR_BIN_PATH", "")

	if _, err := execHerdr("tab", "list"); err == nil {
		t.Fatal("sem binário do herdr deveria falhar")
	}
}
