package main

import (
	"log"
	"unsafe"

	"github.com/tailscale/win"
)

// Barra de título própria na janela de sessões: a nativa sai e o header que a
// página do relay já desenha passa a ser a barra única, com drag e os botões
// de janela injetados pelo override (ADR-014). Mesmo padrão do `agent-inbox`
// (`decorations: false` + titlebar em HTML), feito à mão porque o
// `jchv/go-webview2` não expõe estilo de janela -- só o HWND, via Window().

// captionlessStyle devolve o estilo de janela sem a barra de título nativa.
//
// WS_CAPTION sai (é ele que desenha a barra); WS_THICKFRAME entra ou fica,
// porque é o único resize que sobra depois disso -- sem ele a janela ficaria
// sem barra E sem como redimensionar. WS_MINIMIZEBOX/WS_MAXIMIZEBOX
// permanecem: mesmo sem botões nativos, é o que faz ShowWindow(SW_MINIMIZE) e
// a maximização se comportarem como janela normal.
//
// Função pura para ser testável sem GUI: SetWindowLongPtr real exige HWND
// vivo.
func captionlessStyle(style uint32) uint32 {
	style &= ^uint32(win.WS_CAPTION)
	style |= uint32(win.WS_THICKFRAME | win.WS_MINIMIZEBOX | win.WS_MAXIMIZEBOX)
	return style
}

// removeNativeTitleBar aplica captionlessStyle no HWND.
//
// SWP_FRAMECHANGED é obrigatório: sem ele o Windows não recalcula a área
// non-client e a barra continua desenhada até o próximo resize, dando a
// impressão de que a chamada não funcionou.
func removeNativeTitleBar(hwnd win.HWND) {
	style := uint32(win.GetWindowLongPtr(hwnd, win.GWL_STYLE))
	win.SetWindowLongPtr(hwnd, win.GWL_STYLE, uintptr(captionlessStyle(style)))
	setWindowPosFn(hwnd, 0, 0, 0, 0, 0,
		win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
}

// applyDarkTitleBar pinta a moldura de escuro. Continua valendo mesmo sem
// caption: é o que a borda de resize e a sombra usam, e é o fallback visual se
// o override não instalar e a barra nativa permanecer.
func applyDarkTitleBar(hwnd win.HWND) {
	on := int32(1)
	dwmSet(hwnd, win.DWMWA_USE_IMMERSIVE_DARK_MODE, unsafe.Pointer(&on), uint32(unsafe.Sizeof(on)))
	// COLORREF é 0x00BBGGRR, não RGB: 0x1b1b1b vira 0x1b1b1b invertido por
	// canal (aqui é cinza, então dá no mesmo, mas a ordem importa se a cor
	// deixar de ser neutra).
	frame := uint32(0x001b1b1b)
	dwmSet(hwnd, win.DWMWA_BORDER_COLOR, unsafe.Pointer(&frame), uint32(unsafe.Sizeof(frame)))
	caption := uint32(0x00121212)
	dwmSet(hwnd, win.DWMWA_CAPTION_COLOR, unsafe.Pointer(&caption), uint32(unsafe.Sizeof(caption)))
}

// dwmSet não trata falha como erro fatal: os atributos de cor de moldura só
// existem no Windows 11, e num Windows 10 a chamada devolve E_INVALIDARG sem
// que isso impeça a janela de funcionar.
func dwmSet(hwnd win.HWND, attr win.DWMWINDOWATTRIBUTE, val unsafe.Pointer, size uint32) {
	if hr := win.DwmSetWindowAttribute(hwnd, attr, val, size); hr != 0 {
		log.Printf("dwm attr %d: hr=0x%x (ignorado)", attr, uint32(hr))
	}
}

// startWindowDrag move a janela sem barra nativa.
//
// É o truque padrão para titlebar em HTML: solta a captura do mouse que o
// webview pegou no mousedown e finge que o clique caiu na caption, deixando o
// Windows tocar o loop de arraste dele -- com snap de borda e tudo. Fazer na
// mão (WM_MOUSEMOVE + MoveWindow) daria arraste travado e sem snap.
func startWindowDrag(hwnd win.HWND) {
	win.ReleaseCapture()
	win.SendMessage(hwnd, win.WM_NCLBUTTONDOWN, uintptr(win.HTCAPTION), 0)
}

func minimizeWindow(hwnd win.HWND) {
	win.ShowWindow(hwnd, win.SW_MINIMIZE)
}

// toggleMaximizeWindow replica o duplo-clique na barra nativa, que se perde
// junto com ela.
func toggleMaximizeWindow(hwnd win.HWND) {
	if win.IsZoomed(hwnd) {
		win.ShowWindow(hwnd, win.SW_RESTORE)
		return
	}
	win.ShowWindow(hwnd, win.SW_MAXIMIZE)
}
