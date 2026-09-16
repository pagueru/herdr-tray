package main

import (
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
