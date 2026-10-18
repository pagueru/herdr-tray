package main

import (
	"os"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

// Ao vivo, mas sem tocar na janela do operador: o modo é aplicado numa janela
// descartável criada pelo próprio teste, e a janela real do Herdr só é LIDA.

func TestLivePhoneModeAplicaERestauraEmJanelaDescartavel(t *testing.T) {
	if os.Getenv("HERDR_TRAY_LIVE") == "" {
		t.Skip("teste ao vivo: defina HERDR_TRAY_LIVE=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	class, _ := windows.UTF16PtrFromString("STATIC")
	title, _ := windows.UTF16PtrFromString("herdr-tray teste modo celular")
	hwnd := win.CreateWindowEx(0, class, title, win.WS_OVERLAPPEDWINDOW|win.WS_VISIBLE,
		200, 150, 900, 500, 0, 0, 0, unsafe.Pointer(nil))
	if hwnd == 0 {
		t.Fatal("não consegui criar a janela descartável")
	}
	defer win.DestroyWindow(hwnd)

	var antes win.RECT
	win.GetWindowRect(hwnd, &antes)

	// Monitor sintético dentro do principal, para a janela não sair da tela.
	m := monitorArea{work: win.RECT{Left: 100, Top: 50, Right: 1900, Bottom: 950}, dpi: 96}
	var p phoneMode
	if err := p.apply(hwnd, m, 1); err != nil {
		t.Fatalf("apply: %v", err)
	}
	var cur win.RECT
	win.GetWindowRect(hwnd, &cur)
	if got, want := frameBounds(hwnd, cur), phoneFrame(m); got != want {
		t.Fatalf("moldura visível %+v, esperava %+v", got, want)
	}

	p.Disable()
	var depois win.RECT
	win.GetWindowRect(hwnd, &depois)
	if depois != antes {
		t.Fatalf("Disable não restaurou: antes %+v, depois %+v", antes, depois)
	}
	if p.on {
		t.Fatal("Disable deveria desligar o estado")
	}
}

func TestLivePhoneModeAchaAJanelaDoHerdrSemMexer(t *testing.T) {
	if os.Getenv("HERDR_TRAY_LIVE") == "" {
		t.Skip("teste ao vivo: defina HERDR_TRAY_LIVE=1")
	}
	procs, err := listProcesses()
	if err != nil {
		t.Fatalf("listProcesses: %v", err)
	}
	pids := terminalPIDsHostingHerdr(procs)
	hwnds := findWindowsByPIDs(pids)
	t.Logf("terminais com Herdr: %v, janelas: %d", pids, len(hwnds))
	if len(hwnds) == 0 {
		t.Fatal("nenhuma janela de Windows Terminal com Herdr")
	}
	var r win.RECT
	win.GetWindowRect(hwnds[0], &r)
	f := frameBounds(hwnds[0], r)
	t.Logf("janela %#x moldura=(%d,%d)-(%d,%d) %dx%d", hwnds[0], f.Left, f.Top, f.Right, f.Bottom, f.Right-f.Left, f.Bottom-f.Top)
	m, ok := pickTallestMonitor(listMonitors())
	if !ok {
		t.Fatal("nenhum monitor")
	}
	t.Logf("monitor escolhido: work=%+v dpi=%d, moldura do modo=%+v", m.work, m.dpi, phoneFrame(m))
}
