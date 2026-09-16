# herdr-tray

App de bandeja do Windows (Go) que inicia e para o relay + túnel do `herdr-remote`.

## Uso

1. Rode `herdr-tray.exe`. O ícone aparece na bandeja.
2. Menu: "Iniciar relay + túnel" sobe o relay (`uv run herdr_relay.py`) e, se configurado, o túnel cloudflared; "Parar relay + túnel" derruba os dois na ordem inversa.
3. "Iniciar com o Windows": registra o app no autostart (`HKCU\...\Run`) e remove a entrada legada `herdr-remote-relay`, se existir.
4. "Mostrar sessões": abre a janela de sessões, um WebView2 sobre a web UI que o próprio relay serve, num PROCESSO SEPARADO (o mesmo exe com `--sessions`). "Sempre visível (topo)" age na janela já aberta e também define como a próxima abre.

## Flags

- `-start-server`: inicia relay+túnel junto com o app (usado pelo autostart).
- `--sessions --url <URL> [--topmost]`: modo janela de sessões. Interno — o tray se chama assim; não é para uso manual, exceto para depurar (ver abaixo).

## Janela de sessões

Não é UI nativa: é a web UI que o relay do `herdr-remote` já serve, carregada num WebView2 e adaptada por um override próprio (`web/desktop.css` + `web/desktop.js`, embutidos no binário via `go:embed`). O override redefine `agentCard` da página para render em linha de tabela (Pane/Agent/Status/HH:MM/Título), injeta uma folha de estilo e envolve `render` para alimentar o cronômetro de status; nada no repositório do `herdr-remote` é tocado, então `git pull` do upstream nunca conflita. Se o override estourar (upstream mudou um campo ou uma função), ele cai no card original em vez de esvaziar a lista.

### Colunas

As colunas são DADOS, não markup: `web/columns.js` tem um descritor por coluna (`{key, label, width, visible, cell}`), e dele saem tanto as células quanto o `grid-template-columns` (via a custom property `--dsk-cols`, que o cabeçalho e as linhas compartilham — é o que garante alinhamento sem repetir número em dois lugares).

- **Redimensionar:** arraste a alça na borda direita de cada coluna do cabeçalho. Duplo clique na alça devolve a largura padrão. A largura persiste em `localStorage` (`herdr_dsk_cols`).
- **Ocultar/mostrar e restaurar padrão:** clique direito no cabeçalho.
- **Colunas disponíveis e desligadas por default:** Projeto, cwd (mostra o basename, com o caminho completo no tooltip), Host e Tab. Os campos já vinham do relay e não eram usados.
- **Adicionar uma coluna nova:** um item no array `DEFS` de `web/columns.js`, com `visible: false`. Nada mais precisa mudar.
- `dot` e chevron são `fixed: true`: não aparecem no menu, porque são afordância da linha e não informação.
- Durante o arraste, só a custom property é reescrita; `render()` é chamado uma vez no `mouseup`. Reescrever a lista a cada pixel derrubaria a seleção.
- Larguras default calibradas pelo conteúdo real em mono 12px (`~:w6:p4` cabe em 52, `working` em 52, `16:57` em 38): as folgas anteriores custavam ~100px que pertencem ao título.
- O modelo é testado por `web/columns.test.mjs` (node), e o `go test` roda essa suíte via `TestColumnsJS` — não deixe o arquivo de teste Go com nome terminando em `_js_test.go`: `js` é um GOOS válido e o Go ignora o arquivo silenciosamente no Windows.

- As colunas são Pane, harness, status, HORA da última mudança de status e QUANTO TEMPO nesse status (`agora`, `12m`, `3h05`, `2d`), derivado de `last_active_at`. A duração é atualizada por um ticker de 15s que reescreve só o texto das células, nunca chamando `render()` — re-renderizar a lista jogaria fora a seleção e o estado aberto/fechado da seção Recent.
- **`done` → `idle` não reinicia o cronômetro.** O relay carimba `active_at` em QUALQUER mudança de status, então abrir a sessão (o Herdr marca a tab como vista e rebaixa `done` para `idle`) zerava o Tempo no instante em que ele passava a importar. O override guarda por pane o instante do `done` e devolve ele enquanto o status for `idle` (`track`/`anchoredTs` em `web/columns.js`, alimentados pelo wrap de `render` em `web/desktop.js`), e o MESMO instante vale para Tempo e Hora. Qualquer outra transição (working, blocked, um `done` novo) reancora. O mapa persiste em `localStorage` (`herdr_dsk_carry`), podado por pane ausente do snapshot e por idade máxima de 48h, para sobreviver a fechar e reabrir a janela.
- `Ctrl+Shift+D` ou o botão no header alterna entre o layout de desktop e o original. A escolha fica no `localStorage` da página (`herdr_dsk_mode`).

### Barra de título própria

A barra de título nativa é removida e o header que a página já desenha passa a ser a barra única (ganho de ~30px e uma barra em vez de duas), com os controles de janela injetados na quina — mesmo padrão do `agent-inbox`. Detalhes que importam:

- A remoção da barra nativa (`WS_CAPTION`) só acontece DEPOIS de o override injetar os controles e o handler de drag, via o bind `winChromeReady`. Se o script não rodar (upstream mudou o header, erro de JS), a barra nativa fica: nunca uma janela sem barra e sem botão de fechar.
- `WS_THICKFRAME` é mantido, então o resize pela borda continua funcionando. Duplo clique no header maximiza/restaura, reposto no JS porque some junto com a barra.
- Arrastar usa `winDrag` → `ReleaseCapture()` + `SendMessage(WM_NCLBUTTONDOWN, HTCAPTION)`, e não o `app-region: drag` do CSS, que não é confiável no WebView2 (o `agent-inbox` precisou do mesmo fallback).
- O CSS dos controles vive em `web/chrome.css`, folha SEPARADA do `web/desktop.css`: o toggle desktop/mobile desliga o `<style>` do layout, e os controles não podem ir junto.
- `winLog(msg)` é um bind de diagnóstico: escreve em `tray.log` com prefixo `[dsk]`. É o único jeito de ver o que o override fez sem devtools.
- "Sempre visível (topo)" alcança a janela já aberta apesar de ela viver em outro processo: `SetWindowPos` atravessa processos, então o tray só precisa achar o HWND (varredura por PID do processo filho, em `window_find.go`) e aplicar. Sem janela aberta a chamada é inócua e o valor vale para a próxima abertura.
- A busca é por PID e não por título ou classe de propósito: `FindWindow` com o título real (`herdr — sessões`, com em dash) devolveu 0, e só achou quando recebeu classe `webview` E título juntos — comportamento que não se explicou; além disso a classe `webview` é genérica de qualquer app feito com `go-webview2`. O PID do filho é a única identidade confiável.
- Cuidado ao escrever teste em cima dessa janela: o HWND existe ~200ms ANTES de o processo terminar de se montar, então "achei a janela" não é "a janela está pronta". Ver `TestLiveTopmostAlternaNaJanelaAberta`, que usa o topmost pedido na linha de comando como sinal de prontidão. Esse teste é o único caminho para verificar o "Sempre visível" sem clicar no menu do tray; roda com `HERDR_TRAY_LIVE=1`, `HERDR_TRAY_LIVE_URL` e `HERDR_TRAY_LIVE_EXE`.
- O que se perdeu junto com a barra nativa: o menu de snap layouts do Win11 (hover no botão maximizar) e o menu de sistema no clique direito da barra. Recuperá-los exigiria `WM_NCCALCSIZE`, que precisa subclassar o WndProc do `go-webview2` (avaliado e descartado no ADR-014).
- `HERDR_TRAY_DEBUG=1` abre a janela com o devtools do WebView2 — o caminho para inspecionar o override sem Chrome externo.
- Mexer no CSS/JS exige rebuild: os arquivos são embutidos no exe, não lidos do disco.
- Perfil do WebView2 em `%LOCALAPPDATA%\herdr-tray\webview` (é o que faz o `localStorage` sobreviver entre aberturas).

## Badge de pendências

Quantos agentes estão esperando o operador — `blocked` mais `done` que ninguém abriu ainda (as seções *Needs you* e *Ready · unseen* da janela) — aparece em dois lugares, em **vermelho `#B20101` com o número branco**, sem contorno. A cor não distingue mais bloqueado de concluído-sem-visto (escolha do operador em 2026-09-16): quem distingue é o dot da janela e o texto dos tooltips (`2 bloqueado(s) · 1 concluído(s) sem ver`).

- **Ícone da bandeja.** O Windows não tem badge nativo na bandeja, então o número é DESENHADO: `badge_icon.go` reduz a arte de `winres/icon-256.png` com um box filter próprio (o mesmo que gera os quadros do ícone do exe), desenha a bolha no canto inferior direito (11px de diâmetro no ícone de 16px, sem contorno) com uma fonte 3x5 na mão; a arte base é recortada na caixa do canal alfa (`trimTransparent`), porque o PNG traz margem transparente que na bandeja vira quase 1px de cada lado e serializa um ICO com entradas PNG em 16/20/24/32/48 (a bandeja pede a métrica de sistema, que escala com o DPI). Sem pendência é a MESMA arte sem a bolha (mesmo caminho de código): o ícone não muda de tamanho quando o primeiro pendente chega. Não existe mais `icon.ico` — o ícone da bandeja é gerado por `badgeICO` nos dois estados, e o do exe (barra, Alt+Tab, atalho) vem do `resource.syso`, regerado a partir da mesma arte recortada. Acima de 9 vira `9+`, o que limita as variantes a 11 e o churn de arquivo temporário do systray. O ícone só é reescrito quando o par `(total, cor)` muda, no tique de 5s.
- **Botão da janela na barra de tarefas.** Overlay via `ITaskbarList3::SetOverlayIcon` (interface e CLSID vindos do `tailscale/win` — um vtable próprio com o IID escrito de memória deu `E_NOINTERFACE` em produção), aplicado pelo processo do TRAY no HWND da janela, que vive em outro processo. Cross-process **funciona** (medido ao vivo em 2026-09-16: o botão desenha a bolha mesmo o HWND sendo de outro processo), apesar de não ser documentado. Só a bolha é desenhada (o overlay vai por cima do ícone do botão). Reaplica quando a contagem muda, quando a janela é reaberta e quando o Explorer reinicia (o PID dele entra na chave — a mensagem `TaskbarButtonCreated` vai para o HWND da janela, então o tray nunca a recebe). O `HICON` é destruído logo após a chamada (a Shell copia o ícone); falha não entra no cache, então o tique seguinte tenta de novo (o HWND existe ~200ms antes de a janela estar pronta).
- **Tooltip nativo do botão (texto por extenso).** `ITaskbarList3::SetThumbnailTooltip` escreve o hover do botão da barra: `herdr — sessões · 1 bloqueado(s) · 3 concluído(s) sem ver`. É o caminho nativo de TEXTO da barra e resolve o limite do badge desenhado (que só lê bem até 9). Sem pendência, o texto volta a ser só o título da janela. Mesma função (`attentionDetail`) alimenta este tooltip e o da bandeja, para não divergirem.
- **Pisca na chegada de um bloqueio** (`FlashWindowEx`, `FLASHW_ALL|FLASHW_TIMERNOFG`): o overlay mostra o número, o pisca faz olhar, e ele para sozinho quando a janela vem para a frente. Dispara na CHEGADA de um `blocked` novo — não no boot (o que já estava bloqueado não é novidade), não a cada tique, e não quando um bloqueio apenas troca por outro (`blockedTracker` compara ids, não o número). Sem janela aberta não há botão para piscar.
- **Limite de legibilidade:** o overlay tem 16x16 e o ícone da bandeja, 16px em DPI 100% — um dígito lê bem e `9+` fica apertado (o tooltip do botão cobre esse caso por extenso). E o ícone pode estar no flyout de overflow da bandeja do Windows 11: aí o badge sai de vista (o tooltip continua certo).
- **Por que a bolha da bandeja e o overlay da barra não caem no mesmo pixel:** a da bandeja é desenhada por nós DENTRO do bitmap do ícone, encostando no canto dele (parece pendurada embaixo); o overlay é um ícone separado que o SHELL posiciona e escala sobre o botão, ancorado na caixa do botão — que é maior que o ícone — então ele cai um pouco mais para dentro (parece mais em cima). Mesmo canto nos dois, caixas diferentes: no segundo caso quem manda é o shell.
- **Ver o desenho sem deployar:** `BADGE_PREVIEW_DIR=<dir> go test -run TestDumpBadgePreview` gera um PNG ampliado dos badges (1..9+) sobre barra escura, clara e azul (a terceira faixa é o overlay, sem a arte base); `BADGE_PREVIEW_ZOOM` muda o zoom.

## Configuração

Lê `~/.config/herdr-remote/config.env` e `secrets.env`: `HERDR_RELAY_HOST`, `HERDR_RELAY_PORT`, `HERDR_RELAY_TOKEN`, `HERDR_TUNNEL_MODE`, `HERDR_TUNNEL_NAME`. Override de diagnóstico: `HERDR_TRAY_RELAY_DIR`, `HERDR_TRAY_UV`.

## Log

`%LOCALAPPDATA%\herdr-tray\tray.log` (bootstrap do próprio app), `relay.log`/`tunnel.log` (processos filhos).

## Limitação conhecida

Matar o processo do tray via Task Manager (`taskkill /F`) não dispara a limpeza — relay e túnel ficam órfãos rodando. Use "Parar relay + túnel" no menu antes. Mesmo trade-off aceito em `opencode-tray`.

O spawn da janela usa `newSessionsCmd`, SEM `HideWindow`/`CREATE_NO_WINDOW` (ao contrário de `newCmd`, usado para os comandos auxiliares). A medição de 2026-09-09 concluiu que `HideWindow` era inofensivo porque o `go-webview2` chama `ShowWindow(SW_SHOW)` explicitamente e isso venceria o `wShowWindow` do `STARTUPINFO` — mas essa regra do Windows só vale para a chamada de ShowWindow que for a PRIMEIRA do processo. Se uma janela interna (ex. IME) fizer essa primeira chamada antes da nossa, a nossa passa ilesa; senão, o `SW_HIDE` do `STARTUPINFO` vence e a janela fica presa invisível para sempre, sem erro nenhum no log. Achado ao vivo em 2026-09-10: duas reproduções via clique real no tray, zero via spawn sem `HideWindow`. Como o binário é `-H=windowsgui`, não há console para esconder — a flag nunca comprou nada aqui, só o risco. Não reintroduza `HideWindow` neste call site.

Ao testar um build local, encerre a instância de teste por PID (`taskkill /PID <pid>`), NUNCA por nome de imagem (`/IM herdr-tray.exe`): o `/IM` mata também a instância de produção do autostart. Confira antes com `Get-Process -Name herdr-tray`.

Clicar em "Mostrar sessões" com a janela já aberta não a traz para frente — só evita abrir uma segunda. Trazer para frente exigiria `SetForegroundWindow` de outro processo, sujeito às regras de foreground do Windows.

## Build

### Regenerar o manifest e o ícone do exe

O ícone do exe (botão da barra, Alt+Tab, atalho do Menu Iniciar, Explorer) é um grupo de
**10 quadros pré-renderizados**, um por tamanho — `winres/sizes/icon-<n>.png`, listados no
`winres/winres.json`. O go-winres usa as dimensões de cada PNG como o quadro daquele tamanho e
**não reescala**; se o grupo tiver uma entrada só (o PNG grande), quem escala para 16/32px é o
shell, e a borda do círculo sai serrilhada (visto ao vivo em 2026-09-16).

```bash
# 1. quadros, a partir de winres/icon-256.png (arte base, recortada)
APP_ICON_DIR=winres/sizes go test -run TestWriteAppIconSizes
# 2. resources (ícone + manifest + versão)
go install github.com/tc-hib/go-winres@latest
"$(go env GOPATH)/bin/go-winres.exe" make --out resource.syso --no-suffix --arch amd64
```

Rodar os dois passos sempre que `winres/icon-256.png` ou a lista de tamanhos mudar; `resource.syso`
e `winres/sizes/` são versionados. Conferir o resultado pelo caminho do shell, não pelo build:
`PrivateExtractIcons` no exe (32px) tem de sair com a borda suavizada — e igual à do ícone da
bandeja, que é gerado pelo mesmo `scaleIcon`.

```bash
go build -ldflags="-H=windowsgui" -o herdr-tray.exe .
```

Duas armadilhas ao redor deste comando:

- `go build ./...` (o comando do gate de verificação) também gera `herdr-tray.exe` na raiz, mas SEM o `-ldflags="-H=windowsgui"` — sobrescreve o binário bom por um com console. Depois de rodar o gate, rebuilde com a linha acima antes de deployar.
- Build Go não é reproduzível bit a bit sem `-trimpath`: dois builds do mesmo commit dão hashes diferentes. Só compare o hash no ATO da cópia (origem contra destino, abaixo); recompilar para conferir contra produção sempre acusa divergência falsa.

## Deploy

O binário que roda de fato (autostart, uso diário) é uma CÓPIA separada em `%LOCALAPPDATA%\herdr-tray\bin\herdr-tray.exe` — não o `herdr-tray.exe` deste repositório. Depois de qualquer rebuild, sincronize antes de considerar o fix em produção (achado ao vivo em 2026-09-05: um fix ficou só no repo, sem redeploy, por uma sessão inteira):

```powershell
Get-Process -Name "herdr-tray" -ErrorAction SilentlyContinue | Stop-Process -Force
Copy-Item ".\herdr-tray.exe" "$env:LOCALAPPDATA\herdr-tray\bin\herdr-tray.exe" -Force
Start-Process -FilePath "$env:LOCALAPPDATA\herdr-tray\bin\herdr-tray.exe"
```

Confirme que o hash bate antes de reportar um fix como concluído:

```powershell
Get-FileHash ".\herdr-tray.exe" -Algorithm SHA256
Get-FileHash "$env:LOCALAPPDATA\herdr-tray\bin\herdr-tray.exe" -Algorithm SHA256
```

Clicar "Iniciar com o Windows" a partir do exe de desenvolvimento reaponta o autostart de volta pro caminho do repo (`Enable()` usa `os.Executable()`) — sempre testar esse toggle a partir do binário já instalado em `bin\`, nunca do repo.
