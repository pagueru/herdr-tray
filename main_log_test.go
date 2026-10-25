package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenTrayLogRedactsToken(t *testing.T) {
	dir := t.TempDir()
	f, w, err := openTrayLog(dir, "SECRETtok1234567890")
	if err != nil {
		t.Fatal(err)
	}
	// Handle aberto quebra a limpeza do TempDir no Windows.
	t.Cleanup(func() { f.Close() })
	fmt.Fprint(w, "?token=SECRETtok1234567890\n")
	data, err := os.ReadFile(filepath.Join(dir, "tray.log"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, "SECRETtok1234567890") || !strings.Contains(got, "token=REDACTED") {
		t.Fatalf("tray.log sem redação: %q", got)
	}
}
