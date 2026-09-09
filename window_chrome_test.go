package main

import (
	"testing"

	"github.com/tailscale/win"
)

func TestCaptionlessStyleRemoveCaptionEMantemResize(t *testing.T) {
	// Estilo típico de uma janela criada pelo go-webview2.
	style := uint32(win.WS_OVERLAPPEDWINDOW | win.WS_VISIBLE)

	got := captionlessStyle(style)

	if got&win.WS_CAPTION != 0 {
		t.Error("WS_CAPTION deveria sair: é ele que desenha a barra de título nativa")
	}
	// WS_THICKFRAME é o que mantém o resize pela borda depois de a barra sair.
	// Sem ele a janela fica com tamanho fixo, e não há barra para arrastar.
	if got&win.WS_THICKFRAME == 0 {
		t.Error("WS_THICKFRAME deveria permanecer: sem ele não há resize pela borda")
	}
	// WS_MINIMIZEBOX precisa sobreviver: sem ele ShowWindow(SW_MINIMIZE) não
	// anima nem restaura direito, e o botão de minimizar do header fica torto.
	if got&win.WS_MINIMIZEBOX == 0 {
		t.Error("WS_MINIMIZEBOX deveria permanecer")
	}
	if got&win.WS_VISIBLE == 0 {
		t.Error("bits não relacionados à caption devem passar intactos (WS_VISIBLE)")
	}
}

func TestCaptionlessStyleEhIdempotente(t *testing.T) {
	style := uint32(win.WS_OVERLAPPEDWINDOW | win.WS_VISIBLE)
	once := captionlessStyle(style)
	twice := captionlessStyle(once)
	if once != twice {
		t.Errorf("aplicar duas vezes deveria dar o mesmo estilo: %#x vs %#x", once, twice)
	}
}

func TestCaptionlessStyleAdicionaThickframeQuandoAusente(t *testing.T) {
	// Janela sem borda de resize: a função tem de ADICIONAR o thickframe, ou a
	// janela fica sem barra E sem resize.
	style := uint32(win.WS_POPUP | win.WS_CAPTION)
	got := captionlessStyle(style)
	if got&win.WS_THICKFRAME == 0 {
		t.Error("WS_THICKFRAME deveria ser adicionado quando ausente")
	}
	if got&win.WS_CAPTION != 0 {
		t.Error("WS_CAPTION deveria sair")
	}
}
