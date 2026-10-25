package main

import (
	"bytes"
	"io"
	"regexp"
)

// Padrões redigidos em qualquer linha de log, mesmo sem conhecer o valor:
// token na query string e credencial em header Authorization (TODO-022).
var (
	tokenQueryRe  = regexp.MustCompile(`token=[^&\s"']+`)
	bearerTokenRe = regexp.MustCompile(`Bearer\s+\S+`)
)

// minSecretLen evita registrar segredo curto demais, que redigiria pedaços
// comuns de texto do log.
const minSecretLen = 8

// redactingWriter troca segredos por REDACTED antes de gravar. O pacote log
// faz uma Write por linha, então um segredo nunca chega cortado entre duas
// chamadas. Os segredos são fixados na construção e nunca mudam depois, o
// que dispensa mutex.
type redactingWriter struct {
	w       io.Writer
	secrets [][]byte
}

func newRedactingWriter(w io.Writer, secrets ...string) io.Writer {
	r := &redactingWriter{w: w}
	for _, s := range secrets {
		if len(s) >= minSecretLen {
			r.secrets = append(r.secrets, []byte(s))
		}
	}
	return r
}

// Write devolve len(p) original: o chamador não precisa saber que a linha
// gravada encolheu.
func (r *redactingWriter) Write(p []byte) (int, error) {
	out := p
	for _, s := range r.secrets {
		out = bytes.ReplaceAll(out, s, []byte("REDACTED"))
	}
	out = tokenQueryRe.ReplaceAll(out, []byte("token=REDACTED"))
	out = bearerTokenRe.ReplaceAll(out, []byte("Bearer REDACTED"))
	if _, err := r.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}
