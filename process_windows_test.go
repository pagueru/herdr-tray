package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"
)

// TestKillTreeIgnoresErrorWhenProcessGone: achado ao vivo em 2026-09-05
// (tray.log: "Falha ao parando: exit status 255") — taskkill falha quando o
// PID já não existe mais no momento do kill (race entre Stop() checar o cmd
// e o processo morrer sozinho), mas o estado desejado (processo parado) já
// tinha sido alcançado. Isso não deveria virar notificação de erro.
func TestKillTreeIgnoresErrorWhenProcessGone(t *testing.T) {
	orig := newCmd
	defer func() { newCmd = orig }()
	newCmd = func(name string, args ...string) *exec.Cmd {
		switch name {
		case "taskkill":
			return exec.Command("cmd", "/c", "exit 128")
		case "powershell":
			return exec.Command("cmd", "/c", "echo.") // CommandLine vazio: processo não encontrado
		}
		return orig(name, args...)
	}
	r := osCommandRunner{}
	if err := r.KillTree(99999); err != nil {
		t.Fatalf("KillTree não deveria propagar erro quando o processo já não existe: %v", err)
	}
}

func TestKillTreePropagatesRealError(t *testing.T) {
	orig := newCmd
	defer func() { newCmd = orig }()
	newCmd = func(name string, args ...string) *exec.Cmd {
		switch name {
		case "taskkill":
			return exec.Command("cmd", "/c", "exit 1")
		case "powershell":
			return exec.Command("cmd", "/c", "echo SomeCommandLine")
		}
		return orig(name, args...)
	}
	r := osCommandRunner{}
	if err := r.KillTree(12345); err == nil {
		t.Fatal("KillTree deveria propagar erro quando o processo ainda existe")
	}
}

// TestNewCmdHidesWindow é o guardrail contra a classe de bug que reincidiu
// duas vezes no mesmo dia (2026-09-05): reg.exe via ticker de 5s, depois
// taskkill via Stop() — ambos sem HideWindow, piscando console. Os outros
// testes deste pacote sobrescrevem `newCmd` com stubs próprios (não passam
// por este código), então só este teste garante que o valor DEFAULT da var
// de pacote esconde a janela.
func TestNewCmdHidesWindow(t *testing.T) {
	cmd := newCmd("cmd", "/c", "exit 0")
	if cmd.SysProcAttr == nil {
		t.Fatal("newCmd deveria sempre setar SysProcAttr")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("newCmd deveria sempre esconder a janela (HideWindow)")
	}
	if cmd.SysProcAttr.CreationFlags&0x08000000 == 0 {
		t.Fatal("newCmd deveria sempre usar CREATE_NO_WINDOW")
	}
}

func TestPortOpenTrue(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if !portOpen("127.0.0.1", port) {
		t.Fatalf("portOpen(127.0.0.1, %d) deveria ser true com listener ativo", port)
	}
}

func TestPortOpenFalse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	time.Sleep(50 * time.Millisecond)
	if portOpen("127.0.0.1", port) {
		t.Fatalf("portOpen(127.0.0.1, %d) deveria ser false com porta livre", port)
	}
}

func TestDialHost(t *testing.T) {
	cases := map[string]string{"": "127.0.0.1", "0.0.0.0": "127.0.0.1", "192.168.1.185": "192.168.1.185"}
	for in, want := range cases {
		if got := dialHost(in); got != want {
			t.Fatalf("dialHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPidOnPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if pidOnPort(port) == 0 {
		t.Fatalf("pidOnPort(%d) deveria retornar um PID, retornou 0", port)
	}
}

func TestIsProcessMatching(t *testing.T) {
	cmd := exec.Command("ping", "127.0.0.1", "-n", "10")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	time.Sleep(300 * time.Millisecond)
	if !isProcessMatching(cmd.Process.Pid, "ping") {
		t.Fatalf("isProcessMatching deveria casar 'ping' na commandline do PID %d", cmd.Process.Pid)
	}
	if isProcessMatching(cmd.Process.Pid, "algo-que-nao-existe-nesta-linha") {
		t.Fatal("não deveria casar substring ausente")
	}
}

func TestWaitHTTPReadySuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	if !waitHTTPReady(srv.URL, 2*time.Second) {
		t.Fatal("waitHTTPReady deveria ser true para servidor respondendo 200")
	}
}

func TestWaitHTTPReadyTimeout(t *testing.T) {
	if waitHTTPReady("http://127.0.0.1:1", 500*time.Millisecond) {
		t.Fatal("waitHTTPReady deveria ser false para endereço que não responde")
	}
}
