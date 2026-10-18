package main

import (
	"reflect"
	"testing"

	"github.com/tailscale/win"
)

func rect(l, t, r, b int32) win.RECT { return win.RECT{Left: l, Top: t, Right: r, Bottom: b} }

// Os dois monitores desta máquina, medidos em 2026-10-17.
var (
	monitorPrincipal = monitorArea{work: rect(0, 0, 1920, 1044), dpi: 96}
	monitorRetrato   = monitorArea{work: rect(-1080, -845, 0, 1039), dpi: 96}
)

func TestPickTallestMonitorEscolheORetrato(t *testing.T) {
	got, ok := pickTallestMonitor([]monitorArea{monitorPrincipal, monitorRetrato})
	if !ok || got != monitorRetrato {
		t.Fatalf("esperava o monitor retrato, veio %+v (ok=%v)", got, ok)
	}
}

func TestPickTallestMonitorComUmSoUsaEle(t *testing.T) {
	got, ok := pickTallestMonitor([]monitorArea{monitorPrincipal})
	if !ok || got != monitorPrincipal {
		t.Fatalf("esperava o principal, veio %+v (ok=%v)", got, ok)
	}
}

func TestPickTallestMonitorSemMonitor(t *testing.T) {
	if _, ok := pickTallestMonitor(nil); ok {
		t.Fatal("sem monitor não pode haver escolha")
	}
}

func TestPhoneFrameReproduzAJanelaAprovada(t *testing.T) {
	// Medido em 2026-10-17: moldura visível (-1080,-845)-(-531,1039).
	got := phoneFrame(monitorRetrato)
	want := rect(-1080, -845, -531, 1039)
	if got != want {
		t.Fatalf("moldura %+v, esperava %+v", got, want)
	}
}

func TestPhoneFrameNoPrincipalUsaAAlturaDele(t *testing.T) {
	got := phoneFrame(monitorPrincipal)
	want := rect(0, 0, 549, 1044)
	if got != want {
		t.Fatalf("moldura %+v, esperava %+v", got, want)
	}
}

func TestPhoneFrameEscalaALarguraPeloDPI(t *testing.T) {
	m := monitorArea{work: rect(0, 0, 2880, 1560), dpi: 144}
	if w := phoneFrame(m).Right; w != 823 {
		t.Fatalf("largura em 150%% deveria ser 823 px (549 DIP), veio %d", w)
	}
}

func TestWindowRectForFrameSomaAsBordasInvisiveis(t *testing.T) {
	// Medido em 2026-10-17: GetWindowRect (-1087,-845)-(-524,1046) para a moldura
	// (-1080,-845)-(-531,1039): 7 px de borda invisível à esquerda, direita e embaixo.
	curWindow := rect(-1087, -845, -524, 1046)
	curFrame := rect(-1080, -845, -531, 1039)
	got := windowRectForFrame(rect(0, 0, 549, 1044), curWindow, curFrame)
	want := rect(-7, 0, 556, 1051)
	if got != want {
		t.Fatalf("retângulo %+v, esperava %+v", got, want)
	}
}

func TestTerminalPIDsHostingHerdrSobeAteOWindowsTerminal(t *testing.T) {
	// Árvore medida em 2026-10-17: herdr cliente sob 3 bash sob o Windows Terminal,
	// e o server como filho do cliente.
	procs := []procEntry{
		{pid: 34068, ppid: 1, exe: "explorer.exe"},
		{pid: 31972, ppid: 34068, exe: "WindowsTerminal.exe"},
		{pid: 26580, ppid: 31972, exe: "bash.exe"},
		{pid: 31440, ppid: 26580, exe: "bash.exe"},
		{pid: 17352, ppid: 31440, exe: "bash.exe"},
		{pid: 6164, ppid: 17352, exe: "herdr.exe"},
		{pid: 30176, ppid: 6164, exe: "herdr.exe"},
		{pid: 500, ppid: 34068, exe: "WindowsTerminal.exe"}, // outro terminal, sem Herdr
	}
	got := terminalPIDsHostingHerdr(procs)
	if !reflect.DeepEqual(got, []uint32{31972}) {
		t.Fatalf("esperava só o terminal 31972, veio %v", got)
	}
}

func TestTerminalPIDsHostingHerdrSemTerminalNaCadeia(t *testing.T) {
	// Herdr chamado pelo próprio tray (CLI), sem terminal acima.
	procs := []procEntry{
		{pid: 10, ppid: 1, exe: "herdr-tray.exe"},
		{pid: 11, ppid: 10, exe: "HERDR.EXE"},
	}
	if got := terminalPIDsHostingHerdr(procs); len(got) != 0 {
		t.Fatalf("não havia terminal na cadeia, veio %v", got)
	}
}

func TestTerminalPIDsHostingHerdrNaoTravaEmCiclo(t *testing.T) {
	// PID reaproveitado pode fechar um ciclo na tabela de pais.
	procs := []procEntry{
		{pid: 20, ppid: 21, exe: "herdr.exe"},
		{pid: 21, ppid: 20, exe: "bash.exe"},
	}
	if got := terminalPIDsHostingHerdr(procs); len(got) != 0 {
		t.Fatalf("ciclo sem terminal, veio %v", got)
	}
}
