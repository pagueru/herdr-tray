package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	webview2 "github.com/jchv/go-webview2"
	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

// Dimensões iniciais da janela. Sem auto-resize por número de sessões (o
// layout web rola sozinho), o que remove o SetHeightPixels que existia na
// janela nativa.
const (
	sessionsWindowWidth  = 1000
	sessionsWindowHeight = 620
)

// sessionsArgs monta a linha de comando do processo da janela. O tray chama
// o PRÓPRIO executável com estes argumentos: é o mesmo binário em outro
// modo, não um segundo exe pra deployar.
func sessionsArgs(url string, topmost bool) []string {
	args := []string{"--sessions", "--url", url}
	if topmost {
		args = append(args, "--topmost")
	}
	return args
}

// newSessionsCmd é sobrescrevível em teste. Deliberadamente SEM
// SysProcAttr/HideWindow -- ver comentário em Show().
var newSessionsCmd = func(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}

// setWindowPosFn é indireção para teste: SetWindowPos real exige HWND de
// janela viva, não testável sem GUI.
var setWindowPosFn = win.SetWindowPos

// setTopmostHWND liga/desliga o always-on-top. SWP_NOACTIVATE é obrigatório:
// sem ela, SetWindowPos ativa a janela e rouba foreground a cada aplicação
// (uma das duas causas do ERR-20260905-003).
func setTopmostHWND(hwnd win.HWND, topmost bool) {
	pos := win.HWND_NOTOPMOST
	if topmost {
		pos = win.HWND_TOPMOST
	}
	setWindowPosFn(hwnd, pos, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE)
}

// acquireSessionsInstance impede duas janelas de sessões abertas ao mesmo
// tempo. Mutex PRÓPRIO, distinto do `Local\herdr-tray` do tray: o processo
// da janela é filho do tray e pegaria o mutex do pai, achando que é uma
// segunda instância do tray e saindo na hora.
var sessionsInstanceHandle windows.Handle

func acquireSessionsInstance() bool {
	name, err := windows.UTF16PtrFromString(`Local\herdr-tray-sessions`)
	if err != nil {
		log.Printf("single instance da janela: %v", err)
		return true
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(h)
		return false
	}
	if err != nil {
		log.Printf("single instance da janela: %v", err)
		return true
	}
	sessionsInstanceHandle = h
	return true
}

// sessionsSpawner é o dono do ciclo de vida do processo da janela, do lado
// do tray.
type sessionsSpawner struct {
	exePath string
	cmd     *exec.Cmd
	// done é fechado pela goroutine de Wait quando o processo sai. É assim
	// que o tray sabe que a janela foi fechada: no Windows,
	// os.Process.Signal(0) NÃO funciona como teste de vida (só os.Kill é
	// suportado), e ler cmd.ProcessState sem Wait é corrida.
	done chan struct{}
}

// Show abre a janela de sessões. Se o processo anterior ainda está vivo, não
// faz nada: a janela já está na tela (e topmost, quando ligada). Limitação
// conhecida e aceita -- não traz a janela para frente, porque fazer isso
// exigiria SetForegroundWindow de outro processo, sujeito às regras de
// foreground do Windows, para um ganho pequeno.
func (s *sessionsSpawner) Show(url string, topmost bool) error {
	if s.alive() {
		return nil
	}
	// NÃO usar newCmd aqui: a medição de 2026-09-09 que concluiu "o
	// ShowWindow(SW_SHOW) do go-webview2 sempre vence o wShowWindow do
	// STARTUPINFO" estava incompleta. A regra real do Windows é que o
	// STARTUPINFO só sobrescreve a PRIMEIRA chamada de ShowWindow do processo,
	// não necessariamente a da nossa janela -- se uma janela interna do
	// processo (ex. a do IME, criada automaticamente) fizer essa primeira
	// chamada antes da nossa, a nossa passa ilesa; se não, o SW_HIDE do
	// STARTUPINFO vence e a janela fica presa invisível para sempre (achado ao
	// vivo em 2026-09-10, ERR pendente: duas reproduções via tray real, zero
	// via spawn sem HideWindow). O binário é `-H=windowsgui`: não existe
	// console para esconder, então HideWindow/CREATE_NO_WINDOW não compram
	// nada aqui e só correm o risco. newSessionsCmd fica sem SysProcAttr de
	// propósito.
	cmd := newSessionsCmd(s.exePath, sessionsArgs(url, topmost)...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("abrir janela de sessoes: %w", err)
	}
	done := make(chan struct{})
	s.cmd, s.done = cmd, done
	// Wait é obrigatório mesmo sem interesse no código de saída: sem ele o
	// processo fica zumbi e nunca se sabe que a janela fechou.
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	return nil
}

func (s *sessionsSpawner) alive() bool {
	if s.cmd == nil || s.done == nil {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// stop derruba a janela junto com o tray, em onExit. Sem isso, "Sair" no
// menu deixaria a janela de sessões órfã na tela.
func (s *sessionsSpawner) stop() {
	if !s.alive() {
		return
	}
	if err := s.cmd.Process.Kill(); err != nil {
		log.Printf("encerrar janela de sessoes: %v", err)
	}
}

// runSessionsWindow é o modo --sessions: abre a janela WebView2 na web UI do
// relay, injeta o override e bloqueia até a janela fechar. Roda em PROCESSO
// SEPARADO do tray, e é isso que elimina a classe de bug do
// ERR-20260905-003: o message loop do WebView2 e o do systray nunca dividem
// a mesma thread, e fechar a janela não pode derrubar o tray.
func runSessionsWindow(url string, topmost bool) {
	if !acquireSessionsInstance() {
		log.Printf("janela de sessoes ja esta aberta")
		return
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug: sessionsDebug(),
		// DataPath fixo mantém o localStorage da página entre execuções --
		// é onde o modo do toggle (herdr_dsk_mode) e as preferências da
		// própria UI do relay ficam guardados. Sem isso, cada abertura
		// começaria em branco.
		DataPath:  sessionsDataPath(),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  sessionsWindowTitle,
			Width:  sessionsWindowWidth,
			Height: sessionsWindowHeight,
			Center: true,
		},
	})
	if w == nil {
		log.Printf("criar webview: runtime WebView2 ausente?")
		return
	}
	defer w.Destroy()

	hwnd := win.HWND(uintptr(w.Window()))
	bindWindowChrome(w, hwnd)
	bindPaneTokens(w)
	applyDarkTitleBar(hwnd)

	// Init roda antes de qualquer script do documento e persiste por
	// navegação/reload -- é o AddScriptToExecuteOnDocumentCreated do
	// CoreWebView2. O override espera as funções da página aparecerem (ver
	// waitFor em web/desktop.js).
	w.Init(overrideScript())

	if topmost {
		setTopmostHWND(hwnd, true)
	}

	w.Navigate(url)
	w.Run()
}

// bindWindowChrome expõe ao JS o que a barra de título própria precisa.
//
// A remoção da barra nativa NÃO acontece aqui: quem dispara é o
// `winChromeReady` que o override chama depois de ter injetado os controles e
// o handler de drag. Se o script não rodar (upstream mudou o header, CSP,
// erro de JS), a barra nativa fica -- em vez de uma janela sem barra e sem
// botão de fechar.
func bindWindowChrome(w webview2.WebView, hwnd win.HWND) {
	// Dispatch põe a chamada na thread de UI: os binds rodam na thread do
	// WebView2, e mexer no estilo/posição da janela de fora dela é corrida.
	bind := func(name string, fn func()) {
		if err := w.Bind(name, func() { w.Dispatch(fn) }); err != nil {
			log.Printf("bind %s: %v", name, err)
		}
	}
	bind("winDrag", func() { startWindowDrag(hwnd) })

	// Canal de diagnóstico do override: sem console acessível de fora do
	// WebView2, é o único jeito de saber se um handler do JS disparou.
	if err := w.Bind("winLog", func(msg string) { log.Printf("[dsk] %s", msg) }); err != nil {
		log.Printf("bind winLog: %v", err)
	}
	bind("winMinimize", func() { minimizeWindow(hwnd) })
	bind("winToggleMaximize", func() { toggleMaximizeWindow(hwnd) })
	bind("winClose", func() { w.Terminate() })
	bind("winChromeReady", func() { removeNativeTitleBar(hwnd) })

	// Sem Dispatch: é leitura, e o JS espera o valor de retorno.
	if err := w.Bind("winIsMaximized", func() bool { return win.IsZoomed(hwnd) }); err != nil {
		log.Printf("bind winIsMaximized: %v", err)
	}
}

// bindPaneTokens expõe os tokens de metadado dos panes (coluna Cache). O
// relay não repassa esse campo, então a janela lê do Herdr local; o poll de
// 5 s acompanha o ticker da coluna Tempo e custa ~12 ms por leitura.
func bindPaneTokens(w webview2.WebView) {
	cache := &paneTokensCache{}
	go cache.refreshEvery(5*time.Second, readPaneTokens)
	if err := w.Bind("herdrPaneTokens", cache.Get); err != nil {
		log.Printf("bind herdrPaneTokens: %v", err)
	}
}

// sessionsDataPath é o perfil do WebView2, ao lado do log do tray.
func sessionsDataPath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "herdr-tray", "webview")
}

// sessionsDebug liga o devtools da janela quando HERDR_TRAY_DEBUG está
// setada -- o caminho para inspecionar o override sem Chrome externo.
func sessionsDebug() bool {
	return os.Getenv("HERDR_TRAY_DEBUG") != ""
}
