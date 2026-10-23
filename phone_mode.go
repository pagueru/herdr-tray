package main

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"unsafe"

	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

// Modo celular: o mirror do herdr-remote mostra a grade do pane exatamente como
// ela está no Windows (`herdr pane read` + `white-space: pre`), sem tamanho
// próprio por cliente. A única forma de o celular receber uma grade estreita e
// alta é a janela do Windows Terminal que hospeda o Herdr SER estreita e alta.
// Ligar o modo guarda a posição da janela e a deixa com a largura aprovada pelo
// operador e a altura útil inteira do monitor mais alto; desligar devolve a
// janela ao que era (TODO-037 do projeto herdr no Ledger).

// phoneFrameWidthDIP é a largura da moldura VISÍVEL aprovada pelo operador em
// 2026-10-22, medida pela moldura do DWM a 96 DPI (618 px; os 549 px de
// 2026-10-17 deixavam o texto estreito no celular). Em DIP para manter as colunas num
// monitor com escala diferente: o Windows Terminal escala a fonte pelo DPI.
const phoneFrameWidthDIP = 618

// terminalExe é o processo que hospeda o cliente Herdr nesta máquina.
const terminalExe = "windowsterminal.exe"

// maxParentDepth limita a subida na árvore de processos (ciclo de PID
// reaproveitado não pode travar o loop do tray).
const maxParentDepth = 16

type monitorArea struct {
	work win.RECT // área útil, sem a barra de tarefas
	dpi  uint32
}

// pickTallestMonitor escolhe o monitor de área útil mais alta. Empate fica com
// o primeiro da enumeração.
func pickTallestMonitor(ms []monitorArea) (monitorArea, bool) {
	if len(ms) == 0 {
		return monitorArea{}, false
	}
	best := ms[0]
	for _, m := range ms[1:] {
		if m.work.Bottom-m.work.Top > best.work.Bottom-best.work.Top {
			best = m
		}
	}
	return best, true
}

// phoneFrame é a moldura visível do modo: encostada no topo à esquerda da área
// útil, com a largura aprovada e a altura útil inteira.
func phoneFrame(m monitorArea) win.RECT {
	dpi := m.dpi
	if dpi == 0 {
		dpi = 96
	}
	w := int32(phoneFrameWidthDIP * dpi / 96)
	return win.RECT{Left: m.work.Left, Top: m.work.Top, Right: m.work.Left + w, Bottom: m.work.Bottom}
}

// windowRectForFrame converte a moldura visível desejada no retângulo que o
// SetWindowPos espera, somando as bordas invisíveis de redimensionamento que o
// GetWindowRect inclui e o DWM não desenha (7 px medidos aqui).
func windowRectForFrame(target, curWindow, curFrame win.RECT) win.RECT {
	return win.RECT{
		Left:   target.Left - (curFrame.Left - curWindow.Left),
		Top:    target.Top - (curFrame.Top - curWindow.Top),
		Right:  target.Right + (curWindow.Right - curFrame.Right),
		Bottom: target.Bottom + (curWindow.Bottom - curFrame.Bottom),
	}
}

type procEntry struct {
	pid, ppid uint32
	exe       string
}

// terminalPIDsHostingHerdr devolve, sem repetição e na ordem em que aparecem,
// os PIDs de Windows Terminal que têm um herdr.exe em algum ponto abaixo.
// Subir pela árvore é a identidade confiável: o título da janela é o do shell
// (`RAPHAEL-PC: ~`), não o do Herdr.
func terminalPIDsHostingHerdr(procs []procEntry) []uint32 {
	byPID := make(map[uint32]procEntry, len(procs))
	for _, p := range procs {
		byPID[p.pid] = p
	}
	var out []uint32
	seen := map[uint32]bool{}
	for _, p := range procs {
		if !strings.EqualFold(p.exe, "herdr.exe") {
			continue
		}
		cur := p
		for range maxParentDepth {
			parent, ok := byPID[cur.ppid]
			if !ok || parent.pid == cur.pid {
				break
			}
			if strings.EqualFold(parent.exe, terminalExe) {
				if !seen[parent.pid] {
					seen[parent.pid] = true
					out = append(out, parent.pid)
				}
				break
			}
			cur = parent
		}
	}
	return out
}

// listProcesses tira a foto da tabela de processos pelo Toolhelp, sem
// processo auxiliar (nada de janela de console piscando).
func listProcesses() ([]procEntry, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []procEntry
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		out = append(out, procEntry{pid: e.ProcessID, ppid: e.ParentProcessID, exe: windows.UTF16ToString(e.ExeFile[:])})
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return out, nil
}

var (
	procIsWindow            = user32.NewProc("IsWindow")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetDpiForMonitor    = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	enumMonitorsProc        = windows.NewCallback(enumMonitorsCallback)
	enumPIDWindowsProc      = windows.NewCallback(enumPIDWindowsCallback)
)

// Como em window_find.go: uma varredura por vez, na thread do loop de eventos.
var (
	currentMonitors   *[]monitorArea
	currentPIDWindows *pidWindowsEnum
)

func enumMonitorsCallback(hmon win.HMONITOR, _ uintptr, _ uintptr, _ uintptr) uintptr {
	if currentMonitors == nil {
		return 0
	}
	mi := win.MONITORINFO{CbSize: uint32(unsafe.Sizeof(win.MONITORINFO{}))}
	if !win.GetMonitorInfo(hmon, &mi) {
		return 1
	}
	var dpiX, dpiY uint32
	if r, _, _ := procGetDpiForMonitor.Call(uintptr(hmon), 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY))); r != 0 {
		dpiX = 96 // MDT_EFFECTIVE_DPI indisponível: assume 100%
	}
	*currentMonitors = append(*currentMonitors, monitorArea{work: mi.RcWork, dpi: dpiX})
	return 1
}

func listMonitors() []monitorArea {
	var ms []monitorArea
	currentMonitors = &ms
	defer func() { currentMonitors = nil }()
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, enumMonitorsProc, 0)
	return ms
}

type pidWindowsEnum struct {
	pids  map[uint32]bool
	found []win.HWND
}

func enumPIDWindowsCallback(hwnd win.HWND, _ uintptr) uintptr {
	if currentPIDWindows == nil {
		return 0
	}
	if !win.IsWindowVisible(hwnd) || win.GetWindowTextLength(hwnd) == 0 {
		return 1 // descarta IME/MSCTFIME e janelas auxiliares sem título
	}
	var pid uint32
	win.GetWindowThreadProcessId(hwnd, &pid)
	if currentPIDWindows.pids[pid] {
		currentPIDWindows.found = append(currentPIDWindows.found, hwnd)
	}
	return 1
}

// findWindowsByPIDs devolve as janelas visíveis com título dos processos dados,
// em ordem de Z (a mais recente em uso primeiro, que é a ordem do EnumWindows).
func findWindowsByPIDs(pids []uint32) []win.HWND {
	st := &pidWindowsEnum{pids: map[uint32]bool{}}
	for _, p := range pids {
		st.pids[p] = true
	}
	currentPIDWindows = st
	defer func() { currentPIDWindows = nil }()
	_, _, _ = procEnumWindows.Call(enumPIDWindowsProc, 0)
	return st.found
}

// frameBounds é a moldura visível segundo o DWM; sem ela, usa o retângulo
// inteiro (bordas invisíveis viram zero).
func frameBounds(hwnd win.HWND, fallback win.RECT) win.RECT {
	var r win.RECT
	if hr := win.DwmGetWindowAttribute(hwnd, win.DWMWA_EXTENDED_FRAME_BOUNDS, unsafe.Pointer(&r), uint32(unsafe.Sizeof(r))); hr != 0 {
		return fallback
	}
	return r
}

// fitFrame posiciona a janela para que a moldura visível seja target. Duas
// passadas: se a janela trocou de monitor com DPI diferente, as bordas
// invisíveis mudam de tamanho depois da primeira.
func fitFrame(hwnd win.HWND, target win.RECT) win.RECT {
	var frame win.RECT
	for range 2 {
		var cur win.RECT
		win.GetWindowRect(hwnd, &cur)
		frame = frameBounds(hwnd, cur)
		if frame == target {
			break
		}
		r := windowRectForFrame(target, cur, frame)
		setWindowPosFn(hwnd, 0, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
		win.GetWindowRect(hwnd, &cur)
		frame = frameBounds(hwnd, cur)
	}
	return frame
}

// phoneMode guarda a janela alterada e o posicionamento anterior. Só o loop de
// eventos do tray toca nele.
type phoneMode struct {
	hwnd  win.HWND
	saved win.WINDOWPLACEMENT
	on    bool
}

// Enable acha a janela do Herdr e aplica o modo.
func (p *phoneMode) Enable() error {
	procs, err := listProcesses()
	if err != nil {
		return fmt.Errorf("listar processos: %w", err)
	}
	pids := terminalPIDsHostingHerdr(procs)
	if len(pids) == 0 {
		return errors.New("nenhum Windows Terminal com Herdr aberto")
	}
	hwnds := findWindowsByPIDs(pids)
	if len(hwnds) == 0 {
		return errors.New("janela do Windows Terminal com Herdr não encontrada")
	}
	m, ok := pickTallestMonitor(listMonitors())
	if !ok {
		return errors.New("nenhum monitor encontrado")
	}
	hwnd := hwnds[0]
	return p.apply(hwnd, m, len(hwnds))
}

func (p *phoneMode) apply(hwnd win.HWND, m monitorArea, candidates int) error {
	saved := win.WINDOWPLACEMENT{Length: uint32(unsafe.Sizeof(win.WINDOWPLACEMENT{}))}
	if !win.GetWindowPlacement(hwnd, &saved) {
		return errors.New("não consegui ler a posição atual da janela")
	}
	// Maximizada ou minimizada, o SetWindowPos não vale até restaurar.
	if win.IsZoomed(hwnd) || win.IsIconic(hwnd) {
		win.ShowWindow(hwnd, win.SW_RESTORE)
	}
	target := phoneFrame(m)
	got := fitFrame(hwnd, target)
	p.hwnd, p.saved, p.on = hwnd, saved, true
	log.Printf("modo celular: ligado hwnd=%#x (%d candidata(s)) moldura=(%d,%d)-(%d,%d) pedida=(%d,%d)-(%d,%d)",
		hwnd, candidates, got.Left, got.Top, got.Right, got.Bottom, target.Left, target.Top, target.Right, target.Bottom)
	return nil
}

// Disable devolve a janela ao posicionamento guardado. Janela fechada nesse
// meio-tempo só limpa o estado.
func (p *phoneMode) Disable() {
	if !p.on {
		return
	}
	if r, _, _ := procIsWindow.Call(uintptr(p.hwnd)); r != 0 {
		win.SetWindowPlacement(p.hwnd, &p.saved)
		log.Printf("modo celular: desligado, janela %#x restaurada", p.hwnd)
	} else {
		log.Printf("modo celular: desligado, janela %#x já não existe", p.hwnd)
	}
	p.hwnd, p.on = 0, false
}
