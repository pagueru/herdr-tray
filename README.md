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

```bash
go build -ldflags="-H=windowsgui" -o herdr-tray.exe .
```
