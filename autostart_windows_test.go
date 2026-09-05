package main

import "testing"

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
