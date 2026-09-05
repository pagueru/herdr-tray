package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRegAddArgs(t *testing.T) {
	got := regAddArgs("herdr-tray", `"C:\x\herdr-tray.exe" -start-server`)
	want := []string{"add", runKey, "/v", "herdr-tray", "/t", "REG_SZ", "/d", `"C:\x\herdr-tray.exe" -start-server`, "/f"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRegDeleteArgs(t *testing.T) {
	got := regDeleteArgs("herdr-remote-relay")
	want := []string{"delete", runKey, "/v", "herdr-remote-relay", "/f"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestExePathFromValueQuoted(t *testing.T) {
	got := exePathFromValue(`"C:\Program Files\x\herdr-tray.exe" -start-server`)
	if got != `C:\Program Files\x\herdr-tray.exe` {
		t.Fatalf("got %q", got)
	}
}

func TestExePathFromValueUnquoted(t *testing.T) {
	got := exePathFromValue(`C:\x\herdr-tray.exe -start-server`)
	if got != `C:\x\herdr-tray.exe` {
		t.Fatalf("got %q", got)
	}
}

func TestIsBrokenPathWrongLocation(t *testing.T) {
	dir := t.TempDir()
	localAppData := filepath.Join(dir, "AppData", "Local")
	t.Setenv("LOCALAPPDATA", localAppData)

	devExe := filepath.Join(dir, "dev", "herdr-tray.exe")
	if err := os.MkdirAll(filepath.Dir(devExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(devExe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	val := fmt.Sprintf(`"%s" -start-server`, devExe)
	if !isBrokenPath(val) {
		t.Fatal("deveria detectar caminho errado mesmo com arquivo existente")
	}
}

func TestIsBrokenPathCanonicalOk(t *testing.T) {
	dir := t.TempDir()
	localAppData := filepath.Join(dir, "AppData", "Local")
	t.Setenv("LOCALAPPDATA", localAppData)
	canon := canonicalExePath()
	if err := os.MkdirAll(filepath.Dir(canon), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(canon, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	val := fmt.Sprintf(`"%s" -start-server`, canon)
	if isBrokenPath(val) {
		t.Fatal("caminho canônico não deveria ser reportado como quebrado")
	}
}

func TestIsBrokenPathMissingFile(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	val := `"C:\nope\herdr-tray.exe" -start-server`
	if !isBrokenPath(val) {
		t.Fatal("arquivo inexistente deveria ser quebrado")
	}
}
