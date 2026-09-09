package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/tailscale/walk"
)

// StatusColor associa cada status conhecido a uma cor de texto/ícone.
type StatusColor struct {
	Idle    walk.Color
	Working walk.Color
	Blocked walk.Color
	Done    walk.Color
}

// Theme define a paleta usada na janela de sessões: cor de fundo da
// janela/tabela, zebra striping, texto base e cor por status.
type Theme struct {
	Name     string
	WindowBg walk.Color
	RowBg    walk.Color
	RowAltBg walk.Color // zebra striping
	Text     walk.Color
	Status   StatusColor
}

// themeSutil é o tema claro, default -- estética Windows nativa.
var themeSutil = Theme{
	Name:     "Sutil",
	WindowBg: walk.RGB(255, 255, 255),
	RowBg:    walk.RGB(255, 255, 255),
	RowAltBg: walk.RGB(250, 250, 250),
	Text:     walk.RGB(26, 26, 26),
	Status: StatusColor{
		Idle:    walk.RGB(107, 114, 128),
		Working: walk.RGB(138, 90, 0),
		Blocked: walk.RGB(192, 57, 43),
		Done:    walk.RGB(52, 168, 83),
	},
}

// themeNightOwl reusa a mesma paleta já configurada em config.toml do
// Herdr ([theme.custom]: fundo #011627, active_row_bg #173f5c) para
// consistência visual com o resto do ecossistema.
var themeNightOwl = Theme{
	Name:     "Night Owl",
	WindowBg: walk.RGB(1, 22, 39),     // #011627
	RowBg:    walk.RGB(1, 22, 39),     // #011627
	RowAltBg: walk.RGB(10, 36, 56),    // #0a2438
	Text:     walk.RGB(214, 222, 235), // #d6deeb
	Status: StatusColor{
		Idle:    walk.RGB(134, 150, 168), // #8696a8
		Working: walk.RGB(57, 210, 192),  // #39d2c0
		Blocked: walk.RGB(249, 117, 131), // #f97583
		Done:    walk.RGB(52, 208, 88),   // #34d058
	},
}

// themeByName resolve um nome salvo para o Theme correspondente; nome
// desconhecido (ou vazio) cai no default (Sutil).
func themeByName(name string) Theme {
	if name == themeNightOwl.Name {
		return themeNightOwl
	}
	return themeSutil
}

// statusColor resolve a cor de texto de um status dentro de um tema;
// status desconhecido usa a cor de "idle" (neutra).
func statusColor(th Theme, status string) walk.Color {
	switch status {
	case "working":
		return th.Status.Working
	case "blocked":
		return th.Status.Blocked
	case "done":
		return th.Status.Done
	default:
		return th.Status.Idle
	}
}

// themeConfigDir é indireção para teste (round-trip sem tocar
// %LOCALAPPDATA% real).
var themeConfigDir = func() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "herdr-tray")
}

type themeFile struct {
	Name string `json:"name"`
}

// LoadThemeName lê o tema salvo; arquivo ausente ou corrompido cai no
// default (Sutil) -- nunca falha a inicialização do app por isso.
func LoadThemeName() string {
	data, err := os.ReadFile(filepath.Join(themeConfigDir(), "theme.json"))
	if err != nil {
		return themeSutil.Name
	}
	var tf themeFile
	if err := json.Unmarshal(data, &tf); err != nil || tf.Name == "" {
		return themeSutil.Name
	}
	return tf.Name
}

// SaveThemeName persiste a escolha de tema em theme.json, mesmo
// diretório do tray.log já existente.
func SaveThemeName(name string) error {
	dir := themeConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(themeFile{Name: name})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "theme.json"), data, 0o644)
}
