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
func onReady(stack *Stack, store AutostartStore, notify Notifier, autoStart bool) {
	systray.SetIcon(iconFile)
	systray.SetTitle("herdr-remote")

	mStart := systray.AddMenuItem("Iniciar relay + túnel", "Sobe o relay e o túnel do herdr-remote")
	mStop := systray.AddMenuItem("Parar relay + túnel", "Derruba o relay e o túnel")
	systray.AddSeparator()
	mAutostart := systray.AddMenuItemCheckbox("Iniciar com o Windows", "", store.IsEnabled())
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

	if stack == nil {
		mStart.Disable()
		mStop.Disable()
		systray.SetTooltip("herdr-remote: configuração inválida (ver tray.log)")
	} else {
		refreshUI(stack, mStart, mStop, brokenCache)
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
			case <-ticker.C:
				// só reaplica o estado abaixo (RefreshRelay + supervisão + tooltip)
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
			if stack != nil && !busy {
				stack.RefreshRelay()
				stack.ReapOrphanedTunnel()
				refreshUI(stack, mStart, mStop, brokenCache)
			}
		}
	}()
}

// refreshUI atualiza tooltip e habilita/desabilita Start/Stop conforme o
// estado do Stack, e sinaliza autostart quebrado via `broken` (calculado
// fora, não a cada chamada — ver comentário de brokenCache em onReady).
func refreshUI(stack *Stack, mStart, mStop *systray.MenuItem, broken bool) {
	tooltip := "herdr-remote: " + stack.StatusText()
	if broken {
		tooltip += " · autostart quebrado (caminho não encontrado)"
	}
	systray.SetTooltip(tooltip)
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
