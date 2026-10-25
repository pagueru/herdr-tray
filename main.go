package main

import (
	_ "embed"
	"flag"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/getlantern/systray"
	"golang.org/x/sys/windows"
)

var instanceHandle windows.Handle

// sessionsUI agrupa o que o tray precisa saber sobre sessões: o store que
// alimenta a contagem de pendências no tooltip, o cliente que o mantém
// atualizado, a URL da web UI e o dono do processo da janela.
type sessionsUI struct {
	store   *SessionStore
	client  *SessionClient
	url     string
	spawner *sessionsSpawner
}

func main() {
	autostart := flag.Bool("start-server", false,
		"inicia o relay e o túnel junto com o app (usado pelo autostart)")
	sessionsMode := flag.Bool("sessions", false,
		"abre a janela de sessões (modo interno, usado pelo próprio tray)")
	sessionsURL := flag.String("url", "", "URL da web UI do relay (com --sessions)")
	sessionsTopmost := flag.Bool("topmost", false, "abre a janela sempre visível (com --sessions)")
	flag.Parse()
	initLogging(false)

	if *sessionsMode {
		// Modo janela: processo separado, spawnado pelo tray. ANTES do mutex
		// de instância única de propósito -- o mutex `Local\herdr-tray` é do
		// tray, e o filho o encontraria já tomado pelo pai, se declararia
		// segunda instância e sairia sem abrir nada.
		runSessionsWindow(*sessionsURL, *sessionsTopmost)
		return
	}

	if !acquireSingleInstance() {
		log.Printf("outra instância do herdr-tray já está em execução")
		return
	}
	// Só a instância principal gira o tray.log, depois do mutex e antes de
	// qualquer goroutine: o processo --sessions escreve no mesmo arquivo.
	initLogging(true)

	// Envelhece a faixa do token `cache` dos panes com a sessão ociosa (ADR-022)
	go ageCacheTokens(15*time.Second, readPaneTokens, reportCacheValue)

	stack, err := NewStack()
	if err != nil {
		log.Printf("montar stack: %v", err)
	}

	store := regStore{}
	notify := logNotifier{}

	var sessions *sessionsUI
	if stack != nil {
		exePath, exeErr := os.Executable()
		if exeErr != nil {
			log.Printf("descobrir o proprio executavel: %v", exeErr)
		} else {
			sessionStore := NewSessionStore()
			// O cliente segue rodando só para a contagem de pendências no
			// tooltip: a janela tem o WebSocket dela, dentro da página.
			client := NewSessionClient(stack.SessionsWSURL(), stack.RelayToken(), sessionStore, func() {})
			client.Start()
			sessions = &sessionsUI{
				store:   sessionStore,
				client:  client,
				url:     stack.SessionsHTTPURL(),
				spawner: &sessionsSpawner{exePath: exePath},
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
	// systray.Run no lugar de systray.Register + app.Run(): o Register
	// existia porque o walk exigia o loop de mensagens dele na goroutine
	// principal. Sem walk, o systray toca o próprio loop e o processo volta a
	// ter um dono único de thread de UI.
	log.Printf("chamando systray.Run() -- loop do tray, sem walk")
	systray.Run(func() {
		onReady(stack, store, notify, *autostart, sessions)
	}, func() {
		if sessions != nil {
			if sessions.client != nil {
				sessions.client.Stop()
			}
			if sessions.spawner != nil {
				sessions.spawner.stop()
			}
		}
		onExit(stack)
	})
}

// initLogging redireciona o log do próprio tray para arquivo — com
// -H=windowsgui não há console, e log.Printf sem isso se perde
// silenciosamente. É o item que falta pra diagnosticar o cenário real de
// 2026-09-05 (autostart falhou sem nenhum rastro): agora as falhas de
// bootstrap (token ausente, uv não encontrado, script do relay ausente,
// segunda instância) ficam em tray.log mesmo antes de qualquer processo
// filho existir.
//
// O token do relay é lido aqui, antes de qualquer goroutine, e redigido de
// toda linha gravada (TODO-022). rotate gira o arquivo antes de reabrir:
// fecha o handle próprio primeiro, porque no Windows o rename falha com
// qualquer handle aberto.
func initLogging(rotate bool) {
	home, _ := os.UserHomeDir()
	token, _ := envValue(loadRelayEnv(home), "HERDR_RELAY_TOKEN")
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "herdr-tray")

	log.SetOutput(io.Discard)
	if trayLogFile != nil {
		_ = trayLogFile.Close()
		trayLogFile = nil
	}
	var rotErr error
	if rotate {
		_, rotErr = rotateIfLarge(filepath.Join(dir, "tray.log"), logRotateLimit)
	}
	f, w, err := openTrayLog(dir, token)
	if err != nil {
		// Nunca deixar o log apontando para um arquivo fechado.
		log.SetOutput(os.Stderr)
		return
	}
	trayLogFile = f
	log.SetOutput(w)
	log.SetFlags(log.LstdFlags)
	if rotErr != nil {
		log.Printf("rotacionar tray.log: %v", rotErr)
	}
}

// trayLogFile é o handle do tray.log aberto por initLogging.
var trayLogFile *os.File

// openTrayLog abre o tray.log em append atrás do redator de token.
func openTrayLog(dir, token string) (*os.File, io.Writer, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "tray.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, err
	}
	return f, newRedactingWriter(f, token), nil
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
