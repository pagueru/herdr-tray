package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tailscale/win"
)

// Regressão do E_NOINTERFACE medido em produção em 2026-09-16: um vtable à mão
// com o IID escrito de memória criava a interface e falhava no tray, que só
// loga e desliga o overlay. Aqui o caminho real (CLSID + IID + HrInit) tem de
// funcionar ponta a ponta.
func TestTaskbarListComCriaEInicializa(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if hr := uint32(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)); hr != 0 && hr != hrFalse && hr != hrChangedMode {
		t.Fatalf("CoInitializeEx hr=0x%x", hr)
	}
	var p unsafe.Pointer
	if hr := uint32(win.CoCreateInstance(&win.CLSID_TaskbarList, nil, win.CLSCTX_INPROC_SERVER, &win.IID_ITaskbarList3, &p)); hr != 0 || p == nil {
		t.Fatalf("CoCreateInstance(ITaskbarList3) hr=0x%x -- o overlay não apareceria na barra", hr)
	}
	if hr := uint32(hrInit((*win.ITaskbarList3)(p))); hr != 0 {
		t.Fatalf("HrInit hr=0x%x", hr)
	}
	if shellWindowPID() == 0 {
		t.Fatal("shellWindowPID = 0: sem o PID do Explorer o overlay não reaplicaria depois de um restart dele")
	}
}

// O systray não reporta falha do LoadImage: se o .ico for recusado ele mantém o
// ícone anterior e loga em stderr via golog -- que não existe num build
// `-H=windowsgui`. Ou seja, um ICO inválido vira um badge que simplesmente
// nunca aparece, sem nenhum sinal no tray.log. Estes dois testes são o que
// prova que o Windows aceita os bytes que geramos, pelo MESMO caminho que o
// systray usa (LoadImage de arquivo) e pelo caminho do overlay
// (CreateIconFromResourceEx).
func TestWindowsLoadsGeneratedTrayIcon(t *testing.T) {
	for _, caso := range []struct {
		nome string
		att  Attention
	}{
		{"bloqueado", Attention{Blocked: 3}},
		{"done nao visto", Attention{Unseen: 7}},
		{"mais de nove", Attention{Blocked: 42}},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			caminho := filepath.Join(t.TempDir(), "badge.ico")
			if err := os.WriteFile(caminho, badgeICO(caso.att), 0o600); err != nil {
				t.Fatal(err)
			}
			h := loadImageIcon(caminho)
			if h == 0 {
				t.Fatal("LoadImage recusou o ICO gerado -- o badge não apareceria na bandeja")
			}
			destroyIcon(h)
		})
	}
}

func TestWindowsCreatesOverlayIconFromPNG(t *testing.T) {
	h := createIconFromResource(overlayPNG(Attention{Blocked: 2}))
	if h == 0 {
		t.Fatal("CreateIconFromResourceEx recusou o PNG do overlay")
	}
	destroyIcon(h)
}
