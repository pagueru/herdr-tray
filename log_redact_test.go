package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRedactingWriterHidesSecretsAndPatterns(t *testing.T) {
	var buf bytes.Buffer
	w := newRedactingWriter(&buf, "SECRETtok1234567890")
	for _, line := range []string{
		`x Get "http://h:1/?token=SECRETtok1234567890": y` + "\n",
		"Authorization: Bearer abc.def\n",
		"token=outro&z=1\n",
	} {
		if _, err := w.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	got := buf.String()
	for _, leak := range []string{"SECRETtok1234567890", "abc.def", "outro"} {
		if strings.Contains(got, leak) {
			t.Fatalf("vazou %q em %q", leak, got)
		}
	}
	for _, want := range []string{"token=REDACTED&z=1", "Bearer REDACTED", "h:1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("faltou %q em %q", want, got)
		}
	}
}

func TestRedactingWriterReturnsOriginalLength(t *testing.T) {
	var buf bytes.Buffer
	w := newRedactingWriter(&buf, "SECRETtok1234567890")
	p := []byte("a SECRETtok1234567890 b\n")
	n, err := w.Write(p)
	if err != nil || n != len(p) {
		t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len(p))
	}
}

func TestRedactingWriterIgnoresShortSecrets(t *testing.T) {
	var buf bytes.Buffer
	w := newRedactingWriter(&buf, "", "abc")
	if _, err := w.Write([]byte("abacate abc\n")); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "abacate abc\n" {
		t.Fatalf("segredo curto não deveria redigir: %q", got)
	}
}
