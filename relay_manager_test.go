package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUvExecutablePrefersFixedPath(t *testing.T) {
	home := t.TempDir()
	fixed := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(fixed, 0o755); err != nil {
		t.Fatal(err)
	}
	uvPath := filepath.Join(fixed, "uv.exe")
	if err := os.WriteFile(uvPath, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", home)
	t.Setenv("HERDR_TRAY_UV", "")

	got, err := uvExecutable()
	if err != nil {
		t.Fatalf("uvExecutable: %v", err)
	}
	if got != uvPath {
		t.Fatalf("uvExecutable() = %q, want %q", got, uvPath)
	}
}

func TestUvExecutablePrefersOverrideEnv(t *testing.T) {
	dir := t.TempDir()
	uvPath := filepath.Join(dir, "custom-uv.exe")
	if err := os.WriteFile(uvPath, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_TRAY_UV", uvPath)

	got, err := uvExecutable()
	if err != nil {
		t.Fatalf("uvExecutable: %v", err)
	}
	if got != uvPath {
		t.Fatalf("uvExecutable() = %q, want override %q", got, uvPath)
	}
}

func TestUvExecutableFallsBackToPath(t *testing.T) {
	home := t.TempDir() // sem .local/bin/uv.exe
	t.Setenv("USERPROFILE", home)
	t.Setenv("HERDR_TRAY_UV", "")

	orig := lookPath
	defer func() { lookPath = orig }()
	lookPath = func(name string) (string, error) {
		if name == "uv" {
			return "C:\\fake\\uv.exe", nil
		}
		return orig(name)
	}

	got, err := uvExecutable()
	if err != nil {
		t.Fatalf("uvExecutable: %v", err)
	}
	if got != "C:\\fake\\uv.exe" {
		t.Fatalf("uvExecutable() = %q, want fallback do PATH", got)
	}
}
