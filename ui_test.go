package main

import (
	"errors"
	"strings"
	"testing"
)

// Primeiro teste deste arquivo: tooltipText é pura e decide o único texto que o
// operador vê ao pousar o mouse no ícone da bandeja -- e é onde a contagem de
// pendências aparece por extenso, complementando o badge desenhado.
func TestTooltipText(t *testing.T) {
	casos := []struct {
		nome   string
		status string
		broken bool
		att    Attention
		want   string
	}{
		{
			nome:   "sem pendencia",
			status: "relay no ar",
			want:   "herdr-remote: relay no ar",
		},
		{
			nome:   "so bloqueado",
			status: "relay no ar",
			att:    Attention{Blocked: 2},
			want:   "herdr-remote: relay no ar · 2 bloqueado(s)",
		},
		{
			nome:   "so done nao visto",
			status: "relay no ar",
			att:    Attention{Unseen: 1},
			want:   "herdr-remote: relay no ar · 1 concluído(s) sem ver",
		},
		{
			nome:   "os dois",
			status: "relay no ar",
			att:    Attention{Blocked: 1, Unseen: 3},
			want:   "herdr-remote: relay no ar · 1 bloqueado(s) · 3 concluído(s) sem ver",
		},
		{
			nome:   "autostart quebrado junto das pendencias",
			status: "relay parado",
			broken: true,
			att:    Attention{Blocked: 1},
			want:   "herdr-remote: relay parado · autostart quebrado (caminho não encontrado) · 1 bloqueado(s)",
		},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got := tooltipText(c.status, c.broken, c.att)
			if got != c.want {
				t.Fatalf("tooltipText() =\n  %q\nwant\n  %q", got, c.want)
			}
			// Regressão de forma: o texto antigo dizia "pendência(s)" para o
			// que era só blocked, e ficaria mentindo agora que a conta inclui
			// o done não visto.
			if strings.Contains(got, "pendência") {
				t.Errorf("tooltip ainda usa o rótulo antigo %q", got)
			}
		})
	}
}

// O tooltip do botão da barra é o caminho nativo de TEXTO: mantém o título da
// janela (o que o Windows mostraria) e acrescenta o detalhe por extenso -- é
// onde o número cabe mesmo quando o badge desenhado não lê (10 ou mais).
func TestThumbnailTooltipText(t *testing.T) {
	if got := thumbnailTooltipText(Attention{}); got != sessionsWindowTitle {
		t.Fatalf("sem pendência = %q, want o título da janela %q", got, sessionsWindowTitle)
	}
	got := thumbnailTooltipText(Attention{Blocked: 1, Unseen: 3})
	want := sessionsWindowTitle + " · 1 bloqueado(s) · 3 concluído(s) sem ver"
	if got != want {
		t.Fatalf("com pendências = %q, want %q", got, want)
	}
	if so := thumbnailTooltipText(Attention{Unseen: 2}); !strings.Contains(so, "2 concluído(s) sem ver") {
		t.Fatalf("só done não visto = %q", so)
	}
}

// O pisca é do botão da janela e serve para a CHEGADA de um bloqueio: não no
// boot (o que já estava bloqueado não é novidade), não a cada tique, e não
// quando um bloqueio apenas troca por outro.
func TestBlockedTrackerPiscaSoNaChegada(t *testing.T) {
	b := &blockedTracker{}
	if novos := b.novos([]string{"w1:p1"}); len(novos) != 0 {
		t.Fatalf("primeira rodada (boot) não deveria piscar: %v", novos)
	}
	if novos := b.novos([]string{"w1:p1"}); len(novos) != 0 {
		t.Fatalf("mesmo bloqueio de novo não deveria piscar: %v", novos)
	}
	if novos := b.novos([]string{"w1:p1", "w1:p2"}); len(novos) != 1 || novos[0] != "w1:p2" {
		t.Fatalf("bloqueio novo deveria piscar uma vez: %v", novos)
	}
	if novos := b.novos([]string{"w1:p2"}); len(novos) != 0 {
		t.Fatalf("troca de bloqueio (p1 saiu, p2 ficou) não deveria piscar: %v", novos)
	}
	// Saiu e voltou: é chegada de novo.
	b.novos([]string{})
	if novos := b.novos([]string{"w1:p2"}); len(novos) != 1 {
		t.Fatalf("bloqueio que voltou deveria piscar: %v", novos)
	}
}

func TestSetPhoneModeIdempotent(t *testing.T) {
	enables, disables := 0, 0
	enable := func() error { enables++; return nil }
	disable := func() { disables++ }

	if on, err := setPhoneMode(true, true, enable, disable); !on || err != nil || enables != 0 || disables != 0 {
		t.Fatalf("ligar já ligado mexeu na janela: on=%v err=%v enable=%d disable=%d", on, err, enables, disables)
	}
	if on, _ := setPhoneMode(false, false, enable, disable); on || enables != 0 || disables != 0 {
		t.Fatalf("desligar já desligado mexeu na janela: on=%v enable=%d disable=%d", on, enables, disables)
	}
	if on, _ := setPhoneMode(true, false, enable, disable); !on || enables != 1 {
		t.Fatalf("ligar não chamou enable: on=%v enable=%d", on, enables)
	}
	if on, _ := setPhoneMode(false, true, enable, disable); on || disables != 1 {
		t.Fatalf("desligar não chamou disable: on=%v disable=%d", on, disables)
	}
	fail := func() error { return errors.New("sem janela") }
	if on, err := setPhoneMode(true, false, fail, disable); on || err == nil {
		t.Fatalf("erro do enable deveria devolver on=false e o erro: on=%v err=%v", on, err)
	}
}
