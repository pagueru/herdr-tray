package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func writeBytes(t *testing.T, path string, n int) {
	t.Helper()
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st.Size()
}

func TestRotateIfLargeKeepsSmallFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.log")
	writeBytes(t, path, 10)
	rotated, err := rotateIfLarge(path, 100)
	if rotated || err != nil {
		t.Fatalf("rotateIfLarge = (%v, %v), want (false, nil)", rotated, err)
	}
	if fileSize(t, path) != 10 {
		t.Fatal("arquivo pequeno não deveria mudar")
	}
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatal(".1 não deveria existir")
	}
}

func TestRotateIfLargeMovesBigFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.log")
	writeBytes(t, path, 200)
	if err := os.WriteFile(path+".1", []byte("velho"), 0o644); err != nil {
		t.Fatal(err)
	}
	rotated, err := rotateIfLarge(path, 100)
	if !rotated || err != nil {
		t.Fatalf("rotateIfLarge = (%v, %v), want (true, nil)", rotated, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("o original deveria ter saído do lugar")
	}
	if fileSize(t, path+".1") != 200 {
		t.Fatal(".1 deveria ter os 200 bytes novos")
	}
}

// No Windows o Go abre arquivo sem FILE_SHARE_DELETE: com outro handle
// aberto o rename falha, e o original precisa continuar intacto.
func TestRotateIfLargeFailsWhileOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.log")
	writeBytes(t, path, 200)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := rotateIfLarge(path, 100); err == nil {
		t.Fatal("rename com handle aberto deveria falhar")
	}
	if fileSize(t, path) != 200 {
		t.Fatal("original deveria seguir com 200 bytes")
	}
}

func TestRotateIfLargeMissingFile(t *testing.T) {
	rotated, err := rotateIfLarge(filepath.Join(t.TempDir(), "nao-existe.log"), 100)
	if rotated || err != nil {
		t.Fatalf("rotateIfLarge = (%v, %v), want (false, nil)", rotated, err)
	}
}
