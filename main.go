package main

import (
	_ "embed"
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/getlantern/systray"
	"golang.org/x/sys/windows"
)

//go:embed icon.ico
var iconFile []byte

var instanceHandle windows.Handle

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

	// O disparo do autostart acontece DENTRO de onReady (após o ícone da
	// bandeja já existir), não aqui: o readyCheck do relay pode levar até
	// 45s, e chamar Start() de forma síncrona antes de systray.Run() deixava
	// o ícone sumido da bandeja por todo esse tempo, sem nenhum sinal pro
	// usuário de que o app estava vivo (achado da revisão do oracle,
	// 2026-09-05).
	systray.Run(func() { onReady(stack, store, notify, *autostart) }, func() { onExit(stack) })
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
