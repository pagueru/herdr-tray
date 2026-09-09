package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tailscale/walk"
)

func TestStatusColorMapsEachKnownStatus(t *testing.T) {
	th := themeSutil
	cases := map[string]walk.Color{
		"working": th.Status.Working,
		"blocked": th.Status.Blocked,
		"done":    th.Status.Done,
		"idle":    th.Status.Idle,
		"":        th.Status.Idle, // status desconhecido cai no default (idle)
	}
	for status, want := range cases {
		if got := statusColor(th, status); got != want {
			t.Fatalf("statusColor(%q) = %v, want %v", status, got, want)
		}
	}
}

func TestThemeByNameFallsBackToSutil(t *testing.T) {
	if got := themeByName("Night Owl"); got.Name != themeNightOwl.Name {
		t.Fatalf("themeByName(Night Owl) = %q, want %q", got.Name, themeNightOwl.Name)
	}
	if got := themeByName("nome-desconhecido"); got.Name != themeSutil.Name {
		t.Fatalf("themeByName(nome-desconhecido) = %q, want %q (default)", got.Name, themeSutil.Name)
	}
}

func TestSaveAndLoadThemeNameRoundTrip(t *testing.T) {
	dir := t.TempDir()
	orig := themeConfigDir
	themeConfigDir = func() string { return dir }
	defer func() { themeConfigDir = orig }()

	if err := SaveThemeName(themeNightOwl.Name); err != nil {
		t.Fatalf("SaveThemeName: %v", err)
	}
	if got := LoadThemeName(); got != themeNightOwl.Name {
		t.Fatalf("LoadThemeName() = %q, want %q", got, themeNightOwl.Name)
	}
	if _, err := os.Stat(filepath.Join(dir, "theme.json")); err != nil {
		t.Fatalf("theme.json nao foi criado: %v", err)
	}
}

func TestLoadThemeNameDefaultsWhenFileMissing(t *testing.T) {
	dir := t.TempDir()
	orig := themeConfigDir
	themeConfigDir = func() string { return dir }
	defer func() { themeConfigDir = orig }()

	if got := LoadThemeName(); got != themeSutil.Name {
		t.Fatalf("LoadThemeName() sem arquivo = %q, want %q (default)", got, themeSutil.Name)
	}
}
