# herdr-tray

App de bandeja do Windows (Go) que inicia e para o relay + túnel do `herdr-remote`.

## Uso

1. Rode `herdr-tray.exe`. O ícone aparece na bandeja.
2. Menu: "Iniciar relay + túnel" sobe o relay (`uv run herdr_relay.py`) e, se configurado, o túnel cloudflared; "Parar relay + túnel" derruba os dois na ordem inversa.
3. "Iniciar com o Windows": registra o app no autostart (`HKCU\...\Run`) e remove a entrada legada `herdr-remote-relay`, se existir.

## Flags

- `-start-server`: inicia relay+túnel junto com o app (usado pelo autostart).

## Configuração

Lê `~/.config/herdr-remote/config.env` e `secrets.env`: `HERDR_RELAY_HOST`, `HERDR_RELAY_PORT`, `HERDR_RELAY_TOKEN`, `HERDR_TUNNEL_MODE`, `HERDR_TUNNEL_NAME`. Override de diagnóstico: `HERDR_TRAY_RELAY_DIR`, `HERDR_TRAY_UV`.

## Log

`%LOCALAPPDATA%\herdr-tray\tray.log` (bootstrap do próprio app), `relay.log`/`tunnel.log` (processos filhos).

## Limitação conhecida

Matar o processo do tray via Task Manager (`taskkill /F`) não dispara a limpeza — relay e túnel ficam órfãos rodando. Use "Parar relay + túnel" no menu antes. Mesmo trade-off aceito em `opencode-tray`.

## Build

### Regenerar o manifest (só ao mudar `winres/winres.json` ou o ícone)

```bash
go install github.com/tc-hib/go-winres@latest
"$(go env GOPATH)/bin/go-winres.exe" make --out resource.syso --no-suffix --arch amd64
```

`resource.syso` é versionado — regenerar só quando `winres/` mudar.

```bash
go build -ldflags="-H=windowsgui" -o herdr-tray.exe .
```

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
