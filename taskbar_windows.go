package main

import (
	"fmt"
	"log"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

// Overlay de pendências no botão da janela de sessões na barra de tarefas, via
// ITaskbarList3::SetOverlayIcon.
//
// O overlay é aplicado pelo processo do TRAY, em cima do HWND da janela que
// vive em OUTRO processo (o modo --sessions) -- mesmo caminho já medido para o
// "Sempre visível", que aplica SetWindowPos no HWND de fora. Cross-process não
// é documentado como suportado para o SetOverlayIcon: se a barra não desenhar,
// o plano B é o processo da janela passar a rodar o SessionClient dele e
// aplicar no próprio HWND (ver o plano de 2026-09-16).
//
// A interface e o CLSID vêm do `tailscale/win`, que já é dependência do projeto
// e já traz `ITaskbarList3` com `SetOverlayIcon` -- e o IID dele é o correto.
// Um vtable à mão com o IID escrito de memória deu `E_NOINTERFACE` em produção
// em 2026-09-16 (o `..9e9f8a5eea84` que circula por aí não é o que o objeto
// expõe; os dois forks Go concordam em `..9e9f8a5eefaf`).
//
// COM é por THREAD e o runtime do Go migra goroutine de thread quando quer:
// por isso existe uma goroutine dedicada, travada com LockOSThread, dona da
// interface. As chamadas saem do loop de eventos por canal, com semântica de
// "último estado ganha" -- o ticker de 5s nunca bloqueia esperando a barra.

// procCreateIconFromResourceEx: o `tailscale/win` não expõe esta (o resto do
// caminho de ícone já é da lib).
var procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")

var procGetShellWindow = user32.NewProc("GetShellWindow")

const (
	iconResourceVer300 = 0x00030000
	hrFalse            = 0x1
	hrChangedMode      = 0x80010106 // RPC_E_CHANGED_MODE: COM já iniciado em outro modelo
)

// overlayRequest é o estado desejado, calculado no loop de eventos (dono da
// varredura de janela) e aplicado pela goroutine de COM.
type overlayRequest struct {
	hwnd  win.HWND
	att   Attention
	shell uint32 // PID do Explorer: muda quando ele reinicia e o botão é recriado
}

type taskbarOverlay struct {
	mu     sync.Mutex
	latest overlayRequest
	novo   bool
	// sinal acorda a goroutine de COM; capacidade 1, repetição descartada.
	sinal chan struct{}
	// aplicado é a chave do que já está na barra -- evita reaplicar o mesmo a
	// cada tique. Vive na goroutine de COM, sem mutex.
	aplicado string
}

func newTaskbarOverlay() *taskbarOverlay {
	t := &taskbarOverlay{sinal: make(chan struct{}, 1)}
	go t.run()
	return t
}

// Request registra o estado desejado e acorda a goroutine de COM. Nunca
// bloqueia: se já houver um pedido pendente, ele é substituído (isto é estado,
// não fila).
func (t *taskbarOverlay) Request(r overlayRequest) {
	t.mu.Lock()
	t.latest, t.novo = r, true
	t.mu.Unlock()
	select {
	case t.sinal <- struct{}{}:
	default:
	}
}

func (t *taskbarOverlay) take() (overlayRequest, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.latest, t.novo
	t.novo = false
	return r, ok
}

func (t *taskbarOverlay) run() {
	// COM é por thread: sem travar esta goroutine, uma chamada poderia cair
	// numa thread nunca inicializada.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if hr := uint32(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)); hr != 0 && hr != hrFalse && hr != hrChangedMode {
		log.Printf("badge: CoInitializeEx hr=0x%x -- overlay desligado", hr)
		return
	}

	var p unsafe.Pointer
	if hr := uint32(win.CoCreateInstance(&win.CLSID_TaskbarList, nil, win.CLSCTX_INPROC_SERVER, &win.IID_ITaskbarList3, &p)); hr != 0 || p == nil {
		log.Printf("badge: CoCreateInstance(TaskbarList) hr=0x%x -- overlay desligado", hr)
		return
	}
	list := (*win.ITaskbarList3)(p)
	if hr := uint32(hrInit(list)); hr != 0 {
		log.Printf("badge: HrInit hr=0x%x -- overlay desligado", hr)
		return
	}

	for range t.sinal {
		r, ok := t.take()
		if !ok {
			continue
		}
		t.aplicar(list, r)
	}
}

// hrInit chama ITaskbarList::HrInit, obrigatório antes de usar o objeto. A
// `tailscale/win` declara o método no vtable mas não o embrulha: o campo
// `LpVtbl.HrInit` é o PONTEIRO da função (o slot já desreferenciado) -- passar o
// ENDEREÇO do slot, como na primeira versão, salta para dentro dos dados do
// vtable e derruba o processo com access violation.
func hrInit(list *win.ITaskbarList3) win.HRESULT {
	fn := list.LpVtbl.HrInit
	r, _, _ := syscall.Syscall(fn, 1, uintptr(unsafe.Pointer(list)), 0, 0)
	return win.HRESULT(r)
}

func (t *taskbarOverlay) aplicar(list *win.ITaskbarList3, r overlayRequest) {
	chave := fmt.Sprintf("%d|%d|%s|%d", r.hwnd, r.att.Total(), r.att.Worst(), r.shell)
	if chave == t.aplicado {
		return
	}
	// Sem janela aberta não há botão para pintar; a chave fica limpa para a
	// próxima janela não herdar "já aplicado".
	if r.hwnd == 0 {
		t.aplicado = ""
		return
	}

	// O texto do hover vai junto: é o caminho nativo de TEXTO da barra, e onde o
	// número cabe por extenso (o overlay desenhado só lê bem até 9). Sem
	// pendência volta a ser o título da janela.
	texto := thumbnailTooltipText(r.att)
	hrTip := setThumbnailTooltip(list, r.hwnd, texto)

	if r.att.Total() <= 0 {
		if hr := uint32(list.SetOverlayIcon(r.hwnd, 0, nil)); hr != 0 {
			log.Printf("badge: limpar overlay hr=0x%x hwnd=%d", hr, r.hwnd)
			return
		}
		t.aplicado = chave
		log.Printf("badge: overlay limpo (0 pendências) hwnd=%d tooltip_hr=0x%x", r.hwnd, hrTip)
		return
	}

	png := overlayPNG(r.att)
	hicon := createIconFromResource(png)
	if hicon == 0 {
		// Não marca como aplicado: o tique seguinte tenta de novo (o HWND pode
		// existir ~200ms antes da janela estar pronta -- ERR-20260910-001).
		log.Printf("badge: CreateIconFromResourceEx recusou o overlay (%d bytes)", len(png))
		return
	}
	desc, _ := windows.UTF16PtrFromString(attentionDetail(r.att))
	hr := uint32(list.SetOverlayIcon(r.hwnd, hicon, desc))
	// A Shell copia o ícone: destruir aqui evita vazar HICON a cada mudança.
	destroyIcon(hicon)
	if hr != 0 {
		log.Printf("badge: SetOverlayIcon hr=0x%x hwnd=%d (cross-process pode não ser suportado)", hr, r.hwnd)
		return
	}
	t.aplicado = chave
	log.Printf("badge: %d pendência(s) (%s) no overlay hwnd=%d tooltip=%q tooltip_hr=0x%x", r.att.Total(), r.att.Worst(), r.hwnd, texto, hrTip)
}

// setThumbnailTooltip chama ITaskbarList3::SetThumbnailTooltip -- o texto que
// aparece ao pousar o mouse no botão da janela na barra. A `tailscale/win` não
// embrulha este método (como não embrulha o HrInit): o campo do vtable é o
// PONTEIRO da função, não o endereço do slot.
func setThumbnailTooltip(list *win.ITaskbarList3, hwnd win.HWND, texto string) uint32 {
	desc, err := windows.UTF16PtrFromString(texto)
	if err != nil {
		return 0x80070057 // E_INVALIDARG
	}
	fn := list.LpVtbl.SetThumbnailTooltip
	r, _, _ := syscall.Syscall(fn, 3, uintptr(unsafe.Pointer(list)), uintptr(hwnd), uintptr(unsafe.Pointer(desc)))
	return uint32(r)
}

// flashWindow pisca o botão da janela na barra até ela vir para a frente
// (FLASHW_TIMERNOFG): é o "presta atenção" nativo, que para sozinho quando o
// operador abre a janela. Sem estado -- some depois.
func flashWindow(hwnd win.HWND) {
	if hwnd == 0 {
		return
	}
	info := win.FLASHWINFO{
		CbSize: uint32(unsafe.Sizeof(win.FLASHWINFO{})),
		Hwnd:   hwnd,
		Flags:  win.FLASHW_ALL | win.FLASHW_TIMERNOFG,
	}
	win.FlashWindowEx(&info)
}

// createIconFromResource monta o HICON a partir dos bytes de uma entrada PNG
// (o mesmo formato que o LoadImage do ícone aceita hoje). Devolve 0 quando o
// Windows recusa.
func createIconFromResource(dados []byte) win.HICON {
	if len(dados) == 0 {
		return 0
	}
	h, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&dados[0])),
		uintptr(len(dados)),
		1, // fIcon
		iconResourceVer300,
		0, 0,
		0, // LR_DEFAULTCOLOR
	)
	return win.HICON(h)
}

func destroyIcon(h win.HICON) {
	if h != 0 {
		win.DestroyIcon(h)
	}
}

// loadImageIcon carrega um .ico de arquivo como HICON -- exatamente o caminho
// que o systray usa em SetIcon. Existe aqui para o teste provar que o Windows
// aceita o ICO que geramos: no build -H=windowsgui, uma recusa do LoadImage
// dentro do systray é silenciosa (ele mantém o ícone anterior e loga em stderr,
// que não existe).
func loadImageIcon(caminho string) win.HICON {
	path, err := windows.UTF16PtrFromString(caminho)
	if err != nil {
		return 0
	}
	h := win.LoadImage(0, path, win.IMAGE_ICON, 0, 0, win.LR_LOADFROMFILE|win.LR_DEFAULTSIZE)
	return win.HICON(h)
}

// shellWindowPID é o PID do Explorer. Reiniciar o Explorer recria os botões da
// barra (e o overlay some junto); o PID na chave de aplicação é o que faz o
// tray reaplicar sem depender de mudança na contagem. O tray não pode receber
// `TaskbarButtonCreated`: essa mensagem vai para o HWND da JANELA, que é de
// outro processo.
func shellWindowPID() uint32 {
	hwnd, _, _ := procGetShellWindow.Call()
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	win.GetWindowThreadProcessId(win.HWND(hwnd), &pid)
	return pid
}
