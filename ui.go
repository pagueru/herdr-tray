package main

import (
	"fmt"
	"log"
	"time"

	"github.com/getlantern/systray"
)

// Notifier emite avisos ao usuário (borda testável).
type Notifier interface {
	Notify(title, message string)
}

// logNotifier registra notificações no log (systray v1.2.2 não tem nativa).
type logNotifier struct{}

func (logNotifier) Notify(title, message string) {
	log.Printf("%s: %s", title, message)
}

// opDone chega pelo canal `opResult` quando um Start()/Stop() disparado em
// goroutine própria termina — ver comentário de `busy` em onReady.
type opDone struct {
	action string // "iniciar" | "parar"
	err    error
}

// onReady monta o menu da bandeja e dispara o loop de eventos. stack pode
// ser nil quando NewStack falhou (ex.: HERDR_RELAY_TOKEN ausente) — nesse
// caso os botões de start/stop ficam desabilitados e o tooltip aponta o
// problema (ver tray.log para detalhe). autoStart dispara o Start()
// automático (flag -start-server do autostart) depois que o ícone já
// existe — nunca antes de systray.Run(), que é o que deixava o ícone
// sumido da bandeja por até 49s no boot.
func onReady(stack *Stack, store AutostartStore, notify Notifier, autoStart bool, sessions *sessionsUI) {
	systray.SetIcon(iconFile)
	systray.SetTitle("herdr-remote")

	mStart := systray.AddMenuItem("Iniciar relay + túnel", "Sobe o relay e o túnel do herdr-remote")
	mStop := systray.AddMenuItem("Parar relay + túnel", "Derruba o relay e o túnel")
	systray.AddSeparator()
	mAutostart := systray.AddMenuItemCheckbox("Iniciar com o Windows", "", store.IsEnabled())
	var mShowSessions *systray.MenuItem
	var mAlwaysOnTop *systray.MenuItem
	if sessions != nil {
		systray.AddSeparator()
		mShowSessions = systray.AddMenuItem("Mostrar sessões", "Abre a janela de sessões ativas")
		mAlwaysOnTop = systray.AddMenuItemCheckbox("Sempre visível (topo)", "", true)
	}
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Sair", "Encerra o app e derruba relay/túnel")

	// busy e opResult só são tocados dentro da goroutine do loop de eventos
	// abaixo (inclusive o disparo inicial do autostart, que escreve `busy`
	// ANTES de `go func(){...}()` — o Go memory model garante que isso
	// acontece-antes do início da goroutine, então não há race mesmo sem
	// mutex: nenhuma outra goroutine lê/escreve `busy`).
	busy := false
	opResult := make(chan opDone, 1)
	// brokenCache evita rodar `reg query` a cada tick de 5s do ticker: é
	// recalculado só na montagem do menu e depois de toggleAutostart, não a
	// cada refreshUI (achado ao vivo em 2026-09-05: reg.exe sem HideWindow
	// rodando a cada 5s piscava uma janela de console na tela do usuário —
	// a raiz foi corrigida em hiddenCommand, mas rodar reg.exe pra sempre a
	// cada 5s continuava sendo desperdício sem necessidade).
	brokenCache := store.IsBroken()

	startAsync := func(label string, action func() error) {
		busy = true
		systray.SetTooltip(fmt.Sprintf("herdr-remote: %s…", label))
		mStart.Disable()
		mStop.Disable()
		go func() {
			opResult <- opDone{action: label, err: action()}
		}()
	}

	att := func() Attention {
		if sessions == nil {
			return Attention{}
		}
		return sessions.store.Attention()
	}

	// Badge de pendências: número desenhado no ícone da bandeja (o Windows não
	// tem badge nativo lá) e overlay no botão da janela na barra de tarefas.
	//
	// lastBadge guarda o par já aplicado: o ticker roda a cada 5s, e reescrever
	// o mesmo ícone só gastaria arquivo temporário e HICON do systray à toa. O
	// overlay tem cache próprio, do lado da goroutine de COM.
	var lastBadge string
	overlay := newTaskbarOverlay()
	applyBadge := func(a Attention) {
		chave := fmt.Sprintf("%d|%s", a.Total(), a.Worst())
		if chave != lastBadge {
			systray.SetIcon(badgeICO(a))
			lastBadge = chave
			log.Printf("badge: %d pendência(s) (%s) na bandeja", a.Total(), a.Worst())
		}
		if sessions == nil {
			return
		}
		// A varredura de janela é do loop de eventos (window_find.go documenta
		// uma varredura por vez); quem aplica o overlay é a goroutine de COM.
		overlay.Request(overlayRequest{
			hwnd:  sessions.spawner.windowHWND(),
			att:   a,
			shell: shellWindowPID(),
		})
	}

	if stack == nil {
		mStart.Disable()
		mStop.Disable()
		systray.SetTooltip("herdr-remote: configuração inválida (ver tray.log)")
	} else {
		refreshUI(stack, mStart, mStop, brokenCache, att())
		applyBadge(att())
		if autoStart && !stack.IsRunning() {
			startAsync("iniciando", stack.Start)
		}
	}

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-mStart.ClickedCh:
				if stack == nil {
					notify.Notify("herdr-tray", "Stack não disponível: revise HERDR_RELAY_TOKEN/config.env")
					continue
				}
				if busy {
					continue
				}
				startAsync("iniciando", stack.Start)
				continue // o estado dos botões já foi definido por startAsync
			case <-mStop.ClickedCh:
				if stack == nil || busy {
					continue
				}
				startAsync("parando", stack.Stop)
				continue
			case res := <-opResult:
				busy = false
				if res.err != nil {
					notify.Notify("herdr-tray", fmt.Sprintf("Falha ao %s: %v", res.action, res.err))
				}
			case <-mAutostart.ClickedCh:
				toggleAutostart(mAutostart, store)
				brokenCache = store.IsBroken()
			case <-safeClickedCh(mShowSessions):
				if err := sessions.spawner.Show(sessions.url, mAlwaysOnTop.Checked()); err != nil {
					notify.Notify("herdr-tray", err.Error())
				}
				continue
			case <-safeClickedCh(mAlwaysOnTop):
				// Aplica na janela ABERTA e não só na próxima abertura:
				// SetWindowPos atravessa processos, então o tray alcança o
				// HWND do processo da janela sem precisar de IPC. Sem janela
				// aberta, SetTopmost é inócuo e o valor vale para a próxima.
				if mAlwaysOnTop.Checked() {
					mAlwaysOnTop.Uncheck()
				} else {
					mAlwaysOnTop.Check()
				}
				sessions.spawner.SetTopmost(mAlwaysOnTop.Checked())
				continue
			case <-ticker.C:
				// só reaplica o estado abaixo (RefreshRelay + supervisão + tooltip)
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
			if stack != nil && !busy {
				stack.RefreshRelay()
				stack.ReapOrphanedTunnel()
				refreshUI(stack, mStart, mStop, brokenCache, att())
			}
			// Fora do bloco acima de propósito: o badge não depende do relay nem
			// do túnel estarem no ar, só da contagem que o SessionClient mantém.
			applyBadge(att())
		}
	}()

}

// tooltipText decide o texto do tooltip do tray -- é o que refreshUI usa no
// tick, e o que o ticker de blink reportava antes. NÃO é o único escritor do
// tooltip: startAsync ("iniciando…") e o ramo de configuração inválida em
// onReady escrevem direto, de propósito -- são estados transitórios que não
// passam pelo estado do Stack.
func tooltipText(statusText string, broken bool, att Attention) string {
	tooltip := "herdr-remote: " + statusText
	if broken {
		tooltip += " · autostart quebrado (caminho não encontrado)"
	}
	switch {
	case att.Total() == 0:
	case att.Blocked > 0 && att.Unseen > 0:
		tooltip += fmt.Sprintf(" · %d bloqueado(s) · %d concluído(s) sem ver", att.Blocked, att.Unseen)
	case att.Blocked > 0:
		tooltip += fmt.Sprintf(" · %d bloqueado(s)", att.Blocked)
	default:
		tooltip += fmt.Sprintf(" · %d concluído(s) sem ver", att.Unseen)
	}
	return tooltip
}

// refreshUI atualiza tooltip e habilita/desabilita Start/Stop conforme o
// estado do Stack, e sinaliza autostart quebrado via `broken` (calculado
// fora, não a cada chamada — ver comentário de brokenCache em onReady).
func refreshUI(stack *Stack, mStart, mStop *systray.MenuItem, broken bool, att Attention) {
	systray.SetTooltip(tooltipText(stack.StatusText(), broken, att))
	if stack.IsRunning() {
		mStart.Disable()
		mStop.Enable()
	} else {
		mStart.Enable()
		mStop.Disable()
	}
}

// toggleAutostart alterna o autostart apenas se o comando reg tiver sucesso.
func toggleAutostart(item *systray.MenuItem, store AutostartStore) {
	if item.Checked() {
		if err := store.Disable(); err != nil {
			log.Printf("desabilitar autostart: %v", err)
			return
		}
		item.Uncheck()
		return
	}
	if err := store.Enable(); err != nil {
		log.Printf("habilitar autostart: %v", err)
		return
	}
	item.Check()
}

// onExit derruba relay+túnel ao sair do app pelo menu "Sair". NÃO dispara
// se o processo do tray for morto por fora (ex. Task Manager) — limitação
// conhecida, documentada no README (herdada do opencode-tray).
func onExit(stack *Stack) {
	if stack != nil {
		_ = stack.Stop()
	}
}

// safeClickedCh devolve o canal de clique do item, ou nil se o item for nil
// (stack==nil ou a janela de sessões não pôde ser criada desabilita a
// janela de sessões) -- um select num canal nil nunca dispara, então o case
// correspondente fica inerte sem checar nil toda vez.
func safeClickedCh(item *systray.MenuItem) chan struct{} {
	if item == nil {
		return nil
	}
	return item.ClickedCh
}
