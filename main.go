package main

import (
	_ "embed"
	"flag"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/getlantern/systray"
	"github.com/tailscale/walk"
	"golang.org/x/sys/windows"
)

//go:embed icon.ico
var iconFile []byte

var instanceHandle windows.Handle

// sessionsUI agrupa tudo que a janela de sessões precisa, para não passar
// 6+ parâmetros soltos entre main() e onReady(). nil inteiro quando
// stack == nil (NewStack falhou) ou a janela não pôde ser criada.
type sessionsUI struct {
	window     *walk.MainWindow
	tableView  *walk.TableView
	store      *SessionStore
	model      *sessionTableModel
	client     *SessionClient
	blinkPhase *bool
}

func main() {
	initLogging()

	autostart := flag.Bool("start-server", false,
		"inicia o relay e o túnel junto com o app (usado pelo autostart)")
	flag.Parse()

	if !acquireSingleInstance() {
		log.Printf("outra instância do herdr-tray já está em execução")
		return
	}

	stack, err := NewStack()
	if err != nil {
		log.Printf("montar stack: %v", err)
	}

	store := regStore{}
	notify := logNotifier{}

	// walk.InitApp() e a criacao da janela DEVEM rodar na goroutine principal,
	// antes de systray.Register: o callback onReady do systray roda numa
	// goroutine separada, e walk.InitApp() exige a goroutine principal
	// (AssertUIThread). Validado por spike nesta sessao -- ver plano
	// 2026-09-05-janela-sessoes-herdr-tray.plan.md.
	app, err := walk.InitApp()
	if err != nil {
		log.Fatalf("walk.InitApp: %v", err)
	}

	var sessions *sessionsUI
	if stack != nil {
		sessionStore := NewSessionStore()
		sessionModel := newSessionTableModel(sessionStore)
		blinkPhase := new(bool)
		window, tv, werr := newSessionsWindow(sessionModel, blinkPhase, func(paneID string) {
			sessionStore.Ack(paneID)
			app.Synchronize(sessionModel.refresh)
		})
		if werr != nil {
			log.Printf("criar janela de sessoes: %v", werr)
		} else {
			// refreshQueued coalesce multiplos onChange em um so Synchronize:
			// sem isso, o fluxo constante de agent_update do relay real
			// (varios agentes mudando de status) enfileirava um post por
			// mensagem e saturava a fila de mensagens da thread principal,
			// travando o TrackPopupMenu do systray mesmo com a janela
			// escondida (achado ao vivo em 2026-09-05, confirmado por
			// isolamento: sem o client, o menu funciona normal).
			var refreshQueued atomic.Bool
			var debugRawEvents, debugRefreshes atomic.Int64
			go func() {
				t := time.NewTicker(1 * time.Second)
				defer t.Stop()
				for range t.C {
					log.Printf("DEBUG: eventos brutos/s=%d refreshes/s=%d visible=%v",
						debugRawEvents.Swap(0), debugRefreshes.Swap(0), window.Visible())
				}
			}()
			client := NewSessionClient(stack.SessionsWSURL(), sessionStore, func() {
				debugRawEvents.Add(1)
				// So atualiza a UI se a janela estiver aberta: com ela
				// escondida (o estado normal, so a bandeja visivel), o
				// SessionStore ja fica atualizado (ApplyMessage roda antes
				// deste callback) e o proximo "Mostrar sessões" chama
				// refresh() na abertura.
				if !window.Visible() {
					return
				}
				if !refreshQueued.CompareAndSwap(false, true) {
					return // ja ha um refresh enfileirado, nao empilha outro
				}
				app.Synchronize(func() {
					start := time.Now()
					refreshQueued.Store(false)
					sessionModel.refresh()
					debugRefreshes.Add(1)
					if d := time.Since(start); d > 20*time.Millisecond {
						log.Printf("DEBUG: refresh lento: %v (rows=%d)", d, sessionModel.RowCount())
					}
				})
			})
			client.Start()
			sessions = &sessionsUI{
				window: window, tableView: tv, store: sessionStore,
				model: sessionModel, client: client, blinkPhase: blinkPhase,
			}
		}
	}

	// O disparo do autostart acontece DENTRO de onReady (após o ícone da
	// bandeja já existir), não aqui: o readyCheck do relay pode levar até
	// 45s, e chamar Start() de forma síncrona antes de systray.Run() deixava
	// o ícone sumido da bandeja por todo esse tempo, sem nenhum sinal pro
	// usuário de que o app estava vivo (achado da revisão do oracle,
	// 2026-09-05).
	//
	// unlike onReady, onExit runs in the event loop to make sure it has time to
	// finish before the process terminates -- systray.Register documenta isso.
	systray.Register(func() {
		onReady(stack, store, notify, *autostart, sessions, app)
	}, func() {
		if sessions != nil && sessions.client != nil {
			sessions.client.Stop()
		}
		onExit(stack)
		app.Exit(0)
	})

	log.Printf("chamando app.Run() -- loop unico do processo (tray + janela)")
	app.Run()
}

// initLogging redireciona o log do próprio tray para arquivo — com
// -H=windowsgui não há console, e log.Printf sem isso se perde
// silenciosamente. É o item que falta pra diagnosticar o cenário real de
// 2026-09-05 (autostart falhou sem nenhum rastro): agora as falhas de
// bootstrap (token ausente, uv não encontrado, script do relay ausente,
// segunda instância) ficam em tray.log mesmo antes de qualquer processo
// filho existir.
func initLogging() {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "herdr-tray")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "tray.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags)
}

// acquireSingleInstance cria/verifica um mutex nomeado e retorna true se
// esta é a primeira instância. O handle é mantido aberto (variável de
// pacote).
func acquireSingleInstance() bool {
	name, err := windows.UTF16PtrFromString(`Local\herdr-tray`)
	if err != nil {
		log.Printf("single instance: %v", err)
		return true
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(h)
		return false
	}
	if err != nil {
		log.Printf("single instance: %v", err)
		return true
	}
	instanceHandle = h
	return true
}
